package http_handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/fatedavi/be-saas-pos/util"
)

// Usecase is everything the HTTP handler needs from the business layer.
// Add one method per endpoint, e.g.:
//
//	GetSomething(ctx context.Context, req entity.GetSomethingReq) (entity.Something, error)
type Usecase interface {
}

type errorResponse struct {
	Message string `json:"message"`
}

// writeJSON writes body as JSON with the given status code.
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("failed to encode response", "error", err)
	}
}

// decodeJSON reads the request body into dst and rejects unknown fields.
func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return util.ErrInvalidArgument
	}
	return nil
}

// writeError maps sentinel errors from the usecase layer to HTTP status codes.
func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, util.ErrResourceNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Message: "resource not found"})
	case errors.Is(err, util.ErrInvalidArgument):
		writeJSON(w, http.StatusBadRequest, errorResponse{Message: "invalid argument"})
	case errors.Is(err, util.ErrDuplicateEntry):
		writeJSON(w, http.StatusConflict, errorResponse{Message: "duplicate entry"})
	case errors.Is(err, util.ErrHttpTimeout):
		writeJSON(w, http.StatusGatewayTimeout, errorResponse{Message: "request timeout"})
	case errors.Is(err, util.ErrFeatureUnimplemented):
		writeJSON(w, http.StatusNotImplemented, errorResponse{Message: "feature is incomplete"})
	default:
		writeJSON(w, http.StatusInternalServerError, errorResponse{Message: "internal server error"})
	}
}

// remove once the first handler uses these helpers
var (
	_ = writeJSON
	_ = decodeJSON
	_ = writeError
)
