package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/fatedavi/be-saas-pos/init/config"
	"github.com/fatedavi/be-saas-pos/init/logger"
	"github.com/fatedavi/be-saas-pos/init/modules"
	"github.com/fatedavi/be-saas-pos/init/modules/db"
	"github.com/fatedavi/be-saas-pos/init/server"
	"github.com/fatedavi/be-saas-pos/internal/dependency"
	"github.com/fatedavi/be-saas-pos/util"
)

var cfg *config.Main

func init() {
	cfg = config.Load()
	logger.Load(*cfg)
}

func initServiceModules(cfg config.Main) *modules.Modules {
	dbModule := db.NewDBModule(cfg)
	return modules.LoadModules(dbModule)
}

func main() {
	runServer()
}

func runServer() {
	modules := initServiceModules(*cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := dependency.BootstrapSuperadmin(ctx, *modules, *cfg); err != nil {
		slog.Error("failed to bootstrap superadmin", "error", err)
		return
	}

	httpServer, err := server.RunHTTPServer(ctx, *cfg, *modules)
	if err != nil {
		slog.Error("failed to run http server", "error", err)
		return
	}

	wait := util.GracefulShutdown(ctx, 5*time.Second, map[string]util.Operation{
		"modules": func(ctx context.Context) error {
			return modules.Close()
		},
		"http": func(ctx context.Context) error {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			return httpServer.Shutdown(shutdownCtx)
		},
	})
	<-wait
}
