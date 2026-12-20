package handlers

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ti-tickets-v2/internal/security"
)

type ReportsHandler struct {
	pool *pgxpool.Pool
}

func NewReportsHandler(pool *pgxpool.Pool) *ReportsHandler {
	return &ReportsHandler{pool: pool}
}

// Semanal es EXCLUSIVO del Administrador Mayor.
func (h *ReportsHandler) Semanal(w http.ResponseWriter, r *http.Request) {
	u, _ := security.UserFromContext(r.Context())

	start := time.Now().AddDate(0, 0, -6)
	end := time.Now()
	if s := r.URL.Query().Get("desde"); s != "" {
		dt, ok := parseISODate(s)
		if !ok {
			writeError(w, http.StatusBadRequest, "Fecha 'desde' inválida")
			return
		}
		start = dt
	}
	if e := r.URL.Query().Get("hasta"); e != "" {
		dt, ok := parseISODate(e)
		if !ok {
			writeError(w, http.StatusBadRequest, "Fecha 'hasta' inválida")
			return
		}
		end = dt
	}
	if end.Before(start) {
		writeError(w, http.StatusBadRequest, "El rango de fechas no es válido")
		return
	}
	startDate := start.Format("2006-01-02")
	endDate := end.Format("2006-01-02")

	tRows, err := h.pool.Query(r.Context(), `
		SELECT id_ticket, nombre, oficina, centro, cargo, categoria, falla, solucion, COALESCE(atendido_por, 'No asignado'), fecha_resolucion
		FROM tickets
		WHERE status = 'Resuelto'
		  AND fecha_resolucion >= $1::date
		  AND fecha_resolucion < ($2::date + INTERVAL '1 day')
		ORDER BY fecha_resolucion ASC
	`, startDate, endDate)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Error generando informe semanal")
		return
	}
	defer tRows.Close()

	type tItem struct {
		IDTicket        int        `json:"id_ticket"`
		Nombre          string     `json:"nombre"`
		Oficina         string     `json:"oficina"`
		Centro          string     `json:"centro"`
		Cargo           string     `json:"cargo"`
		Categoria       string     `json:"categoria"`
		Falla           string     `json:"falla"`
		Solucion        string     `json:"solucion"`
		AtendidoPor     string     `json:"atendido_por"`
		FechaResolucion *time.Time `json:"fecha_resolucion"`
	}
	tickets := make([]tItem, 0)
	byTech := map[string]int{}
	for tRows.Next() {
		var it tItem
		var sol *string
		if err := tRows.Scan(&it.IDTicket, &it.Nombre, &it.Oficina, &it.Centro, &it.Cargo, &it.Categoria, &it.Falla, &sol, &it.AtendidoPor, &it.FechaResolucion); err == nil {
			if sol != nil {
				it.Solucion = *sol
			}
			tickets = append(tickets, it)
			byTech[it.AtendidoPor]++
		}
	}

	aRows, err := h.pool.Query(r.Context(), `
		SELECT titulo_actividad, descripcion, recomendaciones_estrategicas, tecnico, fecha_actividad
		FROM bitacora_actividades
		WHERE fecha_actividad >= $1::date AND fecha_actividad <= $2::date
		ORDER BY fecha_actividad ASC, id ASC
	`, startDate, endDate)
	type aItem struct {
		Titulo  string `json:"titulo"`
		Accion  string `json:"accion"`
		Impacto string `json:"impacto"`
		Tecnico string `json:"tecnico"`
		Fecha   string `json:"fecha"`
	}
	actividades := make([]aItem, 0)
	if err == nil {
		defer aRows.Close()
		for aRows.Next() {
			var it aItem
			var f time.Time
			if err := aRows.Scan(&it.Titulo, &it.Accion, &it.Impacto, &it.Tecnico, &f); err == nil {
				it.Fecha = f.Format("02/01/2006")
				actividades = append(actividades, it)
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"tipo":          "semanal",
		"fecha_inicio":  start.Format("02/01/2006"),
		"fecha_fin":     end.Format("02/01/2006"),
		"generado_por":  u.NombreCompleto,
		"resumen_grupo": byTech,
		"tickets":       tickets,
		"actividades":   actividades,
	})
}

