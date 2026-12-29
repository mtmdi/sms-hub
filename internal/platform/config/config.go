// Package config loads typed runtime configuration for SMS-hub services running
// on SMS-hub (192.168.1.28) against external shared PostgreSQL 16 (192.168.1.27).
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// ServiceName identifies one of the five isolated Go binaries.
type ServiceName string

const (
	ServiceAPI             ServiceName = "api"
	ServiceRedirector      ServiceName = "redirector"
	ServiceWorkerOTP       ServiceName = "worker-otp"
	ServiceWorkerBulk      ServiceName = "worker-bulk"
	ServiceWorkerAnalytics ServiceName = "worker-analytics"
)

// PoolBudgets captures NFR-SCALE-006 shared-postgress connection limits.
type PoolBudgets struct {
	AppMaxConns       int32
	OTPMaxConns       int32
	BulkMaxConns      int32
	AnalyticsMaxConns int32
	EdgeMaxConns      int32
}

// Config holds environment-derived runtime configuration for a service process.
type Config struct {
	Env              string
	Service          ServiceName
	Plane            string
	Timezone         string
	HTTPAddr         string
	ShutdownTimeout  time.Duration
	DBAppURL         string
	DBEdgeROURL      string
	RedisOTPURL      string
	RedisEdgeURL     string
	RabbitMQOTPURL   string
	RabbitMQCoreURL  string
	MinIOEndpoint    string
	MinIOBucket      string
	MinIOAccessKey   string
	MinIOSecretKey   string
	MatomoURL        string
	MatomoSiteID     string
	MatomoTokenAuth  string
	OTPAuthPepper      string
	OTPAuthPepperKeyID string
	OTPAEADKeyHex      string
	OTPAEADKeyID       string
	AdminJWTSecret     string
	OTPLookupCapMs     int
	OCRExtractTimeout  time.Duration
	Pool               PoolBudgets
}

