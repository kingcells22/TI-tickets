package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port                  string
	AppBaseURL            string
	CookieSecure          bool
	TrustProxy            bool
	AllowedOrigins        map[string]struct{}
	DatabaseURL           string
	UploadDir             string
	MaxUploadTotalBytes   int64
	SessionTTL            time.Duration
	BootstrapAdminUser    string
	BootstrapAdminName    string
	BootstrapAdminPass    string
	StrictPasswordSymbols bool
	PasswordMinLength     int
	TelegramBotToken      string
	TelegramGroupID       int64
	TelegramAdminUserIDs  map[int64]struct{}
	LogLevel              string
}

func Load() (*Config, error) {
	cfg := &Config{
		Port:                  envOrDefault("PORT", "8080"),
		AppBaseURL:            strings.TrimRight(envOrDefault("APP_BASE_URL", "http://localhost:8080"), "/"),
		CookieSecure:          envBool("COOKIE_SECURE", false),
		TrustProxy:            envBool("TRUST_PROXY", false),
		AllowedOrigins:        parseSet(os.Getenv("ALLOWED_ORIGINS")),
		DatabaseURL:           strings.TrimSpace(os.Getenv("DATABASE_URL")),
		UploadDir:             envOrDefault("UPLOAD_DIR", "./uploads"),
		MaxUploadTotalBytes:   int64(envInt("MAX_UPLOAD_TOTAL_MB", 512)) * 1024 * 1024,
		SessionTTL:            time.Duration(envInt("SESSION_TTL_HOURS", 8)) * time.Hour,
		BootstrapAdminUser:    strings.ToLower(strings.TrimSpace(envOrDefault("BOOTSTRAP_ADMIN_USER", "knavarro"))),
		BootstrapAdminName:    strings.TrimSpace(envOrDefault("BOOTSTRAP_ADMIN_NAME", "Kenny Navarro")),
		BootstrapAdminPass:    os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"),
		StrictPasswordSymbols: envBool("STRICT_PASSWORD_SYMBOLS", false),
		PasswordMinLength:     envInt("PASSWORD_MIN_LENGTH", 10),
		TelegramBotToken:      strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN")),
		TelegramAdminUserIDs:  parseInt64Set(os.Getenv("TELEGRAM_ADMIN_USER_IDS")),
		LogLevel:              strings.ToLower(envOrDefault("LOG_LEVEL", "info")),
	}

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL es obligatorio")
	}
	if _, err := url.Parse(cfg.DatabaseURL); err != nil {
		return nil, fmt.Errorf("DATABASE_URL invalida: %w", err)
	}
	if cfg.PasswordMinLength < 8 || cfg.PasswordMinLength > 64 {
		cfg.PasswordMinLength = 10
	}
	if cfg.MaxUploadTotalBytes < 10*1024*1024 {
		cfg.MaxUploadTotalBytes = 10 * 1024 * 1024
	}
	if cfg.SessionTTL < 15*time.Minute || cfg.SessionTTL > 7*24*time.Hour {
		cfg.SessionTTL = 8 * time.Hour
	}

	if cfg.AppBaseURL != "" {
		if u, err := url.Parse(cfg.AppBaseURL); err == nil && u.Scheme != "" && u.Host != "" {
			cfg.AllowedOrigins[u.Scheme+"://"+u.Host] = struct{}{}
		}
	}

	if gidStr := strings.TrimSpace(os.Getenv("TELEGRAM_GROUP_ID")); gidStr != "" {
		gid, err := strconv.ParseInt(gidStr, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("TELEGRAM_GROUP_ID invalido: %w", err)
		}
		cfg.TelegramGroupID = gid
	}

	return cfg, nil
}

func (c *Config) TelegramEnabled() bool {
	return c.TelegramBotToken != "" && c.TelegramGroupID != 0
}

func envOrDefault(key, def string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	return v
}

func envBool(key string, def bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch v {
	case "true", "1", "yes", "si":
		return true
	case "false", "0", "no":
		return false
	default:
		return def
	}
}

func envInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func parseSet(raw string) map[string]struct{} {
	res := make(map[string]struct{})
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimRight(strings.TrimSpace(part), "/")
		if p != "" {
			res[p] = struct{}{}
		}
	}
	return res
}

func parseInt64Set(raw string) map[int64]struct{} {
	res := make(map[int64]struct{})
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if n, err := strconv.ParseInt(p, 10, 64); err == nil && n != 0 {
			res[n] = struct{}{}
		}
	}
	return res
}
