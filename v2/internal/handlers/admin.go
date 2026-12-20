package handlers

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ti-tickets-v2/internal/config"
	"ti-tickets-v2/internal/security"
)

type AdminHandler struct {
	pool     *pgxpool.Pool
	sessions *security.SessionManager
	cfg      *config.Config
}

func NewAdminHandler(pool *pgxpool.Pool, sessions *security.SessionManager, cfg *config.Config) *AdminHandler {
	return &AdminHandler{pool: pool, sessions: sessions, cfg: cfg}
}

// ListUsers lista técnicos y administradores con estado de sesión activa en vivo.
func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := h.pool.Query(r.Context(), `
		SELECT u.id, u.usuario, u.nombre_completo, u.rol, u.activo, u.debe_cambiar_clave,
		       u.telegram_user_id, u.ultimo_login, u.ultima_actividad, u.creado_en,
		       EXISTS (
		           SELECT 1 FROM sesiones s
		           WHERE s.usuario_id = u.id AND s.revocada_en IS NULL AND s.expira_en > NOW()
		       ) AS en_linea,
		       (
		           SELECT COUNT(*) FROM tickets t
		           WHERE t.atendido_por_id = u.id AND t.status = 'Resuelto'
		       ) AS total_resueltos
		FROM usuarios u
		WHERE u.eliminado_en IS NULL
		ORDER BY (u.rol = 'admin') DESC, u.nombre_completo ASC
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Error cargando usuarios")
		return
	}
	defer rows.Close()

	type userItem struct {
		ID               int        `json:"id"`
		Usuario          string     `json:"usuario"`
		NombreCompleto   string     `json:"nombre_completo"`
		Rol              string     `json:"rol"`
		Activo           bool       `json:"activo"`
		DebeCambiarClave bool       `json:"debe_cambiar_clave"`
		TelegramUserID   *int64     `json:"telegram_user_id"`
		UltimoLogin      *time.Time `json:"ultimo_login"`
		UltimaActividad  *time.Time `json:"ultima_actividad"`
		CreadoEn         time.Time  `json:"creado_en"`
		EnLinea          bool       `json:"en_linea"`
		TotalResueltos   int        `json:"total_resueltos"`
	}
	list := make([]userItem, 0)
	for rows.Next() {
		var it userItem
		if err := rows.Scan(
			&it.ID, &it.Usuario, &it.NombreCompleto, &it.Rol, &it.Activo, &it.DebeCambiarClave,
			&it.TelegramUserID, &it.UltimoLogin, &it.UltimaActividad, &it.CreadoEn,
			&it.EnLinea, &it.TotalResueltos,
		); err == nil {
			list = append(list, it)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"usuarios": list})
}

// CreateUser crea un técnico o admin y devuelve UNA SOLA VEZ su contraseña temporal aleatoria.
func (h *AdminHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	actor, _ := security.UserFromContext(r.Context())
	var req struct {
		Usuario        string `json:"usuario"`
		NombreCompleto string `json:"nombre_completo"`
		Rol            string `json:"rol"`
		TelegramUserID *int64 `json:"telegram_user_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Datos inválidos")
		return
	}
	usuario := strings.ToLower(strings.TrimSpace(req.Usuario))
	nombre := cleanText(req.NombreCompleto, 120)
	rol := strings.ToLower(strings.TrimSpace(req.Rol))
	if !validUsernameRe.MatchString(usuario) {
		writeError(w, http.StatusBadRequest, "Usuario inválido (3-40 caracteres: minúsculas, números, punto, guión o guión bajo)")
		return
	}
	if nombre == "" {
		writeError(w, http.StatusBadRequest, "El nombre completo es obligatorio")
		return
	}
	if rol != "admin" && rol != "tecnico" {
		writeError(w, http.StatusBadRequest, "Rol inválido (admin o tecnico)")
		return
	}
	if req.TelegramUserID != nil && *req.TelegramUserID <= 0 {
		req.TelegramUserID = nil
	}

	tempPass, err := security.GenerateTempPassword(14)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Error generando clave temporal")
		return
	}
	hash, err := security.HashPassword(tempPass)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Error protegiendo clave temporal")
		return
	}

	var newID int
	err = h.pool.QueryRow(r.Context(), `
		INSERT INTO usuarios (usuario, nombre_completo, password_hash, rol, activo, debe_cambiar_clave, telegram_user_id)
		VALUES ($1, $2, $3, $4, TRUE, TRUE, $5)
		RETURNING id
	`, usuario, nombre, hash, rol, req.TelegramUserID).Scan(&newID)
	if err != nil {
		writeError(w, http.StatusConflict, "No se pudo crear el usuario (¿usuario o Telegram ID duplicado?)")
		return
	}

	logAudit(r.Context(), h.pool, actor, actor.Usuario, "usuario_creado", map[string]any{"usuario_id": newID, "usuario": usuario, "rol": rol}, security.ClientIP(r, h.cfg.TrustProxy))
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":                 newID,
		"usuario":            usuario,
		"nombre_completo":    nombre,
		"rol":                rol,
		"password_temporal":  tempPass,
		"debe_cambiar_clave": true,
		"aviso":              "Entrega esta clave temporal en privado. No volverá a mostrarse y el usuario deberá cambiarla al iniciar sesión.",
	})
}

