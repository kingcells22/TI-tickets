package security

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const SessionCookieName = "otic_session"

type contextKey string

const userContextKey contextKey = "auth_user"

type AuthUser struct {
	ID               int    `json:"id"`
	Usuario          string `json:"usuario"`
	NombreCompleto   string `json:"nombre"`
	Rol              string `json:"rol"`
	DebeCambiarClave bool   `json:"debe_cambiar_clave"`
	SessionID        int64  `json:"-"`
}

func UserFromContext(ctx context.Context) (*AuthUser, bool) {
	u, ok := ctx.Value(userContextKey).(*AuthUser)
	return u, ok && u != nil
}

func GenerateToken(numBytes int) (raw string, hash []byte, err error) {
	buf := make([]byte, numBytes)
	if _, err = rand.Read(buf); err != nil {
		return "", nil, err
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256([]byte(raw))
	return raw, sum[:], nil
}

func HashToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

type SessionManager struct {
	pool           *pgxpool.Pool
	ttl            time.Duration
	cookieSecure   bool
	allowedOrigins map[string]struct{}
	trustProxy     bool
}

func NewSessionManager(pool *pgxpool.Pool, ttl time.Duration, cookieSecure, trustProxy bool, allowedOrigins map[string]struct{}) *SessionManager {
	return &SessionManager{
		pool:           pool,
		ttl:            ttl,
		cookieSecure:   cookieSecure,
		trustProxy:     trustProxy,
		allowedOrigins: allowedOrigins,
	}
}

func (sm *SessionManager) Create(ctx context.Context, w http.ResponseWriter, r *http.Request, userID int) error {
	raw, hash, err := GenerateToken(32)
	if err != nil {
		return err
	}
	exp := time.Now().Add(sm.ttl)
	ip := ClientIP(r, sm.trustProxy)
	ua := truncate(r.UserAgent(), 255)

	_, err = sm.pool.Exec(ctx, `
		INSERT INTO sesiones (token_hash, usuario_id, expira_en, ip, user_agent)
		VALUES ($1, $2, $3, $4, $5)
	`, hash, userID, exp, ip, ua)
	if err != nil {
		return err
	}

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    raw,
		Path:     "/",
		Expires:  exp,
		MaxAge:   int(sm.ttl.Seconds()),
		HttpOnly: true,
		Secure:   sm.cookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
	return nil
}

func (sm *SessionManager) ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   sm.cookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

func (sm *SessionManager) RevokeCurrent(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookieName); err == nil && c.Value != "" {
		_, _ = sm.pool.Exec(ctx, `UPDATE sesiones SET revocada_en = NOW() WHERE token_hash = $1 AND revocada_en IS NULL`, HashToken(c.Value))
	}
	sm.ClearCookie(w)
}

func (sm *SessionManager) RevokeAllForUser(ctx context.Context, userID int) error {
	_, err := sm.pool.Exec(ctx, `UPDATE sesiones SET revocada_en = NOW() WHERE usuario_id = $1 AND revocada_en IS NULL`, userID)
	return err
}

func (sm *SessionManager) CleanupExpired(ctx context.Context) {
	_, _ = sm.pool.Exec(ctx, `DELETE FROM sesiones WHERE expira_en < NOW() - INTERVAL '7 days' OR revocada_en < NOW() - INTERVAL '7 days'`)
}

func (sm *SessionManager) Authenticate(r *http.Request) (*AuthUser, error) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || len(c.Value) < 20 {
		return nil, http.ErrNoCookie
	}
	hash := HashToken(c.Value)
	var u AuthUser
	err = sm.pool.QueryRow(r.Context(), `
		SELECT s.id, u.id, u.usuario, u.nombre_completo, u.rol, u.debe_cambiar_clave
		FROM sesiones s
		JOIN usuarios u ON u.id = s.usuario_id
		WHERE s.token_hash = $1
		  AND s.revocada_en IS NULL
		  AND s.expira_en > NOW()
		  AND u.activo = TRUE
		  AND u.eliminado_en IS NULL
	`, hash).Scan(&u.SessionID, &u.ID, &u.Usuario, &u.NombreCompleto, &u.Rol, &u.DebeCambiarClave)
	if err != nil {
		return nil, err
	}

	// Actualiza última actividad como máximo una vez por minuto para no saturar escrituras
	go func(sessionID int64, userID int) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = sm.pool.Exec(ctx, `
			UPDATE sesiones SET ultima_actividad = NOW()
			WHERE id = $1 AND ultima_actividad < NOW() - INTERVAL '60 seconds'
		`, sessionID)
		_, _ = sm.pool.Exec(ctx, `
			UPDATE usuarios SET ultima_actividad = NOW()
			WHERE id = $1 AND (ultima_actividad IS NULL OR ultima_actividad < NOW() - INTERVAL '60 seconds')
		`, userID)
	}(u.SessionID, u.ID)

	return &u, nil
}

// VerifyCSRFSameOrigin bloquea peticiones que mutan estado desde orígenes externos.
func (sm *SessionManager) VerifyCSRFSameOrigin(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return true
	}
	origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
	if origin == "" {
		if ref := strings.TrimSpace(r.Header.Get("Referer")); ref != "" {
			if u, err := url.Parse(ref); err == nil && u.Scheme != "" && u.Host != "" {
				origin = u.Scheme + "://" + u.Host
			}
		}
	}
	// Clientes no-navegador / mismo origen requieren además cabecera personalizada si no mandan Origin
	if origin == "" {
		return r.Header.Get("X-Requested-With") == "OTIC-Web"
	}
	if _, ok := sm.allowedOrigins[origin]; ok {
		return true
	}
	if u, err := url.Parse(origin); err == nil {
		if strings.EqualFold(u.Host, r.Host) {
			return true
		}
	}
	return false
}

func (sm *SessionManager) RequireAuth(allowPendingPasswordChange bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !sm.VerifyCSRFSameOrigin(r) {
			writeJSONErr(w, http.StatusForbidden, "Origen de solicitud no permitido")
			return
		}
		u, err := sm.Authenticate(r)
		if err != nil {
			writeJSONErr(w, http.StatusUnauthorized, "Sesión requerida o expirada")
			return
		}
		if u.DebeCambiarClave && !allowPendingPasswordChange {
			writeJSONErr(w, http.StatusForbidden, "Debes cambiar tu contraseña temporal antes de continuar")
			return
		}
		ctx := context.WithValue(r.Context(), userContextKey, u)
		next(w, r.WithContext(ctx))
	}
}

func (sm *SessionManager) RequireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return sm.RequireAuth(false, func(w http.ResponseWriter, r *http.Request) {
		u, ok := UserFromContext(r.Context())
		if !ok || u.Rol != "admin" {
			writeJSONErr(w, http.StatusForbidden, "Acceso exclusivo para Administrador")
			return
		}
		next(w, r)
	})
}

func writeJSONErr(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": msg})
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
