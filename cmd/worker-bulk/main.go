package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/mtmdi/sms-hub/internal/platform/config"
	"github.com/mtmdi/sms-hub/internal/platform/db"
	"github.com/mtmdi/sms-hub/internal/platform/logger"
	_ "github.com/rabbitmq/amqp091-go"
)

func main() {
	cfg, err := config.Load(config.ServiceWorkerBulk)
	if err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("failed to load worker-bulk config", slog.String("error", err.Error()))
		os.Exit(1)
	}
	log := logger.New(os.Stdout, string(cfg.Service), cfg.Plane, slog.LevelInfo)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewAppPool(ctx, cfg.DBAppURL, "smshub-worker-bulk", cfg.Pool.BulkMaxConns)
	if err != nil {
		log.Error("failed to initialize worker-bulk database pool", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer pool.Close()

	log.Info("worker-bulk scaffold ready (awaiting Phase 3 campaign/DLR consumer bindings)")
	<-ctx.Done()
	log.Info("shutting down worker-bulk")
}
