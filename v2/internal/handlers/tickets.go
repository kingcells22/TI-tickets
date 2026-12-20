package handlers

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	qrcode "github.com/skip2/go-qrcode"

	"ti-tickets-v2/internal/config"
	"ti-tickets-v2/internal/security"
	"ti-tickets-v2/internal/telegram"
)

var safeRawTokenRe = regexp.MustCompile(`^[A-Za-z0-9_-]{24,64}$`)

type TicketsHandler struct {
	pool    *pgxpool.Pool
	cfg     *config.Config
	bot     *telegram.Bot
	limiter *security.RateLimiter
}

func NewTicketsHandler(pool *pgxpool.Pool, cfg *config.Config, bot *telegram.Bot, limiter *security.RateLimiter) *TicketsHandler {
	return &TicketsHandler{pool: pool, cfg: cfg, bot: bot, limiter: limiter}
}

// Create público: acepta multipart/form-data (con foto opcional) o application/json.
func (h *TicketsHandler) Create(w http.ResponseWriter, r *http.Request) {
	ip := security.ClientIP(r, h.cfg.TrustProxy)
	if !h.limiter.Allow(ip) {
		writeError(w, http.StatusTooManyRequests, "Has creado muchos tickets seguidos. Espera un minuto.")
		return
	}

	var (
		nombre    string
		oficina   string
		centro    string
		cargo     string
		categoria string
		falla     string
		savedImg  *security.SavedImage
	)

	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, security.MaxUploadBytes+1<<20)
		if err := r.ParseMultipartForm(security.MaxUploadBytes + 512<<10); err != nil {
			writeError(w, http.StatusBadRequest, "Formulario demasiado grande (máximo 5 MB para la captura)")
			return
		}
		nombre = r.FormValue("nombre")
		oficina = r.FormValue("oficina")
		centro = r.FormValue("centro")
		cargo = r.FormValue("cargo")
		categoria = r.FormValue("categoria")
		falla = r.FormValue("falla")

		file, _, err := r.FormFile("adjunto")
		if err == nil {
			defer file.Close()
			savedImg, err = security.ValidateAndSaveImage(file, h.cfg.UploadDir, h.cfg.MaxUploadTotalBytes)
			if err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
		} else if err != http.ErrMissingFile {
			writeError(w, http.StatusBadRequest, "No se pudo procesar el archivo adjunto")
			return
		}
	} else {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		var req struct {
			Nombre    string `json:"nombre"`
			Oficina   string `json:"oficina"`
			Centro    string `json:"centro"`
			Cargo     string `json:"cargo"`
			Categoria string `json:"categoria"`
			Falla     string `json:"falla"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "Datos del ticket inválidos")
			return
		}
		nombre = req.Nombre
		oficina = req.Oficina
		centro = req.Centro
		cargo = req.Cargo
		categoria = req.Categoria
		falla = req.Falla
	}

	nombre = cleanText(nombre, 120)
	oficina = cleanText(oficina, 60)
	centro = cleanText(centro, 120)
	cargo = cleanText(cargo, 120)
	categoria = cleanText(categoria, 60)
	falla = cleanText(falla, 2000)

	if nombre == "" || oficina == "" || centro == "" || cargo == "" || falla == "" {
		if savedImg != nil {
			_ = os.Remove(savedImg.FullPath)
		}
		writeError(w, http.StatusBadRequest, "Todos los campos obligatorios deben estar completos")
		return
	}
	if !AllowedCenters[centro] {
		if savedImg != nil {
			_ = os.Remove(savedImg.FullPath)
		}
		writeError(w, http.StatusBadRequest, "Selecciona un centro o departamento válido")
		return
	}
	if !AllowedCategories[categoria] {
		if savedImg != nil {
			_ = os.Remove(savedImg.FullPath)
		}
		writeError(w, http.StatusBadRequest, "Selecciona una categoría / componente válido")
		return
	}

	rawToken, tokenHash, err := security.GenerateToken(24)
	if err != nil {
		if savedImg != nil {
			_ = os.Remove(savedImg.FullPath)
		}
		writeError(w, http.StatusInternalServerError, "Error generando token de seguimiento")
		return
	}

	var ticketID int
	var fechaCreacion time.Time
	var status string
	err = h.pool.QueryRow(r.Context(), `
		INSERT INTO tickets (nombre, oficina, centro, cargo, categoria, falla, status, telegram_token_hash)
		VALUES ($1, $2, $3, $4, $5, $6, 'Por Atender', $7)
		RETURNING id_ticket, fecha_creacion, status
	`, nombre, oficina, centro, cargo, categoria, falla, tokenHash).Scan(&ticketID, &fechaCreacion, &status)
	if err != nil {
		if savedImg != nil {
			_ = os.Remove(savedImg.FullPath)
		}
		slog.Error("Error creando ticket", "error", err)
		writeError(w, http.StatusInternalServerError, "No se pudo registrar el ticket")
		return
	}

	var adjPath, adjMime string
	if savedImg != nil {
		_, err = h.pool.Exec(r.Context(), `
			INSERT INTO ticket_adjuntos (ticket_id, storage_name, mime_type, size_bytes)
			VALUES ($1, $2, $3, $4)
		`, ticketID, savedImg.StorageName, savedImg.MimeType, savedImg.SizeBytes)
		if err != nil {
			_ = os.Remove(savedImg.FullPath)
			slog.Warn("Error registrando adjunto en BD", "ticket", ticketID, "error", err)
		} else {
			adjPath = savedImg.FullPath
			adjMime = savedImg.MimeType
		}
	}

	// Notifica al grupo OTIC en background sin bloquear la respuesta HTTP
	go h.bot.NotifyNewTicket(context.Background(), telegram.TicketAlert{
		IDTicket:    ticketID,
		Nombre:      nombre,
		Oficina:     oficina,
		Centro:      centro,
		Cargo:       cargo,
		Categoria:   categoria,
		Falla:       falla,
		AdjuntoPath: adjPath,
		AdjuntoMime: adjMime,
	})

	tgLink := h.bot.DeepLink(rawToken)
	qrURL := ""
	if tgLink != "" {
		qrURL = "/api/tickets/qr?t=" + rawToken
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id_ticket":        ticketID,
		"fecha_creacion":   fechaCreacion,
		"status":           status,
		"telegram_enabled": tgLink != "",
		"telegram_url":     tgLink,
		"telegram_qr_url":  qrURL,
		"tiene_adjunto":    adjPath != "",
	})
}

// QRCode genera el código QR PNG localmente en Go únicamente para deep-links del bot propio.
func (h *TicketsHandler) QRCode(w http.ResponseWriter, r *http.Request) {
	ip := security.ClientIP(r, h.cfg.TrustProxy)
	if !h.limiter.Allow(ip + ":qr") {
		writeError(w, http.StatusTooManyRequests, "Demasiadas solicitudes")
		return
	}
	rawToken := strings.TrimSpace(r.URL.Query().Get("t"))
	if !safeRawTokenRe.MatchString(rawToken) {
		writeError(w, http.StatusBadRequest, "Token inválido")
		return
	}
	link := h.bot.DeepLink(rawToken)
	if link == "" {
		writeError(w, http.StatusNotFound, "Bot de Telegram no configurado")
		return
	}
	pngBytes, err := qrcode.Encode(link, qrcode.Medium, 240)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Error generando QR")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pngBytes)
}

// CreateManual (solo usuarios autenticados): atribuye siempre al usuario de la sesión real.
func (h *TicketsHandler) CreateManual(w http.ResponseWriter, r *http.Request) {
	u, ok := security.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "No autenticado")
		return
	}
	var req struct {
		Nombre    string `json:"nombre"`
		Oficina   string `json:"oficina"`
		Centro    string `json:"centro"`
		Cargo     string `json:"cargo"`
		Categoria string `json:"categoria"`
		Falla     string `json:"falla"`
		Status    string `json:"status"`
		Solucion  string `json:"solucion"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Datos inválidos")
		return
	}
	nombre := cleanText(req.Nombre, 120)
	oficina := cleanText(req.Oficina, 60)
	centro := cleanText(req.Centro, 120)
	cargo := cleanText(req.Cargo, 120)
	categoria := cleanText(req.Categoria, 60)
	falla := cleanText(req.Falla, 2000)
	solucion := cleanText(req.Solucion, 2000)
	status := strings.TrimSpace(req.Status)

	if nombre == "" || falla == "" {
		writeError(w, http.StatusBadRequest, "Nombre y falla son obligatorios")
		return
	}
	if centro == "" || !AllowedCenters[centro] {
		centro = "OTROS"
	}
	if !AllowedCategories[categoria] {
		categoria = "Otro"
	}
	if status != "En proceso" && status != "Resuelto" {
		status = "Resuelto"
	}

	var fechaResolucion *time.Time
	var fechaEnProceso *time.Time
	now := time.Now()
	if status == "Resuelto" {
		fechaResolucion = &now
		fechaEnProceso = &now
	} else {
		fechaEnProceso = &now
	}

	var ticketID int
	var fechaCreacion time.Time
	err := h.pool.QueryRow(r.Context(), `
		INSERT INTO tickets (
			nombre, oficina, centro, cargo, categoria, falla,
			status, solucion, atendido_por_id, atendido_por,
			fecha_creacion, fecha_en_proceso, fecha_resolucion,
			creado_manual, creado_por_id
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,TRUE,$9)
		RETURNING id_ticket, fecha_creacion
	`, nombre, oficina, centro, cargo, categoria, falla, status, solucion, u.ID, u.NombreCompleto, now, fechaEnProceso, fechaResolucion).Scan(&ticketID, &fechaCreacion)
	if err != nil {
		slog.Error("Error creando ticket manual", "error", err)
		writeError(w, http.StatusInternalServerError, "Error al registrar ticket rápido")
		return
	}

	logAudit(r.Context(), h.pool, u, u.Usuario, "ticket_manual_creado", map[string]any{"ticket_id": ticketID, "status": status}, security.ClientIP(r, h.cfg.TrustProxy))
	writeJSON(w, http.StatusCreated, map[string]any{
		"id_ticket":      ticketID,
		"fecha_creacion": fechaCreacion,
		"status":         status,
		"atendido_por":   u.NombreCompleto,
	})
}

