package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"

	"ti-tickets-v2/internal/security"
)

var (
	validUsernameRe = regexp.MustCompile(`^[a-z0-9._-]{3,40}$`)
	validDateRe     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

var AllowedCategories = map[string]bool{
	"Hardware":        true,
	"Software":        true,
	"Red / Internet":  true,
	"Impresora":       true,
	"Telefonía":       true,
	"Correo / Cuenta": true,
	"Periféricos":     true,
	"Otro":            true,
}

var OfficialCenters = []string{
	"CIES",
	"CTM",
	"CIMECDI (MECANICA)",
	"CSICE",
	"ADMINISTRACION",
	"PLANIFICACION Y PRESUPUESTO",
	"CONTABILIDAD",
	"COMUNICACIONES",
	"DESPACHO",
	"PRESIDENCIA",
}

var AllowedCenters = func() map[string]bool {
	m := make(map[string]bool, len(OfficialCenters))
	for _, c := range OfficialCenters {
		m[c] = true
	}
	return m
}()

var AllowedStatuses = map[string]bool{
	"Por Atender": true,
	"En proceso":  true,
	"Resuelto":    true,
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"message": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("cuerpo JSON contiene datos adicionales")
	}
	return nil
}

func cleanText(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > maxRunes {
		r := []rune(s)
		s = string(r[:maxRunes])
	}
	return s
}

func parsePositiveID(raw string) (int, bool) {
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func parseISODate(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if !validDateRe.MatchString(raw) {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func logAudit(ctx context.Context, pool *pgxpool.Pool, actor *security.AuthUser, usuarioFallback, accion string, detalle map[string]any, ip string) {
	raw, _ := json.Marshal(detalle)
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	var actorID *int
	actorUsuario := usuarioFallback
	if actor != nil {
		actorID = &actor.ID
		actorUsuario = actor.Usuario
	}
	_, _ = pool.Exec(ctx, `
		INSERT INTO auditoria (actor_id, actor_usuario, accion, detalle, ip)
		VALUES ($1, $2, $3, $4, $5)
	`, actorID, actorUsuario, accion, raw, ip)
}
