package http_handler

import (
	"net/http"
)

type handler struct {
	usecase Usecase
}

func NewHandler(usecase Usecase) *handler {
	return &handler{
		usecase: usecase,
	}
}

// RegisterRoutes maps every endpoint to its handler method.
// Uses Go 1.22+ ServeMux patterns ("METHOD /path/{param}"), e.g.:
//
//	mux.HandleFunc("GET /api/v1/something/{id}", h.GetSomething)
//	mux.HandleFunc("POST /api/v1/something", h.CreateSomething)
func (h *handler) RegisterRoutes(mux *http.ServeMux) {
}
