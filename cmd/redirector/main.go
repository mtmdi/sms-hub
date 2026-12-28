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
	"github.com/mtmdi/sms-hub/internal/platform/cache"
	"github.com/mtmdi/sms-hub/internal/platform/config"
	"github.com/mtmdi/sms-hub/internal/platform/db"
	"github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
	"github.com/mtmdi/sms-hub/internal/platform/logger"
	"github.com/redis/go-redis/v9"
)

func main() {
	cfg, err := config.Load(config.ServiceRedirector)
	if err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("failed to load redirector config", slog.String("error", err.Error()))
		os.Exit(1)
	}
	log := logger.New(os.Stdout, string(cfg.Service), cfg.Plane, slog.LevelInfo)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	edgePool, err := db.NewEdgeReadOnlyPool(ctx, cfg.DBEdgeROURL, "smshub-redirector", cfg.Pool.EdgeMaxConns)
	if err != nil {
		log.Error("failed to initialize edge_ro pool", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer edgePool.Close()

	redisOpts, err := redis.ParseURL(cfg.RedisEdgeURL)
	if err != nil {
		log.Error("invalid REDIS_EDGE_URL", slog.String("error", err.Error()))
		os.Exit(1)
	}
	redisOpts.ContextTimeoutEnabled = true
	redisOpts.MaxRetries = -1
	edgeRedis := redis.NewClient(redisOpts)
	defer func() { _ = edgeRedis.Close() }()

	queries := sqlcgen.New(edgePool)

	router := chi.NewRouter()
	router.Use(httpx.SecurityHeaders)

	router.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"service": string(cfg.Service),
		})
	})

	router.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		probeCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if _, err := queries.CheckDatabaseHealth(probeCtx); err != nil {
			httpx.WriteProblem(w, r, httpx.ProblemDetails{
				Title:     "Service Unavailable",
				Status:    http.StatusServiceUnavailable,
				Detail:    "edge_ro database readiness probe failed",
				ErrorCode: "ERR-SYS-003",
				TraceID:   r.Header.Get("X-Request-Id"),
			})
			return
		}
		if err := edgeRedis.Ping(probeCtx).Err(); err != nil {
			httpx.WriteProblem(w, r, httpx.ProblemDetails{
				Title:     "Service Unavailable",
				Status:    http.StatusServiceUnavailable,
				Detail:    "redis-edge readiness probe failed",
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

	edge := cache.EdgeHandler(ctx, edgeRedis, queries, cfg.RabbitMQCoreURL)
	router.Handle("/{short_code}", edge)
	router.NotFound(edge.ServeHTTP)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}

	go func() {
		log.Info("starting isolated edge redirector", slog.String("addr", cfg.HTTPAddr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("redirector http server failed", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	log.Info("shutting down edge redirector")
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("graceful shutdown error", slog.String("error", err.Error()))
	}
}