// List (solo usuarios autenticados): paginación estrictamente acotada y filtros seguros.
func (h *TicketsHandler) List(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 {
		limit = 15
	}
	if limit > 100 {
		limit = 100
	}
	offset := (page - 1) * limit

	clauses := []string{"1=1"}
	args := []any{}
	idx := 1

	if f := r.URL.Query().Get("fechaInicio"); f != "" {
		dt, ok := parseISODate(f)
		if !ok {
			writeError(w, http.StatusBadRequest, "fechaInicio inválida (usa YYYY-MM-DD)")
			return
		}
		clauses = append(clauses, fmt.Sprintf("t.fecha_creacion >= $%d::date", idx))
		args = append(args, dt.Format("2006-01-02"))
		idx++
	}
	if f := r.URL.Query().Get("fechaFin"); f != "" {
		dt, ok := parseISODate(f)
		if !ok {
			writeError(w, http.StatusBadRequest, "fechaFin inválida (usa YYYY-MM-DD)")
			return
		}
		clauses = append(clauses, fmt.Sprintf("t.fecha_creacion < ($%d::date + INTERVAL '1 day')", idx))
		args = append(args, dt.Format("2006-01-02"))
		idx++
	}
	if st := strings.TrimSpace(r.URL.Query().Get("status")); st != "" {
		if !AllowedStatuses[st] {
			writeError(w, http.StatusBadRequest, "status inválido")
			return
		}
		clauses = append(clauses, fmt.Sprintf("t.status = $%d", idx))
		args = append(args, st)
		idx++
	}
	if cat := strings.TrimSpace(r.URL.Query().Get("categoria")); cat != "" {
		if !AllowedCategories[cat] {
			writeError(w, http.StatusBadRequest, "categoria inválida")
			return
		}
		clauses = append(clauses, fmt.Sprintf("t.categoria = $%d", idx))
		args = append(args, cat)
		idx++
	}
	if cen := strings.TrimSpace(r.URL.Query().Get("centro")); cen != "" {
		clauses = append(clauses, fmt.Sprintf("UPPER(TRIM(t.centro)) = UPPER(TRIM($%d))", idx))
		args = append(args, cleanText(cen, 120))
		idx++
	}
	if aidRaw := strings.TrimSpace(r.URL.Query().Get("atendido_por_id")); aidRaw != "" {
		if aid, ok := parsePositiveID(aidRaw); ok {
			clauses = append(clauses, fmt.Sprintf("t.atendido_por_id = $%d", idx))
			args = append(args, aid)
			idx++
		}
	}
	if q := cleanText(r.URL.Query().Get("q"), 80); q != "" {
		pattern := "%" + q + "%"
		clauses = append(clauses, fmt.Sprintf("(t.nombre ILIKE $%d OR t.centro ILIKE $%d OR t.oficina ILIKE $%d OR t.falla ILIKE $%d)", idx, idx, idx, idx))
		args = append(args, pattern)
		idx++
	}

	whereSQL := strings.Join(clauses, " AND ")

	var total int
	countSQL := "SELECT COUNT(*) FROM tickets t WHERE " + whereSQL
	if err := h.pool.QueryRow(r.Context(), countSQL, args...).Scan(&total); err != nil {
		slog.Error("Error contando tickets", "error", err)
		writeError(w, http.StatusInternalServerError, "Error al consultar tickets")
		return
	}

	totalPages := (total + limit - 1) / limit
	if totalPages < 1 {
		totalPages = 1
	}

	dataSQL := fmt.Sprintf(`
		SELECT t.id_ticket, t.fecha_creacion, t.nombre, t.oficina, t.centro, t.cargo,
		       t.categoria, t.falla, t.status, t.atendido_por, t.atendido_por_id,
		       t.fecha_resolucion, t.solucion,
		       (t.telegram_chat_id IS NOT NULL) AS tg_vinculado,
		       COALESCE(t.telegram_topic_id, 0) AS tg_topic_id,
		       EXISTS (SELECT 1 FROM ticket_adjuntos a WHERE a.ticket_id = t.id_ticket) AS tiene_adjunto
		FROM tickets t
		WHERE %s
		ORDER BY t.fecha_creacion DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, idx, idx+1)
	queryArgs := append(append([]any{}, args...), limit, offset)

	rows, err := h.pool.Query(r.Context(), dataSQL, queryArgs...)
	if err != nil {
		slog.Error("Error listando tickets", "error", err)
		writeError(w, http.StatusInternalServerError, "Error al consultar tickets")
		return
	}
	defer rows.Close()

	type ticketRow struct {
		IDTicket        int        `json:"id_ticket"`
		FechaCreacion   time.Time  `json:"fecha_creacion"`
		Nombre          string     `json:"nombre"`
		Oficina         string     `json:"oficina"`
		Centro          string     `json:"centro"`
		Cargo           string     `json:"cargo"`
		Categoria       string     `json:"categoria"`
		Falla           string     `json:"falla"`
		Status          string     `json:"status"`
		AtendidoPor     *string    `json:"atendido_por"`
		AtendidoPorID   *int       `json:"atendido_por_id"`
		FechaResolucion *time.Time `json:"fecha_resolucion"`
		Solucion        *string    `json:"solucion"`
		TgVinculado     bool       `json:"telegram_vinculado"`
		TgTopicURL      string     `json:"telegram_topic_url"`
		TieneAdjunto    bool       `json:"tiene_adjunto"`
	}

	items := make([]ticketRow, 0, limit)
	for rows.Next() {
		var it ticketRow
		var topicID int
		if err := rows.Scan(
			&it.IDTicket, &it.FechaCreacion, &it.Nombre, &it.Oficina, &it.Centro, &it.Cargo,
			&it.Categoria, &it.Falla, &it.Status, &it.AtendidoPor, &it.AtendidoPorID,
			&it.FechaResolucion, &it.Solucion, &it.TgVinculado, &topicID, &it.TieneAdjunto,
		); err != nil {
			continue
		}
		if topicID > 0 {
			it.TgTopicURL = h.bot.TopicLink(topicID)
		}
		items = append(items, it)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"tickets":      items,
		"currentPage":  page,
		"totalPages":   totalPages,
		"totalTickets": total,
	})
}

// Resolve actualiza el estado/solución de un ticket. Identidad tomada SIEMPRE de la sesión.
// Admin puede opcionalmente reasignar a otro técnico activo mediante atendido_por_id.
func (h *TicketsHandler) Resolve(w http.ResponseWriter, r *http.Request) {
	u, ok := security.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "No autenticado")
		return
	}
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "ID de ticket inválido")
		return
	}

	var req struct {
		Status        string `json:"status"`
		Solucion      string `json:"solucion"`
		AtendidoPorID *int   `json:"atendido_por_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Datos inválidos")
		return
	}
	if !AllowedStatuses[req.Status] {
		writeError(w, http.StatusBadRequest, "Estado inválido")
		return
	}
	solucion := cleanText(req.Solucion, 2000)
	if req.Status == "Resuelto" && solucion == "" {
		writeError(w, http.StatusBadRequest, "Debes describir la solución aplicada para cerrar el ticket")
		return
	}

	assignedID := u.ID
	assignedName := u.NombreCompleto
	if u.Rol == "admin" && req.AtendidoPorID != nil && *req.AtendidoPorID > 0 {
		var name string
		if err := h.pool.QueryRow(r.Context(), `SELECT nombre_completo FROM usuarios WHERE id = $1 AND eliminado_en IS NULL`, *req.AtendidoPorID).Scan(&name); err == nil {
			assignedID = *req.AtendidoPorID
			assignedName = name
		}
	}

	var ctRows int64
	switch req.Status {
	case "Resuelto":
		ct, err := h.pool.Exec(r.Context(), `
			UPDATE tickets
			SET atendido_por_id = $1, atendido_por = $2, status = 'Resuelto',
			    solucion = $3, fecha_en_proceso = COALESCE(fecha_en_proceso, NOW()),
			    fecha_resolucion = NOW()
			WHERE id_ticket = $4
		`, assignedID, assignedName, solucion, id)
		if err != nil {
			slog.Error("Error resolviendo ticket", "ticket", id, "error", err)
			writeError(w, http.StatusInternalServerError, "Error al actualizar el ticket")
			return
		}
		ctRows = ct.RowsAffected()
	case "En proceso":
		ct, err := h.pool.Exec(r.Context(), `
			UPDATE tickets
			SET atendido_por_id = $1, atendido_por = $2, status = 'En proceso',
			    solucion = CASE WHEN $3 <> '' THEN $3 ELSE solucion END,
			    fecha_en_proceso = COALESCE(fecha_en_proceso, NOW()),
			    fecha_resolucion = NULL
			WHERE id_ticket = $4
		`, assignedID, assignedName, solucion, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Error al actualizar el ticket")
			return
		}
		ctRows = ct.RowsAffected()
	default:
		ct, err := h.pool.Exec(r.Context(), `
			UPDATE tickets
			SET status = 'Por Atender', fecha_resolucion = NULL
			WHERE id_ticket = $1
		`, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Error al actualizar el ticket")
			return
		}
		ctRows = ct.RowsAffected()
	}

	if ctRows == 0 {
		writeError(w, http.StatusNotFound, "Ticket no encontrado")
		return
	}

	logAudit(r.Context(), h.pool, u, u.Usuario, "ticket_actualizado", map[string]any{
		"ticket_id":       id,
		"status":          req.Status,
		"atendido_por_id": assignedID,
	}, security.ClientIP(r, h.cfg.TrustProxy))

	if req.Status == "Resuelto" {
		go h.bot.NotifyResolved(context.Background(), id, assignedName, solucion)
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "Ticket actualizado correctamente"})
}