func (h *AdminHandler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	actor, _ := security.UserFromContext(r.Context())
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "ID inválido")
		return
	}
	var req struct {
		NombreCompleto *string `json:"nombre_completo"`
		Rol            *string `json:"rol"`
		TelegramUserID *int64  `json:"telegram_user_id"`
		ClearTelegram  bool    `json:"clear_telegram"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Datos inválidos")
		return
	}
	if req.Rol != nil && *req.Rol != "admin" && *req.Rol != "tecnico" {
		writeError(w, http.StatusBadRequest, "Rol inválido")
		return
	}
	if id == actor.ID && req.Rol != nil && *req.Rol != "admin" {
		writeError(w, http.StatusBadRequest, "No puedes quitarte a ti mismo el rol de Administrador")
		return
	}
	if req.NombreCompleto != nil {
		n := cleanText(*req.NombreCompleto, 120)
		if n == "" {
			writeError(w, http.StatusBadRequest, "El nombre no puede estar vacío")
			return
		}
		if _, err := h.pool.Exec(r.Context(), `UPDATE usuarios SET nombre_completo = $1, actualizado_en = NOW() WHERE id = $2 AND eliminado_en IS NULL`, n, id); err != nil {
			writeError(w, http.StatusInternalServerError, "Error actualizando nombre")
			return
		}
	}
	if req.Rol != nil {
		if _, err := h.pool.Exec(r.Context(), `UPDATE usuarios SET rol = $1, actualizado_en = NOW() WHERE id = $2 AND eliminado_en IS NULL`, *req.Rol, id); err != nil {
			writeError(w, http.StatusInternalServerError, "Error actualizando rol")
			return
		}
	}
	if req.ClearTelegram {
		_, _ = h.pool.Exec(r.Context(), `UPDATE usuarios SET telegram_user_id = NULL, actualizado_en = NOW() WHERE id = $1 AND eliminado_en IS NULL`, id)
	} else if req.TelegramUserID != nil {
		if *req.TelegramUserID <= 0 {
			writeError(w, http.StatusBadRequest, "Telegram ID inválido")
			return
		}
		if _, err := h.pool.Exec(r.Context(), `UPDATE usuarios SET telegram_user_id = $1, actualizado_en = NOW() WHERE id = $2 AND eliminado_en IS NULL`, *req.TelegramUserID, id); err != nil {
			writeError(w, http.StatusConflict, "Ese Telegram ID ya está asignado a otro usuario")
			return
		}
	}

	logAudit(r.Context(), h.pool, actor, actor.Usuario, "usuario_actualizado", map[string]any{"usuario_id": id}, security.ClientIP(r, h.cfg.TrustProxy))
	writeJSON(w, http.StatusOK, map[string]string{"message": "Usuario actualizado"})
}

func (h *AdminHandler) SetUserStatus(w http.ResponseWriter, r *http.Request) {
	actor, _ := security.UserFromContext(r.Context())
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "ID inválido")
		return
	}
	var req struct {
		Activo bool `json:"activo"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Datos inválidos")
		return
	}
	if id == actor.ID && !req.Activo {
		writeError(w, http.StatusBadRequest, "No puedes pausar/desactivar tu propia cuenta de Administrador")
		return
	}

	ct, err := h.pool.Exec(r.Context(), `
		UPDATE usuarios SET activo = $1, actualizado_en = NOW()
		WHERE id = $2 AND eliminado_en IS NULL
	`, req.Activo, id)
	if err != nil || ct.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "Usuario no encontrado")
		return
	}
	if !req.Activo {
		_ = h.sessions.RevokeAllForUser(r.Context(), id)
	}

	accion := "usuario_activado"
	if !req.Activo {
		accion = "usuario_pausado"
	}
	logAudit(r.Context(), h.pool, actor, actor.Usuario, accion, map[string]any{"usuario_id": id}, security.ClientIP(r, h.cfg.TrustProxy))
	writeJSON(w, http.StatusOK, map[string]string{"message": "Estado de acceso actualizado"})
}

