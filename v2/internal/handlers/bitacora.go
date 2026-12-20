package handlers

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ti-tickets-v2/internal/config"
	"ti-tickets-v2/internal/security"
)

type BitacoraHandler struct {
	pool *pgxpool.Pool
	cfg  *config.Config
}

func NewBitacoraHandler(pool *pgxpool.Pool, cfg *config.Config) *BitacoraHandler {
	return &BitacoraHandler{pool: pool, cfg: cfg}
}

func (h *BitacoraHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.pool.Query(r.Context(), `
		SELECT id, titulo_actividad, descripcion, recomendaciones_estrategicas,
		       usuario_id, tecnico, fecha_actividad
		FROM bitacora_actividades
		ORDER BY fecha_actividad DESC, id DESC
		LIMIT 200
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Error al cargar la bitácora")
		return
	}
	defer rows.Close()

	type actRow struct {
		ID              int       `json:"id"`
		Titulo          string    `json:"titulo_actividad"`
		Descripcion     string    `json:"descripcion"`
		Recomendaciones string    `json:"recomendaciones_estrategicas"`
		UsuarioID       *int      `json:"usuario_id"`
		Tecnico         string    `json:"tecnico"`
		FechaActividad  time.Time `json:"fecha_actividad"`
	}
	list := make([]actRow, 0)
	for rows.Next() {
		var a actRow
		if err := rows.Scan(&a.ID, &a.Titulo, &a.Descripcion, &a.Recomendaciones, &a.UsuarioID, &a.Tecnico, &a.FechaActividad); err == nil {
			list = append(list, a)
		}
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *BitacoraHandler) Create(w http.ResponseWriter, r *http.Request) {
	u, ok := security.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "No autenticado")
		return
	}
	var req struct {
		Titulo  string `json:"titulo"`
		Accion  string `json:"accion"`
		Impacto string `json:"impacto"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Datos inválidos")
		return
	}
	titulo := cleanText(req.Titulo, 200)
	accion := cleanText(req.Accion, 3000)
	impacto := cleanText(req.Impacto, 2000)
	if titulo == "" || accion == "" {
		writeError(w, http.StatusBadRequest, "Título y acción son obligatorios")
		return
	}

	var id int
	err := h.pool.QueryRow(r.Context(), `
		INSERT INTO bitacora_actividades (titulo_actividad, descripcion, recomendaciones_estrategicas, usuario_id, tecnico, fecha_actividad)
		VALUES ($1, $2, $3, $4, $5, CURRENT_DATE)
		RETURNING id
	`, titulo, accion, impacto, u.ID, u.NombreCompleto).Scan(&id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Error al registrar actividad")
		return
	}
	logAudit(r.Context(), h.pool, u, u.Usuario, "actividad_creada", map[string]any{"actividad_id": id}, security.ClientIP(r, h.cfg.TrustProxy))
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "message": "Actividad registrada en bitácora"})
}

// Update aplica el candado estricto usando usuario_id de la SESIÓN (nunca req.body).
func (h *BitacoraHandler) Update(w http.ResponseWriter, r *http.Request) {
	u, ok := security.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "No autenticado")
		return
	}
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "ID inválido")
		return
	}

	var req struct {
		Titulo  string `json:"titulo"`
		Accion  string `json:"accion"`
		Impacto string `json:"impacto"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Datos inválidos")
		return
	}
	titulo := cleanText(req.Titulo, 200)
	accion := cleanText(req.Accion, 3000)
	impacto := cleanText(req.Impacto, 2000)
	if titulo == "" || accion == "" {
		writeError(w, http.StatusBadRequest, "Título y acción son obligatorios")
		return
	}

	var ownerID *int
	err := h.pool.QueryRow(r.Context(), `SELECT usuario_id FROM bitacora_actividades WHERE id = $1`, id).Scan(&ownerID)
	if err != nil {
		writeError(w, http.StatusNotFound, "Actividad no encontrada")
		return
	}
	if ownerID == nil || *ownerID != u.ID {
		writeError(w, http.StatusForbidden, "Acceso denegado: solo el autor original puede editar este registro")
		return
	}

	_, err = h.pool.Exec(r.Context(), `
		UPDATE bitacora_actividades
		SET titulo_actividad = $1, descripcion = $2, recomendaciones_estrategicas = $3, actualizado_en = NOW()
		WHERE id = $4
	`, titulo, accion, impacto, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Error al actualizar bitácora")
		return
	}
	logAudit(r.Context(), h.pool, u, u.Usuario, "actividad_editada", map[string]any{"actividad_id": id}, security.ClientIP(r, h.cfg.TrustProxy))
	writeJSON(w, http.StatusOK, map[string]string{"message": "Actividad actualizada correctamente"})
}
