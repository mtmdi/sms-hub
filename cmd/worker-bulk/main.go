package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/mtmdi/sms-hub/internal/adapters/sms/asanak"
	"github.com/mtmdi/sms-hub/internal/modules/campaigns"
	"github.com/mtmdi/sms-hub/internal/modules/crm"
	"github.com/mtmdi/sms-hub/internal/platform/config"
	"github.com/mtmdi/sms-hub/internal/platform/db"
	"github.com/mtmdi/sms-hub/internal/platform/logger"
	"github.com/mtmdi/sms-hub/internal/ports"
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

	aeadKey, err := resolveBulkAEADKey(cfg)
	if err != nil {
		log.Error("invalid worker-bulk AEAD key configuration", slog.String("error", err.Error()))
		os.Exit(1)
	}

	asanakAdapter, err := asanak.New(asanak.Config{
		BaseURL: os.Getenv("ASANAK_BASE_URL"),
		ResolveCreds: func(_ context.Context, _ string) (asanak.Credentials, error) {
			return asanak.Credentials{
				Username:       os.Getenv("ASANAK_USERNAME"),
				Password:       os.Getenv("ASANAK_PASSWORD"),
				AccountGroupID: os.Getenv("ASANAK_ACCOUNT_GROUP_ID"),
			}, nil
		},
	})
	if err != nil {
		log.Error("failed to initialize asanak adapter", slog.String("error", err.Error()))
		os.Exit(1)
	}

	crmSvc := crm.NewService(pool, []byte(cfg.AdminJWTSecret))
	cmpRepo := campaigns.NewPostgresRepository(pool, crmSvc)
	adapters := map[ports.ProviderCode]ports.SmsProviderPort{
		ports.ProviderAsanak: asanakAdapter,
	}
	cmpSvc := campaigns.NewService(campaigns.ServiceConfig{
		AEADSecret:       aeadKey,
		ShortLinkBaseURL: os.Getenv("SHORT_LINK_BASE_URL"),
	}, cmpRepo, adapters)

	coreQueue := campaigns.NewRabbitMQCoreQueue(cfg.RabbitMQCoreURL, os.Getenv("RABBITMQ_DLR_URL"))
	worker := campaigns.NewBulkWorker(campaigns.BulkWorkerConfig{}, cmpSvc, cmpRepo, adapters, coreQueue, log)

	log.Info("starting worker-bulk for campaign.bulk and dlr.reconcile")
	if err := worker.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Error("worker-bulk terminated with error", slog.String("error", err.Error()))
		os.Exit(1)
	}
	log.Info("shutting down worker-bulk")
}

func resolveBulkAEADKey(cfg config.Config) ([]byte, error) {
	if cfg.OTPAEADKeyHex != "" {
		b, err := hex.DecodeString(cfg.OTPAEADKeyHex)
		if err != nil || len(b) != 32 {
			return nil, errors.New("OTP_AEAD_KEY_HEX must decode to 32 bytes")
		}
		return b, nil
	}
	if cfg.Env == "development" {
		sum := sha256.Sum256([]byte("dev-aead:" + cfg.OTPAuthPepper))
		return sum[:], nil
	}
	return nil, errors.New("OTP_AEAD_KEY_HEX is required outside development")
}
