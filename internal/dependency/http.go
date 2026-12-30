package dependency

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/fatedavi/be-saas-pos/init/config"
	"github.com/fatedavi/be-saas-pos/init/modules"
	http_handler "github.com/fatedavi/be-saas-pos/internal/handler/http"
	"github.com/fatedavi/be-saas-pos/internal/repository/db"
	"github.com/fatedavi/be-saas-pos/internal/usecase"
)

// InitHTTPDependency wires repository -> usecase -> handler by hand.
//
// To add a component: create the repository/adapter, add its interface to
// internal/usecase/common.go, and pass it to usecase.NewUsecase here.
func InitHTTPDependency(mux *http.ServeMux, modules modules.Modules, cfg config.Main) error {
	authRepository := db.NewAuthRepository(modules.DB)
	merchantRepository := db.NewMerchantRepository(modules.DB)
	configRepository := db.NewConfigRepository(modules.DB)

	usecaseInstance, err := usecase.NewUsecase(cfg, authRepository, merchantRepository, configRepository, db.NewAuditRepository(modules.DB))
	if err != nil {
		return fmt.Errorf("init usecase: %w", err)
	}

	httpHandler := http_handler.NewHandler(usecaseInstance, cfg.Auth.RefreshCookieSecure)
	httpHandler.RegisterRoutes(mux)
	return nil
}

// BootstrapSuperadmin membuat superadmin pertama dari SUPERADMIN_EMAIL/SUPERADMIN_PASSWORD
// bila belum ada superadmin. Dipanggil sekali saat app start.
func BootstrapSuperadmin(ctx context.Context, modules modules.Modules, cfg config.Main) error {
	created, err := usecase.EnsureSuperadmin(ctx, cfg.Superadmin, db.NewMerchantRepository(modules.DB), usecase.NewRules(db.NewConfigRepository(modules.DB)))
	if err != nil {
		return fmt.Errorf("bootstrap superadmin: %w", err)
	}
	if created {
		slog.Info("superadmin created from environment; remove SUPERADMIN_PASSWORD from the environment now")
	}
	return nil
}
