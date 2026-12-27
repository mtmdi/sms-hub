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
	"time"

	"github.com/mtmdi/sms-hub/internal/adapters/sms/asanak"
	"github.com/mtmdi/sms-hub/internal/modules/otp"
	"github.com/mtmdi/sms-hub/internal/platform/broker"
	"github.com/mtmdi/sms-hub/internal/platform/cache"
	"github.com/mtmdi/sms-hub/internal/platform/config"
	"github.com/mtmdi/sms-hub/internal/platform/db"
	"github.com/mtmdi/sms-hub/internal/platform/logger"
	"github.com/mtmdi/sms-hub/internal/ports"
	"github.com/redis/go-redis/v9"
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

	redisOpts, err := redis.ParseURL(cfg.RedisOTPURL)
	if err != nil {
		log.Error("invalid REDIS_OTP_URL", slog.String("error", err.Error()))
		os.Exit(1)
	}
	redisOTP := redis.NewClient(redisOpts)
	defer func() { _ = redisOTP.Close() }()

	aeadKey, err := resolveWorkerAEADKey(cfg)
	if err != nil {
		log.Error("invalid OTP AEAD configuration", slog.String("error", err.Error()))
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

	otpRepo := otp.NewPostgresRepository(pool, map[ports.ProviderCode]ports.SmsProviderPort{
		ports.ProviderAsanak: asanakAdapter,
	})
	otpStore := cache.NewRedisOTPStore(redisOTP)
	otpQueue := broker.NewRabbitMQOTPQueue(cfg.RabbitMQOTPURL)
	otpSvc := otp.NewService(otp.ServiceConfig{
		AuthPepper:       []byte(cfg.OTPAuthPepper),
		AuthPepperKeyID:  cfg.OTPAuthPepperKeyID,
		AEADKey:          aeadKey,
		AEADKeyID:        cfg.OTPAEADKeyID,
		LocalIDLookupCap: time.Duration(cfg.OTPLookupCapMs) * time.Millisecond,
		Logger:           log,
	}, otpRepo, otpStore, otpQueue, nil)

	log.Info("worker-otp starting otp.dispatch consumer", slog.String("queue", broker.QueueOTPDispatch))
	if err := otpQueue.ConsumeOTPDispatch(ctx, func(c context.Context, job broker.OTPDispatchMessage) error {
		_, err := otpSvc.ProcessDispatchJob(c, job)
		return err
	}); err != nil {
		log.Error("worker-otp consumer exited with error", slog.String("error", err.Error()))
		os.Exit(1)
	}
	log.Info("shutting down worker-otp cleanly")
}

func resolveWorkerAEADKey(cfg config.Config) ([]byte, error) {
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
