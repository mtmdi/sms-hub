package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/mtmdi/sms-hub/internal/adapters/sms/asanak"
	"github.com/mtmdi/sms-hub/internal/modules/analytics"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	"github.com/mtmdi/sms-hub/internal/modules/businesses"
	"github.com/mtmdi/sms-hub/internal/modules/campaigns"
	"github.com/mtmdi/sms-hub/internal/modules/crm"
	"github.com/mtmdi/sms-hub/internal/modules/ocr"
	"github.com/mtmdi/sms-hub/internal/modules/otp"
	"github.com/mtmdi/sms-hub/internal/platform/broker"
	"github.com/mtmdi/sms-hub/internal/platform/cache"
	"github.com/mtmdi/sms-hub/internal/platform/config"
	"github.com/mtmdi/sms-hub/internal/platform/db"
	"github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
	"github.com/mtmdi/sms-hub/internal/platform/logger"
	"github.com/mtmdi/sms-hub/internal/platform/storage"
	"github.com/mtmdi/sms-hub/internal/ports"
	"github.com/redis/go-redis/v9"
)

func main() {
	if len(os.Args) > 1 {
		if os.Args[1] != "set-password" || auth.SetPassword(os.Args[2:], os.Stdin, os.Stdout) != nil {
			os.Stderr.WriteString("Admin password provisioning failed\n")
			os.Exit(1)
		}
		return
	}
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

	redisOpts, err := redis.ParseURL(cfg.RedisOTPURL)
	if err != nil {
		log.Error("invalid REDIS_OTP_URL", slog.String("error", err.Error()))
		os.Exit(1)
	}
	redisOTP := redis.NewClient(redisOpts)
	defer func() { _ = redisOTP.Close() }()

	aeadKey, err := resolveAEADKey(cfg)
	if err != nil {
		log.Error("invalid OTP AEAD configuration", slog.String("error", err.Error()))
		os.Exit(1)
	}

	asanakAdapter, err := asanak.New(asanak.Config{
		BaseURL:      os.Getenv("ASANAK_BASE_URL"),
		ResolveCreds: envAsanakCredentialsResolver,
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
				Title: "Service Unavailable", Status: http.StatusServiceUnavailable,
				Detail: "primary postgresql readiness probe failed", ErrorCode: "ERR-SYS-010", TraceID: r.Header.Get("X-Request-Id"),
			})
			return
		}
		if err := redisOTP.Ping(pingCtx).Err(); err != nil {
			httpx.WriteProblem(w, r, httpx.ProblemDetails{
				Title: "Service Unavailable", Status: http.StatusServiceUnavailable,
				Detail: "redis-otp readiness probe failed", ErrorCode: "ERR-SYS-010", TraceID: r.Header.Get("X-Request-Id"),
			})
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{
			"status":  "ready",
			"service": string(cfg.Service),
		})
	})

	bearerMW := auth.BearerAuthMiddleware([]byte(cfg.AdminJWTSecret), time.Now)
	auth.RegisterSessions(router, []byte(cfg.AdminJWTSecret), os.Getenv("OIDC_REDIRECT_URI"), auth.ConfiguredOIDC(), auth.ActiveAdmin(pool), auth.NewRedisRefreshStore(redisOTP), pool)
	crm.RegisterGeo(router, sqlcgen.New(pool), bearerMW)
	router.With(bearerMW).Get("/api/v1/auth/me", func(w http.ResponseWriter, r *http.Request) {
		claims, _ := auth.AdminFromContext(r.Context())
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"admin_user_id": claims.UserID,
			"display_name":  claims.DisplayName,
			"roles":         claims.Roles,
			"is_active":     true,
		})
	})

	apiKeyMW := auth.APIKeyAuthMiddleware(
		otpRepo.APIKeyLookup,
		[]auth.PepperVersion{{KeyID: cfg.OTPAuthPepperKeyID, Secret: []byte(cfg.OTPAuthPepper)}},
		"otp:send",
	)
	crmSvc := crm.NewService(pool, []byte(cfg.AdminJWTSecret))
	crm.RegisterRoutes(router, crmSvc, bearerMW)
	businesses.RegisterRoutes(router, pool, bearerMW, businesses.NetworkVerifier{})
	ocrService := ocr.Service{Pool: pool, Store: storage.Client{Endpoint: cfg.MinIOEndpoint, Access: cfg.MinIOAccessKey, Secret: cfg.MinIOSecretKey}, Broker: os.Getenv("RABBITMQ_OCR_URL")}
	ocr.RegisterRoutes(router, ocrService, []byte(cfg.AdminJWTSecret), bearerMW)
	ocrService.Run(ctx, cfg.OCRExtractTimeout)
	otp.RegisterOTPRoutes(router, otpSvc, apiKeyMW)
	otp.RegisterAdminOTPRoutes(router, otpSvc, bearerMW)

	cmpRepo := campaigns.NewPostgresRepository(pool, crmSvc)
	cmpSvc := campaigns.NewService(campaigns.ServiceConfig{
		AEADSecret:       aeadKey,
		ShortLinkBaseURL: os.Getenv("SHORT_LINK_BASE_URL"),
	}, cmpRepo, map[ports.ProviderCode]ports.SmsProviderPort{
		ports.ProviderAsanak: asanakAdapter,
	})
	analytics.RegisterRoutes(router, pool, []byte(cfg.AdminJWTSecret), bearerMW)
	campaigns.RegisterRoutes(router, cmpSvc, bearerMW)

	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteProblem(w, r, httpx.ProblemDetails{
			Title: "Not Found", Status: http.StatusNotFound,
			Detail: "endpoint implemented in subsequent roadmap phase", ErrorCode: "ERR-SYS-001", TraceID: r.Header.Get("X-Request-Id"),
		})
	})

	srv := &http.Server{
		Addr: cfg.HTTPAddr, Handler: router,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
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

func resolveAEADKey(cfg config.Config) ([]byte, error) {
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

func envAsanakCredentialsResolver(_ context.Context, _ string) (asanak.Credentials, error) {
	return asanak.Credentials{
		Username:       os.Getenv("ASANAK_USERNAME"),
		Password:       os.Getenv("ASANAK_PASSWORD"),
		AccountGroupID: os.Getenv("ASANAK_ACCOUNT_GROUP_ID"),
	}, nil
}
