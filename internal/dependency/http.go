package dependency

import (
	"fmt"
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

	usecaseInstance, err := usecase.NewUsecase(cfg, authRepository)
	if err != nil {
		return fmt.Errorf("init usecase: %w", err)
	}

	httpHandler := http_handler.NewHandler(usecaseInstance, cfg.Auth.RefreshCookieSecure)
	httpHandler.RegisterRoutes(mux)
	return nil
}
