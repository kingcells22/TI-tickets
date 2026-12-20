package handlers

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"ti-tickets-v2/internal/config"
	"ti-tickets-v2/internal/security"
)

// Hash dummy precalculado para igualar el tiempo cuando el usuario no existe (mitiga enumeración).
var dummyHash string

func init() {
	h, err := security.HashPassword("DummyCompare!123")
	if err == nil {
		dummyHash = h
	}
}

type AuthHandler struct {
	pool        *pgxpool.Pool
	sessions    *security.SessionManager
	cfg         *config.Config
	limiter     *security.RateLimiter
	userLimiter *security.RateLimiter
}

func NewAuthHandler(pool *pgxpool.Pool, sessions *security.SessionManager, cfg *config.Config, limiter, userLimiter *security.RateLimiter) *AuthHandler {
	return &AuthHandler{pool: pool, sessions: sessions, cfg: cfg, limiter: limiter, userLimiter: userLimiter}
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	ip := security.ClientIP(r, h.cfg.TrustProxy)
	if !h.limiter.Allow(ip) {
		writeError(w, http.StatusTooManyRequests, "Demasiados intentos. Espera un minuto e intenta nuevamente.")
		return
	}
	if !h.sessions.VerifyCSRFSameOrigin(r) {
		writeError(w, http.StatusForbidden, "Origen de solicitud no permitido")
		return
	}

	var req struct {
		Usuario  string `json:"usuario"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Datos de inicio de sesión inválidos")
		return
	}

	usuario := strings.ToLower(strings.TrimSpace(req.Usuario))
	if usuario == "" || req.Password == "" || len(req.Password) > 128 {
		writeError(w, http.StatusBadRequest, "Usuario y contraseña son obligatorios")
		return
	}
	// Protección adicional por nombre de usuario contra ataques distribuidos (password spraying)
	if h.userLimiter != nil && !h.userLimiter.Allow("u:"+usuario) {
		logAudit(r.Context(), h.pool, nil, usuario, "login_rate_limited", map[string]any{"motivo": "demasiados_intentos_usuario"}, ip)
		writeError(w, http.StatusTooManyRequests, "Demasiados intentos para este usuario. Espera un minuto e intenta nuevamente.")
		return
	}

	var (
		id               int
		nombreCompleto   string
		passwordHash     string
		rol              string
		activo           bool
		debeCambiarClave bool
	)
	err := h.pool.QueryRow(r.Context(), `
		SELECT id, nombre_completo, password_hash, rol, activo, debe_cambiar_clave
		FROM usuarios
		WHERE usuario = $1 AND eliminado_en IS NULL
	`, usuario).Scan(&id, &nombreCompleto, &passwordHash, &rol, &activo, &debeCambiarClave)

	if err != nil {
		if dummyHash != "" {
			_, _ = security.VerifyPassword(dummyHash, req.Password)
		}
		logAudit(r.Context(), h.pool, nil, usuario, "login_fallido", map[string]any{"motivo": "no_encontrado"}, ip)
		writeError(w, http.StatusUnauthorized, "Credenciales incorrectas")
		return
	}

	ok, vErr := security.VerifyPassword(passwordHash, req.Password)
	if vErr != nil || !ok {
		logAudit(r.Context(), h.pool, nil, usuario, "login_fallido", map[string]any{"motivo": "clave_invalida"}, ip)
		writeError(w, http.StatusUnauthorized, "Credenciales incorrectas")
		return
	}
	if !activo {
		logAudit(r.Context(), h.pool, nil, usuario, "login_bloqueado", map[string]any{"motivo": "cuenta_pausada"}, ip)
		writeError(w, http.StatusForbidden, "Tu cuenta está pausada o desactivada. Contacta al Administrador.")
		return
	}

	if err := h.sessions.Create(r.Context(), w, r, id); err != nil {
		slog.Error("Error creando sesión", "usuario", usuario, "error", err)
		writeError(w, http.StatusInternalServerError, "Error al iniciar sesión")
		return
	}
	_, _ = h.pool.Exec(r.Context(), `UPDATE usuarios SET ultimo_login = NOW(), ultima_actividad = NOW() WHERE id = $1`, id)

	actor := &security.AuthUser{ID: id, Usuario: usuario, NombreCompleto: nombreCompleto, Rol: rol}
	logAudit(r.Context(), h.pool, actor, usuario, "login_ok", map[string]any{"debe_cambiar_clave": debeCambiarClave}, ip)

	writeJSON(w, http.StatusOK, map[string]any{
		"usuario":            usuario,
		"nombre":             nombreCompleto,
		"rol":                rol,
		"debe_cambiar_clave": debeCambiarClave,
	})
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if !h.sessions.VerifyCSRFSameOrigin(r) {
		writeError(w, http.StatusForbidden, "Origen no permitido")
		return
	}
	if u, err := h.sessions.Authenticate(r); err == nil {
		logAudit(r.Context(), h.pool, u, u.Usuario, "logout", map[string]any{}, security.ClientIP(r, h.cfg.TrustProxy))
	}
	h.sessions.RevokeCurrent(r.Context(), w, r)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Sesión cerrada"})
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	u, ok := security.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "No autenticado")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":                      u.ID,
		"usuario":                 u.Usuario,
		"nombre":                  u.NombreCompleto,
		"rol":                     u.Rol,
		"debe_cambiar_clave":      u.DebeCambiarClave,
		"password_min_length":     h.cfg.PasswordMinLength,
		"strict_password_symbols": h.cfg.StrictPasswordSymbols,
	})
}

func (h *AuthHandler) CambiarClave(w http.ResponseWriter, r *http.Request) {
	u, ok := security.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "No autenticado")
		return
	}
	ip := security.ClientIP(r, h.cfg.TrustProxy)
	if !h.limiter.Allow(ip + ":pw") {
		writeError(w, http.StatusTooManyRequests, "Demasiados intentos. Espera un momento.")
		return
	}

	var req struct {
		PasswordActual string `json:"password_actual"`
		PasswordNueva  string `json:"password_nueva"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "Datos inválidos")
		return
	}

	var currentHash string
	if err := h.pool.QueryRow(r.Context(), `SELECT password_hash FROM usuarios WHERE id = $1`, u.ID).Scan(&currentHash); err != nil {
		writeError(w, http.StatusInternalServerError, "Error verificando usuario")
		return
	}
	// Si no está en flujo de primer acceso obligatorio, exige confirmar clave actual
	if !u.DebeCambiarClave {
		if req.PasswordActual == "" {
			writeError(w, http.StatusBadRequest, "Debes indicar tu contraseña actual")
			return
		}
		valid, err := security.VerifyPassword(currentHash, req.PasswordActual)
		if err != nil || !valid {
			writeError(w, http.StatusUnauthorized, "La contraseña actual no es correcta")
			return
		}
	}

	if same, err := security.VerifyPassword(currentHash, req.PasswordNueva); err == nil && same {
		writeError(w, http.StatusBadRequest, "La nueva contraseña no puede ser igual a la anterior/temporal")
		return
	}

	if err := security.ValidatePasswordPolicy(req.PasswordNueva, h.cfg.PasswordMinLength, h.cfg.StrictPasswordSymbols); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	newHash, err := security.HashPassword(req.PasswordNueva)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Error procesando contraseña")
		return
	}

	_, err = h.pool.Exec(r.Context(), `
		UPDATE usuarios
		SET password_hash = $1, debe_cambiar_clave = FALSE, actualizado_en = NOW()
		WHERE id = $2
	`, newHash, u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "No se pudo actualizar la contraseña")
		return
	}

	// Revoca todas las sesiones previas y emite una nueva sesión limpia
	_ = h.sessions.RevokeAllForUser(r.Context(), u.ID)
	if err := h.sessions.Create(r.Context(), w, r, u.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "Contraseña cambiada; vuelve a iniciar sesión")
		return
	}

	logAudit(r.Context(), h.pool, u, u.Usuario, "cambio_clave", map[string]any{"primer_acceso": u.DebeCambiarClave}, ip)
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "Contraseña actualizada correctamente",
		"rol":     u.Rol,
		"nombre":  u.NombreCompleto,
	})
}
