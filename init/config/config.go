package config

import (
	"log/slog"
	"time"

	"github.com/joho/godotenv"

	"github.com/fatedavi/be-saas-pos/util"
)

type Main struct {
	HttpServer httpServer
	Log        log
	DbConfig   Database
	Auth       Auth
	Superadmin Superadmin
}

// Superadmin dipakai untuk membuat superadmin pertama saat app start (opsional).
// Dibuat hanya bila belum ada superadmin. Hapus password dari env setelah itu.
type Superadmin struct {
	Name     string
	Email    string
	Password string
}

// Auth menampung pengaturan login dan sesi.
type Auth struct {
	JWTSecret           string        // wajib, minimal 32 karakter
	AccessTokenTTL      time.Duration // umur access token
	RefreshTokenTTL     time.Duration // umur refresh token (cookie)
	MaxFailedAttempts   int           // percobaan gagal sebelum akun dikunci
	LockDuration        time.Duration // lama akun dikunci
	RefreshCookieSecure bool          // false hanya untuk dev lewat HTTP biasa
}

type httpServer struct {
	Port int
}

type log struct {
	Level     int
	Directory string
}

type Database struct {
	DriverName string
	Host       string
	Port       int
	Username   string
	Password   string
	DbName     string
	SslMode    string
}

func Load() *Main {
	err := godotenv.Load()
	if err != nil {
		slog.Warn("failed to load environment variables", "error", err)
	}
	return &Main{
		HttpServer: httpServer{
			Port: util.GetEnv("HTTP_PORT", 8000),
		},
		Log: log{
			Level:     util.GetEnv("LOG_LEVEL", -1),
			Directory: util.GetEnv("LOG_DIRECTORY", ""),
		},
		DbConfig: Database{
			DriverName: util.GetEnv("DB_DRIVER", "postgres"),
			Host:       util.GetEnv("DB_HOST", "localhost"),
			Port:       util.GetEnv("DB_PORT", 5432),
			Username:   util.GetEnv("DB_USERNAME", "postgres"),
			Password:   util.GetEnv("DB_PASSWORD", "postgres"),
			DbName:     util.GetEnv("DB_NAME", "kasora_db"),
			SslMode:    util.GetEnv("DB_SSL_MODE", "disable"),
		},
		Auth: Auth{
			JWTSecret:           util.GetEnv("JWT_SECRET", ""),
			AccessTokenTTL:      util.GetEnv("AUTH_ACCESS_TOKEN_TTL", 15*time.Minute),
			RefreshTokenTTL:     util.GetEnv("AUTH_REFRESH_TOKEN_TTL", 168*time.Hour),
			MaxFailedAttempts:   util.GetEnv("AUTH_MAX_FAILED_ATTEMPTS", 5),
			LockDuration:        util.GetEnv("AUTH_LOCK_DURATION", 15*time.Minute),
			RefreshCookieSecure: util.GetEnv("AUTH_COOKIE_SECURE", true),
		},
		Superadmin: Superadmin{
			Name:     util.GetEnv("SUPERADMIN_NAME", "Super Admin"),
			Email:    util.GetEnv("SUPERADMIN_EMAIL", ""),
			Password: util.GetEnv("SUPERADMIN_PASSWORD", ""),
		},
	}
}
