package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ti-tickets-v2/internal/config"
	"ti-tickets-v2/internal/db"
	"ti-tickets-v2/internal/handlers"
	"ti-tickets-v2/internal/security"
	"ti-tickets-v2/internal/telegram"
	"ti-tickets-v2/internal/web"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("Configuración inválida", "error", err)
		os.Exit(1)
	}

	level := slog.LevelInfo
	if cfg.LogLevel == "debug" {
		level = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})))

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("Error conectando a PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		slog.Error("Error ejecutando migraciones", "error", err)
		os.Exit(1)
	}

	if err := bootstrapAdmin(ctx, pool, cfg); err != nil {
		slog.Error("Error en bootstrap de Administrador inicial", "error", err)
		os.Exit(1)
	}

	if err := os.MkdirAll(cfg.UploadDir, 0o700); err != nil {
		slog.Error("No se pudo preparar directorio de adjuntos", "dir", cfg.UploadDir, "error", err)
		os.Exit(1)
	}

	sessions := security.NewSessionManager(pool, cfg.SessionTTL, cfg.CookieSecure, cfg.TrustProxy, cfg.AllowedOrigins)
	loginLimiter := security.NewRateLimiter(12, 10)
	userLoginLimiter := security.NewRateLimiter(6, 6)
	ticketLimiter := security.NewRateLimiter(20, 10)

	bot := telegram.NewBot(cfg.TelegramBotToken, cfg.TelegramGroupID, cfg.TelegramAdminUserIDs, pool, cfg.UploadDir)
	go bot.Start(ctx)

	// Limpieza periódica de sesiones expiradas y rate limiters
	go func() {
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cCtx, cCancel := context.WithTimeout(ctx, 10*time.Second)
				sessions.CleanupExpired(cCtx)
				cCancel()
				loginLimiter.Cleanup()
				userLoginLimiter.Cleanup()
				ticketLimiter.Cleanup()
			}
		}
	}()

	authH := handlers.NewAuthHandler(pool, sessions, cfg, loginLimiter, userLoginLimiter)
	ticketsH := handlers.NewTicketsHandler(pool, cfg, bot, ticketLimiter)
	bitacoraH := handlers.NewBitacoraHandler(pool, cfg)
	adminH := handlers.NewAdminHandler(pool, sessions, cfg)
	reportsH := handlers.NewReportsHandler(pool)

	mux := http.NewServeMux()

	// Healthcheck ligero para Docker
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		cCtx, cCancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cCancel()
		if err := pool.Ping(cCtx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"db_down"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	// Autenticación y primer acceso
	mux.HandleFunc("POST /api/auth/login", security.LimitJSONBody(authH.Login, 8<<10))
	mux.HandleFunc("POST /api/auth/logout", authH.Logout)
	mux.HandleFunc("GET /api/auth/me", sessions.RequireAuth(true, authH.Me))
	mux.HandleFunc("POST /api/auth/cambiar-clave", sessions.RequireAuth(true, security.LimitJSONBody(authH.CambiarClave, 8<<10)))

	// Portal público de tickets
	mux.HandleFunc("POST /api/tickets/create", ticketsH.Create)
	mux.HandleFunc("GET /api/tickets/qr", ticketsH.QRCode)

	// Rutas autenticadas (técnicos + admin)
	mux.HandleFunc("GET /api/tickets/list", sessions.RequireAuth(false, ticketsH.List))
	mux.HandleFunc("POST /api/tickets/create-manual", sessions.RequireAuth(false, security.LimitJSONBody(ticketsH.CreateManual, 32<<10)))
	mux.HandleFunc("PUT /api/tickets/{id}/resolve", sessions.RequireAuth(false, security.LimitJSONBody(ticketsH.Resolve, 16<<10)))
	mux.HandleFunc("GET /api/tickets/{id}/adjunto", sessions.RequireAuth(false, ticketsH.GetAttachment))
	mux.HandleFunc("GET /api/tickets/{id}/mensajes", sessions.RequireAuth(false, ticketsH.GetMessages))

	mux.HandleFunc("GET /api/bitacora", sessions.RequireAuth(false, bitacoraH.List))
	mux.HandleFunc("POST /api/bitacora", sessions.RequireAuth(false, security.LimitJSONBody(bitacoraH.Create, 32<<10)))
	mux.HandleFunc("PUT /api/bitacora/{id}", sessions.RequireAuth(false, security.LimitJSONBody(bitacoraH.Update, 32<<10)))

	mux.HandleFunc("GET /api/reports/mensual", sessions.RequireAuth(false, reportsH.Mensual))
	mux.HandleFunc("GET /api/personal/opciones", sessions.RequireAuth(false, adminH.TechOptions))

	// Rutas EXCLUSIVAS del Administrador Mayor
	mux.HandleFunc("GET /api/admin/metrics", sessions.RequireAdmin(adminH.Metrics))
	mux.HandleFunc("GET /api/admin/users", sessions.RequireAdmin(adminH.ListUsers))
	mux.HandleFunc("POST /api/admin/users", sessions.RequireAdmin(security.LimitJSONBody(adminH.CreateUser, 8<<10)))
	mux.HandleFunc("PUT /api/admin/users/{id}", sessions.RequireAdmin(security.LimitJSONBody(adminH.UpdateUser, 8<<10)))
	mux.HandleFunc("PATCH /api/admin/users/{id}/status", sessions.RequireAdmin(security.LimitJSONBody(adminH.SetUserStatus, 4<<10)))
	mux.HandleFunc("POST /api/admin/users/{id}/reset-password", sessions.RequireAdmin(adminH.ResetUserPassword))
	mux.HandleFunc("DELETE /api/admin/users/{id}", sessions.RequireAdmin(adminH.DeleteUser))
	mux.HandleFunc("GET /api/admin/sessions", sessions.RequireAdmin(adminH.Sessions))
	mux.HandleFunc("GET /api/admin/audit", sessions.RequireAdmin(adminH.Audit))
	mux.HandleFunc("GET /api/reports/semanal", sessions.RequireAdmin(reportsH.Semanal))

	// Frontend embebido (mismo origen, sin necesidad de nginx aparte ni CDNs)
	mux.Handle("/", web.Handler())

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           security.SecurityHeaders(cfg.CookieSecure, cfg.AllowedOrigins, mux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}

	go func() {
		slog.Info("Servidor OTIC Tickets v2 iniciado", "port", cfg.Port, "telegram_enabled", bot.Enabled())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("Error en servidor HTTP", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("Deteniendo servidor de forma segura...")
	sCtx, sCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer sCancel()
	_ = srv.Shutdown(sCtx)
}

func bootstrapAdmin(ctx context.Context, pool *pgxpool.Pool, cfg *config.Config) error {
	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM usuarios`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	pass := cfg.BootstrapAdminPass
	generated := false
	if pass == "" {
		var err error
		pass, err = security.GenerateTempPassword(16)
		if err != nil {
			return err
		}
		generated = true
	}
	hash, err := security.HashPassword(pass)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO usuarios (usuario, nombre_completo, password_hash, rol, activo, debe_cambiar_clave)
		VALUES ($1, $2, $3, 'admin', TRUE, TRUE)
	`, cfg.BootstrapAdminUser, cfg.BootstrapAdminName, hash)
	if err != nil {
		return err
	}
	if generated {
		slog.Warn("ADMINISTRADOR INICIAL CREADO — Guarda esta clave temporal (se exigirá cambio al ingresar)",
			"usuario", cfg.BootstrapAdminUser,
			"password_temporal", pass,
		)
	} else {
		slog.Info("Administrador inicial creado desde BOOTSTRAP_ADMIN_PASSWORD (se exigirá cambio al ingresar)",
			"usuario", cfg.BootstrapAdminUser,
		)
	}
	return nil
}
