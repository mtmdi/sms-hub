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
	cfg, err := config.Load(config.ServiceWorkerOTP)
	if err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("failed to load worker-otp config", slog.String("error", err.Error()))
		os.Exit(1)
	}
	log := logger.New(os.Stdout, string(cfg.Service), cfg.Plane, slog.LevelInfo)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewOTPPool(ctx, cfg.DBAppURL, "smshub-worker-otp", cfg.Pool.OTPMaxConns)
	if err != nil {
		log.Error("failed to initialize worker-otp database pool", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer pool.Close()

	log.Info("worker-otp scaffold ready (awaiting Phase 4 consumer bindings)")
	<-ctx.Done()
	log.Info("shutting down worker-otp")
}
