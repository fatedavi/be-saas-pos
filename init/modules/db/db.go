package db

import (
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	_ "github.com/lib/pq"

	"github.com/fatedavi/be-saas-pos/init/config"
	"github.com/fatedavi/be-saas-pos/init/modules"
)

type DBModule struct {
	config config.Database
	db     *sql.DB
}

func NewDBModule(cfg config.Main) *DBModule {
	return &DBModule{
		config: cfg.DbConfig,
	}
}

func (d *DBModule) Init(modules *modules.Modules) error {
	var err error
	d.db, err = d.connect(d.config)
	if err != nil {
		return fmt.Errorf("main db: %w", err)
	}
	modules.DB = d.db
	return nil
}

func (d *DBModule) Close() error {
	d.safeClose(d.db, "main")
	return nil
}

func (d *DBModule) connect(cfg config.Database) (*sql.DB, error) {
	dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		cfg.Host, cfg.Port, cfg.Username, cfg.Password, cfg.DbName, cfg.SslMode)

	db, err := sql.Open(cfg.DriverName, dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to create database client: %w", err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(25)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	slog.Info("database connected successfully", "host", cfg.Host, "dbname", cfg.DbName)
	return db, nil
}

func (d *DBModule) safeClose(db *sql.DB, name string) {
	if db == nil {
		return
	}
	if err := db.Close(); err != nil {
		slog.Error("failed to close database", "name", name, "error", err)
		return
	}
	slog.Info("database connection closed", "name", name)
}
