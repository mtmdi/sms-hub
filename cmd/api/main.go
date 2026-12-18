package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/mtmdi/sms-hub/internal/platform/config"
	"github.com/mtmdi/sms-hub/internal/platform/db"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
	"github.com/mtmdi/sms-hub/internal/platform/logger"
)

func main() {
	cfg, err := config.Load(config.ServiceAPI)
	if err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("failed to load config", slog.String("error", err.Error()))
		os.Exit(1)
	}
	log := logger.New(os.Stdout, string(cfg.Service), cfg.Plane, slog.LevelInfo)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewAppPool(ctx, cfg.DBAppURL, "smshub-api", cfg.Pool.AppMaxConns)
	if err != nil {
		log.Error("failed to initialize app database pool", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer pool.Close()

	router := chi.NewRouter()
	router.Use(httpx.SecurityHeaders)

	router.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"service": string(cfg.Service),
		})
	})

	router.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		pingCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(pingCtx); err != nil {
			httpx.WriteProblem(w, r, httpx.ProblemDetails{
				Title:     "Service Unavailable",
				Status:    http.StatusServiceUnavailable,
				Detail:    "primary postgresql readiness probe failed",
				ErrorCode: "ERR-SYS-003",
				TraceID:   r.Header.Get("X-Request-Id"),
			})
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{
			"status":  "ready",
			"service": string(cfg.Service),
		})
	})

	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteProblem(w, r, httpx.ProblemDetails{
			Title:     "Not Found",
			Status:    http.StatusNotFound,
			Detail:    "route is scaffolded for Phase 1B; endpoint handlers land in Phases 2-6",
			ErrorCode: "ERR-SYS-001",
			TraceID:   r.Header.Get("X-Request-Id"),
		})
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Info("starting control-plane api server", slog.String("addr", cfg.HTTPAddr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("api http server failed", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	log.Info("shutting down control-plane api server")
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("graceful shutdown error", slog.String("error", err.Error()))
	}
}
