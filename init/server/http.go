package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"runtime/debug"
	"time"

	"go.elastic.co/apm/module/apmhttp/v2"

	"github.com/fatedavi/be-saas-pos/init/config"
	"github.com/fatedavi/be-saas-pos/init/modules"
	"github.com/fatedavi/be-saas-pos/internal/dependency"
)

func RunHTTPServer(ctx context.Context, cfg config.Main, repo modules.Modules) (*http.Server, error) {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("GET /healthz", healthHandler) // dipakai HEALTHCHECK Docker

	if err := dependency.InitHTTPDependency(mux, repo, cfg); err != nil {
		return nil, err
	}

	// Middlewares run outside-in: APM -> recovery -> access log -> mux
	var handler http.Handler = mux
	handler = accessLogMiddleware(handler)
	handler = recoveryMiddleware(handler)
	handler = apmhttp.Wrap(handler)

	httpServer := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.HttpServer.Port),
		Handler:           handler,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       30 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	go func() {
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("failed to run http server", "error", err)
			panic(err)
		}
	}()
	slog.Info("http server listening", "addr", httpServer.Addr)
	return httpServer, nil
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func recoveryMiddleware(next http.Handler) http.Handler {
	newLineRegex := regexp.MustCompile(`\r?\n`)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				slog.Error("panic happened",
					"panic_message", p,
					"panic_stacktrace", newLineRegex.ReplaceAllString(string(debug.Stack()), " "))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"status":"error","code":"GEN-008","message":"Internal server error","data":null}`))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func accessLogMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.Info("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds())
	})
}