func (h *AdminHandler) ResetUserPassword(w http.ResponseWriter, r *http.Request) {
	actor, _ := security.UserFromContext(r.Context())
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "ID inválido")
		return
	}

	tempPass, err := security.GenerateTempPassword(14)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Error generando clave temporal")
		return
	}
	hash, err := security.HashPassword(tempPass)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Error protegiendo clave temporal")
		return
	}

	ct, err := h.pool.Exec(r.Context(), `
		UPDATE usuarios
		SET password_hash = $1, debe_cambiar_clave = TRUE, actualizado_en = NOW()
		WHERE id = $2 AND eliminado_en IS NULL
	`, hash, id)
	if err != nil || ct.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "Usuario no encontrado")
		return
	}
	// Revoca sesiones activas inmediatamente
	_ = h.sessions.RevokeAllForUser(r.Context(), id)

	logAudit(r.Context(), h.pool, actor, actor.Usuario, "clave_reseteada", map[string]any{"usuario_id": id}, security.ClientIP(r, h.cfg.TrustProxy))
	writeJSON(w, http.StatusOK, map[string]any{
		"password_temporal": tempPass,
		"aviso":             "Entrega esta clave temporal en privado. No volverá a mostrarse y sus sesiones activas fueron cerradas.",
	})
}

// DeleteUser ejecuta borrado lógico para no destruir métricas históricas de tickets.
func (h *AdminHandler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	actor, _ := security.UserFromContext(r.Context())
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "ID inválido")
		return
	}
	if id == actor.ID {
		writeError(w, http.StatusBadRequest, "No puedes eliminar tu propia cuenta")
		return
	}
	ct, err := h.pool.Exec(r.Context(), `
		UPDATE usuarios
		SET activo = FALSE, eliminado_en = NOW(), telegram_user_id = NULL, actualizado_en = NOW()
		WHERE id = $1 AND eliminado_en IS NULL
	`, id)
	if err != nil || ct.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "Usuario no encontrado")
		return
	}
	_ = h.sessions.RevokeAllForUser(r.Context(), id)

	logAudit(r.Context(), h.pool, actor, actor.Usuario, "usuario_eliminado_logico", map[string]any{"usuario_id": id}, security.ClientIP(r, h.cfg.TrustProxy))
	writeJSON(w, http.StatusOK, map[string]string{"message": "Usuario desactivado y removido (historial estadístico preservado)"})
}

