package dependency

import (
	"net/http"

	"github.com/fatedavi/be-saas-pos/init/config"
	"github.com/fatedavi/be-saas-pos/init/modules"
	http_handler "github.com/fatedavi/be-saas-pos/internal/handler/http"
	"github.com/fatedavi/be-saas-pos/internal/usecase"
)

// InitHTTPDependency wires repository -> usecase -> handler by hand.
//
// To add a component: create the repository/adapter, add its interface to
// internal/usecase/common.go, and pass it to usecase.NewUsecase here.
func InitHTTPDependency(mux *http.ServeMux, modules modules.Modules, cfg config.Main) {
	// somethingRepository := db.NewSomethingRepository(modules.DB)

	usecaseInstance := usecase.NewUsecase(cfg)

	httpHandler := http_handler.NewHandler(usecaseInstance)
	httpHandler.RegisterRoutes(mux)
}