// GetAttachment sirve la captura únicamente a usuarios autenticados con cabeceras seguras.
func (h *TicketsHandler) GetAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "ID inválido")
		return
	}
	var storageName, mimeType string
	err := h.pool.QueryRow(r.Context(), `
		SELECT storage_name, mime_type
		FROM ticket_adjuntos
		WHERE ticket_id = $1
		ORDER BY id DESC
		LIMIT 1
	`, id).Scan(&storageName, &mimeType)
	if err != nil {
		writeError(w, http.StatusNotFound, "Este ticket no tiene captura adjunta")
		return
	}
	fullPath := filepath.Join(h.cfg.UploadDir, filepath.Base(storageName))
	data, err := os.ReadFile(fullPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "Archivo adjunto no disponible")
		return
	}
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=\"ticket-%d%s\"", id, filepath.Ext(storageName)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// GetMessages devuelve el historial de conversación de Telegram registrado para un ticket.
func (h *TicketsHandler) GetMessages(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "ID inválido")
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT id, origen, autor_nombre, mensaje, creado_en
		FROM ticket_mensajes
		WHERE ticket_id = $1
		ORDER BY creado_en ASC, id ASC
		LIMIT 300
	`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Error consultando mensajes")
		return
	}
	defer rows.Close()

	type msgRow struct {
		ID          int64     `json:"id"`
		Origen      string    `json:"origen"`
		AutorNombre string    `json:"autor_nombre"`
		Mensaje     string    `json:"mensaje"`
		CreadoEn    time.Time `json:"creado_en"`
	}
	list := make([]msgRow, 0)
	for rows.Next() {
		var m msgRow
		if err := rows.Scan(&m.ID, &m.Origen, &m.AutorNombre, &m.Mensaje, &m.CreadoEn); err == nil {
			list = append(list, m)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"mensajes": list})
}