// Sessions devuelve todas las sesiones activas actuales (quién está conectado, desde cuándo e IP).
func (h *AdminHandler) Sessions(w http.ResponseWriter, r *http.Request) {
	rows, err := h.pool.Query(r.Context(), `
		SELECT s.id, u.usuario, u.nombre_completo, u.rol, s.creada_en, s.ultima_actividad, s.expira_en, s.ip
		FROM sesiones s
		JOIN usuarios u ON u.id = s.usuario_id
		WHERE s.revocada_en IS NULL AND s.expira_en > NOW()
		ORDER BY s.ultima_actividad DESC
		LIMIT 100
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Error consultando sesiones")
		return
	}
	defer rows.Close()

	type sesRow struct {
		ID              int64     `json:"id"`
		Usuario         string    `json:"usuario"`
		NombreCompleto  string    `json:"nombre_completo"`
		Rol             string    `json:"rol"`
		CreadaEn        time.Time `json:"creada_en"`
		UltimaActividad time.Time `json:"ultima_actividad"`
		ExpiraEn        time.Time `json:"expira_en"`
		IP              string    `json:"ip"`
	}
	list := make([]sesRow, 0)
	for rows.Next() {
		var it sesRow
		if err := rows.Scan(&it.ID, &it.Usuario, &it.NombreCompleto, &it.Rol, &it.CreadaEn, &it.UltimaActividad, &it.ExpiraEn, &it.IP); err == nil {
			list = append(list, it)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sesiones": list})
}

// Audit devuelve las últimas entradas traducidas a lenguaje legible (sin JSON crudo ni columna IP visible).
func (h *AdminHandler) Audit(w http.ResponseWriter, r *http.Request) {
	rows, err := h.pool.Query(r.Context(), `
		SELECT a.id, COALESCE(u.nombre_completo, a.actor_usuario, 'Sistema'), a.accion, a.detalle, a.creado_en
		FROM auditoria a
		LEFT JOIN usuarios u ON u.id = a.actor_id
		ORDER BY a.creado_en DESC
		LIMIT 150
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Error cargando auditoría")
		return
	}
	defer rows.Close()

	type audRow struct {
		ID          int64     `json:"id"`
		Actor       string    `json:"actor"`
		AccionLabel string    `json:"accion_label"`
		Descripcion string    `json:"descripcion"`
		CreadoEn    time.Time `json:"creado_en"`
	}
	list := make([]audRow, 0)
	for rows.Next() {
		var (
			id       int64
			actor    string
			accion   string
			raw      []byte
			creadoEn time.Time
		)
		if err := rows.Scan(&id, &actor, &accion, &raw, &creadoEn); err == nil {
			lbl, desc := formatAuditEntry(accion, raw)
			if actor == "telegram_admin" {
				actor = "Administrador (Telegram)"
			}
			list = append(list, audRow{
				ID:          id,
				Actor:       actor,
				AccionLabel: lbl,
				Descripcion: desc,
				CreadoEn:    creadoEn,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"eventos": list})
}

func formatAuditEntry(accion string, raw []byte) (string, string) {
	var d map[string]any
	_ = json.Unmarshal(raw, &d)
	str := func(k string) string {
		if v, ok := d[k]; ok && v != nil {
			return strings.TrimSpace(fmt.Sprintf("%v", v))
		}
		return ""
	}
	boolVal := func(k string) bool {
		b, ok := d[k].(bool)
		return ok && b
	}

	switch accion {
	case "login_ok":
		if boolVal("debe_cambiar_clave") {
			return "Inicio de sesión", "Ingresó con clave temporal (pendiente de cambio obligatorio)."
		}
		return "Inicio de sesión", "Ingresó correctamente al panel."
	case "login_fallido":
		if str("motivo") == "no_encontrado" {
			return "Acceso fallido", "Intento de ingreso con usuario no registrado."
		}
		return "Acceso fallido", "Intento de ingreso con contraseña incorrecta."
	case "login_bloqueado":
		return "Acceso bloqueado", "Intentó ingresar con una cuenta pausada o desactivada."
	case "login_rate_limited":
		return "Límite de intentos", "Se bloquearon temporalmente los intentos por exceso de fallos."
	case "logout":
		return "Cierre de sesión", "Cerró su sesión en el panel."
	case "cambio_clave":
		if boolVal("primer_acceso") {
			return "Cambio de contraseña", "Estableció su contraseña personal en su primer acceso."
		}
		return "Cambio de contraseña", "Actualizó su contraseña personal."
	case "ticket_tomado_telegram":
		return "Ticket tomado (Telegram)", fmt.Sprintf("Tomó el Ticket #%s y lo pasó a En proceso.", nonEmptyStr(str("ticket_id"), "?"))
	case "ticket_resuelto_telegram":
		sol := str("detalle")
		if sol != "" {
			return "Ticket resuelto (Telegram)", fmt.Sprintf("Cerró el Ticket #%s — Solución: %s", nonEmptyStr(str("ticket_id"), "?"), sol)
		}
		return "Ticket resuelto (Telegram)", fmt.Sprintf("Cerró el Ticket #%s desde Telegram.", nonEmptyStr(str("ticket_id"), "?"))
	case "ticket_actualizado":
		return "Ticket actualizado", fmt.Sprintf("Actualizó el Ticket #%s al estado \"%s\".", nonEmptyStr(str("ticket_id"), "?"), nonEmptyStr(str("status"), "-"))
	case "ticket_manual_creado":
		return "Ticket rápido", fmt.Sprintf("Registró manualmente el Ticket #%s (%s).", nonEmptyStr(str("ticket_id"), "?"), nonEmptyStr(str("status"), "-"))
	case "actividad_creada":
		return "Proyecto registrado", fmt.Sprintf("Registró la actividad #%s en la bitácora OTIC.", nonEmptyStr(str("actividad_id"), "?"))
	case "actividad_editada":
		return "Proyecto editado", fmt.Sprintf("Editó la actividad #%s en la bitácora OTIC.", nonEmptyStr(str("actividad_id"), "?"))
	case "usuario_creado":
		return "Técnico creado", fmt.Sprintf("Creó la cuenta \"%s\" con rol %s y clave temporal única.", str("usuario"), str("rol"))
	case "usuario_actualizado":
		return "Técnico editado", fmt.Sprintf("Actualizó los datos o vinculación de Telegram del usuario #%s.", str("usuario_id"))
	case "usuario_pausado":
		return "Acceso pausado", fmt.Sprintf("Pausó el acceso y cerró sesiones del usuario #%s.", str("usuario_id"))
	case "usuario_activado":
		return "Acceso reactivado", fmt.Sprintf("Reactivó el acceso del usuario #%s.", str("usuario_id"))
	case "usuario_eliminado_logico":
		return "Técnico removido", fmt.Sprintf("Desactivó al usuario #%s conservando su historial.", str("usuario_id"))
	case "clave_reseteada":
		return "Clave reseteada", fmt.Sprintf("Generó nueva clave temporal y cerró sesiones del usuario #%s.", str("usuario_id"))
	default:
		return "Evento del sistema", accion
	}
}

func nonEmptyStr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// Metrics calcula estadísticas Diario / Semanal / Mensual / Anual, ranking de técnicos
// y reincidencia por centro, oficina, usuario y categoría.
func (h *AdminHandler) Metrics(w http.ResponseWriter, r *http.Request) {
	periodo := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("periodo")))
	var dateFilter string
	switch periodo {
	case "diario":
		dateFilter = "fecha_creacion >= CURRENT_DATE"
	case "semanal":
		dateFilter = "fecha_creacion >= CURRENT_DATE - INTERVAL '6 days'"
	case "mensual":
		dateFilter = "DATE_TRUNC('month', fecha_creacion) = DATE_TRUNC('month', CURRENT_DATE)"
	case "anual":
		dateFilter = "DATE_TRUNC('year', fecha_creacion) = DATE_TRUNC('year', CURRENT_DATE)"
	default:
		periodo = "mensual"
		dateFilter = "DATE_TRUNC('month', fecha_creacion) = DATE_TRUNC('month', CURRENT_DATE)"
	}

	var resFilter string
	switch periodo {
	case "diario":
		resFilter = "t.fecha_resolucion >= CURRENT_DATE"
	case "semanal":
		resFilter = "t.fecha_resolucion >= CURRENT_DATE - INTERVAL '6 days'"
	case "mensual":
		resFilter = "DATE_TRUNC('month', t.fecha_resolucion) = DATE_TRUNC('month', CURRENT_DATE)"
	case "anual":
		resFilter = "DATE_TRUNC('year', t.fecha_resolucion) = DATE_TRUNC('year', CURRENT_DATE)"
	}

	var summary struct {
		Creados         int     `json:"creados"`
		PorAtender      int     `json:"por_atender"`
		EnProceso       int     `json:"en_proceso"`
		Resueltos       int     `json:"resueltos"`
		PromedioMinutos float64 `json:"promedio_resolucion_min"`
	}
	sumSQL := fmt.Sprintf(`
		SELECT
			COUNT(*) AS creados,
			COUNT(*) FILTER (WHERE status = 'Por Atender') AS por_atender,
			COUNT(*) FILTER (WHERE status = 'En proceso') AS en_proceso,
			COUNT(*) FILTER (WHERE status = 'Resuelto') AS resueltos,
			COALESCE(AVG(EXTRACT(EPOCH FROM (fecha_resolucion - fecha_creacion))/60.0) FILTER (WHERE status = 'Resuelto' AND fecha_resolucion >= fecha_creacion), 0)
		FROM tickets
		WHERE %s
	`, dateFilter)
	if err := h.pool.QueryRow(r.Context(), sumSQL).Scan(&summary.Creados, &summary.PorAtender, &summary.EnProceso, &summary.Resueltos, &summary.PromedioMinutos); err != nil {
		slog.Error("Error en métricas resumen", "error", err)
		writeError(w, http.StatusInternalServerError, "Error calculando métricas")
		return
	}

	type kvCount struct {
		Label string `json:"label"`
		Total int    `json:"total"`
	}
	queryTop := func(colExpr, tableFilter string) []kvCount {
		sql := fmt.Sprintf(`
			SELECT %s AS label, COUNT(*) AS total
			FROM tickets
			WHERE %s AND TRIM(%s) <> ''
			GROUP BY 1
			ORDER BY total DESC, label ASC
			LIMIT 10
		`, colExpr, tableFilter, colExpr)
		rows, err := h.pool.Query(r.Context(), sql)
		if err != nil {
			return []kvCount{}
		}
		defer rows.Close()
		out := make([]kvCount, 0)
		for rows.Next() {
			var it kvCount
			if err := rows.Scan(&it.Label, &it.Total); err == nil {
				out = append(out, it)
			}
		}
		return out
	}

	// Ranking de técnicos (incluye admin y técnicos aunque tengan 0)
	techSQL := fmt.Sprintf(`
		SELECT u.id, u.nombre_completo, u.rol, u.activo,
		       COUNT(t.id_ticket) FILTER (WHERE t.status = 'Resuelto' AND %s) AS resueltos,
		       COUNT(t.id_ticket) FILTER (WHERE t.status = 'En proceso') AS en_proceso_actual
		FROM usuarios u
		LEFT JOIN tickets t ON t.atendido_por_id = u.id
		WHERE u.eliminado_en IS NULL
		GROUP BY u.id, u.nombre_completo, u.rol, u.activo
		ORDER BY resueltos DESC, u.nombre_completo ASC
	`, resFilter)
	rowsTech, err := h.pool.Query(r.Context(), techSQL)
	type techStat struct {
		ID              int    `json:"id"`
		Nombre          string `json:"nombre"`
		Rol             string `json:"rol"`
		Activo          bool   `json:"activo"`
		Resueltos       int    `json:"resueltos"`
		EnProcesoActual int    `json:"en_proceso_actual"`
	}
	ranking := make([]techStat, 0)
	if err == nil {
		defer rowsTech.Close()
		for rowsTech.Next() {
			var ts techStat
			if err := rowsTech.Scan(&ts.ID, &ts.Nombre, &ts.Rol, &ts.Activo, &ts.Resueltos, &ts.EnProcesoActual); err == nil {
				ranking = append(ranking, ts)
			}
		}
	}

	// Tendencia de tickets creados/resueltos últimos 14 días (para gráfico ligero en canvas/barras)
	trendRows, err := h.pool.Query(r.Context(), `
		SELECT d::date AS dia,
		       (SELECT COUNT(*) FROM tickets t WHERE t.fecha_creacion::date = d::date) AS creados,
		       (SELECT COUNT(*) FROM tickets t WHERE t.status = 'Resuelto' AND t.fecha_resolucion::date = d::date) AS resueltos
		FROM generate_series(CURRENT_DATE - INTERVAL '13 days', CURRENT_DATE, '1 day') AS d
		ORDER BY d ASC
	`)
	type trendPoint struct {
		Dia       string `json:"dia"`
		Creados   int    `json:"creados"`
		Resueltos int    `json:"resueltos"`
	}
	trend := make([]trendPoint, 0, 14)
	if err == nil {
		defer trendRows.Close()
		for trendRows.Next() {
			var d time.Time
			var tp trendPoint
			if err := trendRows.Scan(&d, &tp.Creados, &tp.Resueltos); err == nil {
				tp.Dia = d.Format("02/01")
				trend = append(trend, tp)
			}
		}
	}

	// Conteo exacto por los 10 centros oficiales (incluye 0 para ver el mapa completo)
	centerCounts := map[string]int{}
	cRows, err := h.pool.Query(r.Context(), fmt.Sprintf(`
		SELECT UPPER(TRIM(centro)) AS c, COUNT(*) AS total
		FROM tickets
		WHERE %s
		GROUP BY 1
	`, dateFilter))
	if err == nil {
		defer cRows.Close()
		for cRows.Next() {
			var c string
			var cnt int
			if err := cRows.Scan(&c, &cnt); err == nil {
				centerCounts[c] = cnt
			}
		}
	}
	centrosOficiales := make([]kvCount, 0, len(OfficialCenters)+1)
	seenOfficial := map[string]bool{}
	for _, oc := range OfficialCenters {
		centrosOficiales = append(centrosOficiales, kvCount{Label: oc, Total: centerCounts[oc]})
		seenOfficial[oc] = true
	}
	for c, cnt := range centerCounts {
		if !seenOfficial[c] && c != "" {
			centrosOficiales = append(centrosOficiales, kvCount{Label: c, Total: cnt})
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"periodo":              periodo,
		"resumen":              summary,
		"ranking_tecnicos":     ranking,
		"centros_oficiales":    centrosOficiales,
		"reincidencia_centro":  queryTop("UPPER(TRIM(centro))", dateFilter),
		"reincidencia_oficina": queryTop("LOWER(TRIM(oficina))", dateFilter),
		"reincidencia_usuario": queryTop("LOWER(TRIM(nombre))", dateFilter),
		"por_categoria":        queryTop("categoria", dateFilter),
		"tendencia_14d":        trend,
	})
}

// TechOptions devuelve la lista activa de personal para selects de asignación (admin) o info básica.
func (h *AdminHandler) TechOptions(w http.ResponseWriter, r *http.Request) {
	rows, err := h.pool.Query(r.Context(), `
		SELECT id, nombre_completo, rol
		FROM usuarios
		WHERE activo = TRUE AND eliminado_en IS NULL
		ORDER BY nombre_completo ASC
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Error cargando personal")
		return
	}
	defer rows.Close()
	type opt struct {
		ID     int    `json:"id"`
		Nombre string `json:"nombre"`
		Rol    string `json:"rol"`
	}
	out := make([]opt, 0)
	for rows.Next() {
		var o opt
		if err := rows.Scan(&o.ID, &o.Nombre, &o.Rol); err == nil {
			out = append(out, o)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tecnicos": out})
}
