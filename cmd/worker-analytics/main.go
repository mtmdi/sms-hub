package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/mtmdi/sms-hub/internal/adapters/analytics/matomo"
	"github.com/mtmdi/sms-hub/internal/modules/analytics"
	"github.com/mtmdi/sms-hub/internal/platform/config"
	"github.com/mtmdi/sms-hub/internal/platform/db"
	"github.com/mtmdi/sms-hub/internal/platform/logger"
)

func main() {
	cfg, err := config.Load(config.ServiceWorkerAnalytics)
	if err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("failed to load worker-analytics config", slog.String("error", err.Error()))
		os.Exit(1)
	}
	log := logger.New(os.Stdout, string(cfg.Service), cfg.Plane, slog.LevelInfo)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewAppPool(ctx, cfg.DBAppURL, "smshub-worker-analytics", cfg.Pool.AnalyticsMaxConns)
	if err != nil {
		log.Error("failed to initialize worker-analytics database pool", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer pool.Close()

	worker := analytics.Worker{DefaultSite: cfg.MatomoSiteID, Pool: pool, Tracker: &matomo.Tracker{Endpoint: cfg.MatomoURL, Site: cfg.MatomoSiteID, Token: cfg.MatomoTokenAuth}}
	worker.Run(ctx, cfg.RabbitMQCoreURL)
}