// Mensual filtra ESTRICTAMENTE por el usuario autenticado (corrige el bug de v1).
// Un admin puede pasar ?usuario_id=<id> para consultar el informe mensual de un técnico específico.
func (h *ReportsHandler) Mensual(w http.ResponseWriter, r *http.Request) {
	u, ok := security.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "No autenticado")
		return
	}
	targetID := u.ID
	targetName := u.NombreCompleto
	if u.Rol == "admin" {
		if raw := r.URL.Query().Get("usuario_id"); raw != "" {
			tid, err := strconv.Atoi(raw)
			if err == nil && tid > 0 {
				var name string
				if err := h.pool.QueryRow(r.Context(), `SELECT nombre_completo FROM usuarios WHERE id = $1 AND eliminado_en IS NULL`, tid).Scan(&name); err == nil {
					targetID = tid
					targetName = name
				}
			}
		}
	}

	now := time.Now()
	tRows, err := h.pool.Query(r.Context(), `
		SELECT id_ticket, nombre, oficina, centro, categoria, falla, COALESCE(solucion, ''), fecha_resolucion
		FROM tickets
		WHERE status = 'Resuelto'
		  AND atendido_por_id = $1
		  AND DATE_TRUNC('month', fecha_resolucion) = DATE_TRUNC('month', CURRENT_DATE)
		ORDER BY fecha_resolucion ASC
	`, targetID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Error generando informe mensual")
		return
	}
	defer tRows.Close()

	type tItem struct {
		IDTicket        int        `json:"id_ticket"`
		Nombre          string     `json:"nombre"`
		Oficina         string     `json:"oficina"`
		Centro          string     `json:"centro"`
		Categoria       string     `json:"categoria"`
		Falla           string     `json:"falla"`
		Solucion        string     `json:"solucion"`
		FechaResolucion *time.Time `json:"fecha_resolucion"`
	}
	tickets := make([]tItem, 0)
	for tRows.Next() {
		var it tItem
		if err := tRows.Scan(&it.IDTicket, &it.Nombre, &it.Oficina, &it.Centro, &it.Categoria, &it.Falla, &it.Solucion, &it.FechaResolucion); err == nil {
			tickets = append(tickets, it)
		}
	}

	aRows, err := h.pool.Query(r.Context(), `
		SELECT titulo_actividad, descripcion, recomendaciones_estrategicas, fecha_actividad
		FROM bitacora_actividades
		WHERE usuario_id = $1
		  AND DATE_TRUNC('month', fecha_actividad) = DATE_TRUNC('month', CURRENT_DATE)
		ORDER BY fecha_actividad ASC, id ASC
	`, targetID)
	type aItem struct {
		Titulo  string `json:"titulo"`
		Accion  string `json:"accion"`
		Impacto string `json:"impacto"`
		Fecha   string `json:"fecha"`
	}
	actividades := make([]aItem, 0)
	if err == nil {
		defer aRows.Close()
		for aRows.Next() {
			var it aItem
			var f time.Time
			if err := aRows.Scan(&it.Titulo, &it.Accion, &it.Impacto, &f); err == nil {
				it.Fecha = f.Format("02/01/2006")
				actividades = append(actividades, it)
			}
		}
	}

	meses := [...]string{"", "ENERO", "FEBRERO", "MARZO", "ABRIL", "MAYO", "JUNIO", "JULIO", "AGOSTO", "SEPTIEMBRE", "OCTUBRE", "NOVIEMBRE", "DICIEMBRE"}
	mesTexto := fmt.Sprintf("%s %d", meses[now.Month()], now.Year())

	writeJSON(w, http.StatusOK, map[string]any{
		"tipo":         "mensual",
		"mes_texto":    mesTexto,
		"tecnico":      targetName,
		"generado_por": u.NombreCompleto,
		"tickets":      tickets,
		"actividades":  actividades,
	})
}
