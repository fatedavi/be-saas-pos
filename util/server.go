package util

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

type Operation func(ctx context.Context) error

// GracefulShutdown waits for SIGINT/SIGTERM/SIGHUP, then runs every operation
// in parallel. The process is force-exited when timeout elapses.
func GracefulShutdown(ctx context.Context, timeout time.Duration, ops map[string]Operation) <-chan struct{} {
	wait := make(chan struct{})
	go func() {
		s := make(chan os.Signal, 1)
		signal.Notify(s, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
		<-s

		timeoutFunc := time.AfterFunc(timeout, func() {
			slog.Info("shutdown timeout elapsed, force exit app", "timeout_ms", timeout.Milliseconds())
			os.Exit(0)
		})
		defer timeoutFunc.Stop()

		var wg sync.WaitGroup
		for key, op := range ops {
			wg.Add(1)
			go func(name string, f Operation) {
				defer wg.Done()
				slog.Info("shutting down", "name", name)
				if err := f(ctx); err != nil {
					slog.Error("shutting down failed", "name", name, "error", err)
					return
				}
				slog.Info("shut down gracefully", "name", name)
			}(key, op)
		}
		wg.Wait()
		close(wait)
	}()
	return wait
}