// Load reads environment variables for the given service and validates dev safety guards.
func Load(service ServiceName) (Config, error) {
	cfg := Config{
		Env:             envOrDefault("SMSHUB_ENV", "development"),
		Service:         service,
		Plane:           planeForService(service),
		Timezone:        envOrDefault("TZ", "Asia/Tehran"),
		HTTPAddr:        envOrDefault("HTTP_ADDR", defaultHTTPAddr(service)),
		ShutdownTimeout: durationOrDefault("SHUTDOWN_TIMEOUT", 15*time.Second),
		DBAppURL:        strings.TrimSpace(os.Getenv("SMSHUB_DB_APP_URL")),
		DBEdgeROURL:     strings.TrimSpace(os.Getenv("SMSHUB_DB_EDGE_RO_URL")),
		RedisOTPURL:     envOrDefault("REDIS_OTP_URL", "redis://redis-otp:6379/0"),
		RedisEdgeURL:    envOrDefault("REDIS_EDGE_URL", "redis://redis-edge:6379/0"),
		RabbitMQOTPURL:  strings.TrimSpace(os.Getenv("RABBITMQ_OTP_URL")),
		RabbitMQCoreURL: strings.TrimSpace(os.Getenv("RABBITMQ_CORE_URL")),
		MinIOEndpoint:   envOrDefault("MINIO_ENDPOINT", "minio:9000"),
		MinIOBucket:     envOrDefault("MINIO_BUCKET", "ocr-transient"),
		MinIOAccessKey:  strings.TrimSpace(os.Getenv("MINIO_ROOT_USER")),
		MinIOSecretKey:  strings.TrimSpace(os.Getenv("MINIO_ROOT_PASSWORD")),
		MatomoURL:          strings.TrimSpace(os.Getenv("MATOMO_URL")),
		MatomoSiteID:       envOrDefault("MATOMO_SITE_ID", "1"),
		MatomoTokenAuth:    strings.TrimSpace(os.Getenv("MATOMO_TOKEN_AUTH")),
		OTPAuthPepper:      envOrDefault("OTP_AUTH_PEPPER", "dev-only-pepper-change-me"),
		OTPAuthPepperKeyID: envOrDefault("OTP_AUTH_PEPPER_KEY_ID", "pepper-v1"),
		OTPAEADKeyHex:      strings.TrimSpace(os.Getenv("OTP_AEAD_KEY_HEX")),
		OTPAEADKeyID:       envOrDefault("OTP_AEAD_KEY_ID", "aead-v1"),
		AdminJWTSecret:     strings.TrimSpace(os.Getenv("ADMIN_JWT_SECRET")),
		OTPLookupCapMs:     boundedIntOrDefault("OTP_LOCAL_ID_LOOKUP_CAP_MS", 250, 250, 500),
		Pool: PoolBudgets{
			AppMaxConns:       int32OrDefault("DB_POOL_APP_MAX_CONNS", 24),
			OTPMaxConns:       int32OrDefault("DB_POOL_OTP_MAX_CONNS", 24),
			BulkMaxConns:      int32OrDefault("DB_POOL_BULK_MAX_CONNS", 16),
			AnalyticsMaxConns: int32OrDefault("DB_POOL_ANALYTICS_MAX_CONNS", 12),
			EdgeMaxConns:      int32OrDefault("DB_POOL_EDGE_MAX_CONNS", 16),
		},
	}

	if service == ServiceAPI {
		minutes, err := strconv.Atoi(envOrDefault("OCR_EXTRACT_TIMEOUT_MINUTES", "60"))
		if err != nil || minutes < 5 || minutes > 180 {
			return Config{}, fmt.Errorf("OCR_EXTRACT_TIMEOUT_MINUTES must be an integer from 5 to 180")
		}
		cfg.OCRExtractTimeout = time.Duration(minutes) * time.Minute
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate enforces process bulkhead and development-vs-production database isolation.
func (c Config) Validate() error {
	if c.Env == "development" {
		if err := ensureDevSafeDSN("SMSHUB_DB_APP_URL", c.DBAppURL); err != nil {
			return err
		}
		if err := ensureDevSafeDSN("SMSHUB_DB_EDGE_RO_URL", c.DBEdgeROURL); err != nil {
			return err
		}
	}
	if c.Service == ServiceRedirector && c.DBAppURL != "" {
		return fmt.Errorf("redirector bulkhead violation: SMSHUB_DB_APP_URL must not be configured for edge redirector")
	}
	return nil
}

func ensureDevSafeDSN(name, rawDSN string) error {
	if rawDSN == "" {
		return nil
	}
	if strings.Contains(strings.ToLower(rawDSN), "smshub_prod") {
		return fmt.Errorf("safety guard blocked %s targeting smshub_prod while SMSHUB_ENV=development", name)
	}
	parsed, err := url.Parse(rawDSN)
	if err != nil {
		return fmt.Errorf("invalid %s URL: %w", name, err)
	}
	dbName := strings.TrimPrefix(parsed.Path, "/")
	if dbName != "" && dbName != "smshub_dev" {
		return fmt.Errorf("safety guard blocked %s targeting database %q (expected smshub_dev in development)", name, dbName)
	}
	return nil
}

func planeForService(s ServiceName) string {
	switch s {
	case ServiceRedirector:
		return "edge-dmz"
	case ServiceWorkerOTP:
		return "otp-plane"
	case ServiceWorkerBulk:
		return "bulk-plane"
	case ServiceWorkerAnalytics:
		return "analytics-plane"
	default:
		return "control-plane"
	}
}

func defaultHTTPAddr(s ServiceName) string {
	if s == ServiceRedirector {
		return ":8081"
	}
	return ":8080"
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func int32OrDefault(key string, fallback int32) int32 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || n <= 0 {
		return fallback
	}
	return int32(n)
}

func boundedIntOrDefault(key string, fallback, minVal, maxVal int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	if n < minVal {
		return minVal
	}
	if n > maxVal {
		return maxVal
	}
	return n
}

func durationOrDefault(key string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}
