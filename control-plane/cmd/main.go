// Package main is the entrypoint for the agent-mesh control plane.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kasimmj/agent-mesh/control-plane/internal/api"
	"github.com/kasimmj/agent-mesh/control-plane/internal/orchestrator"
	"github.com/kasimmj/agent-mesh/control-plane/internal/registry"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	natsURL := getEnv("NATS_URL", "nats://localhost:4222")
	httpAddr := getEnv("HTTP_ADDR", ":8080")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	reg := registry.New()
	orch, err := orchestrator.New(natsURL, reg, logger)
	if err != nil {
		logger.Error("failed to start orchestrator", "err", err)
		os.Exit(1)
	}
	defer orch.Close()

	if err := orch.Start(ctx); err != nil {
		logger.Error("orchestrator failed", "err", err)
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:              httpAddr,
		Handler:           api.NewRouter(orch, reg),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("control plane listening", "addr", httpAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http server died", "err", err)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

func getEnv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
