package config

import (
	"log/slog"

	"github.com/joho/godotenv"

	"github.com/fatedavi/be-saas-pos/util"
)

type Main struct {
	HttpServer httpServer
	Log        log
	DbConfig   Database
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
	}
}
