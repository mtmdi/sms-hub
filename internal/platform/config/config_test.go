package config

import "testing"

func TestLoadRejectsProdDSNInDevelopment(t *testing.T) {
	t.Setenv("SMSHUB_ENV", "development")
	t.Setenv("SMSHUB_DB_APP_URL", "postgres://smshub_prod_app:pw@192.168.1.27:5432/smshub_prod?sslmode=prefer")
	t.Setenv("SMSHUB_DB_EDGE_RO_URL", "")

	if _, err := Load(ServiceAPI); err == nil {
		t.Fatal("expected error when SMSHUB_DB_APP_URL targets smshub_prod in development")
	}
}

func TestLoadRedirectorRejectsAppDBURL(t *testing.T) {
	t.Setenv("SMSHUB_ENV", "development")
	t.Setenv("SMSHUB_DB_APP_URL", "postgres://smshub_dev_app:pw@192.168.1.27:5432/smshub_dev?sslmode=prefer")
	t.Setenv("SMSHUB_DB_EDGE_RO_URL", "postgres://smshub_dev_edge_ro:pw@192.168.1.27:5432/smshub_dev?sslmode=prefer")

	if _, err := Load(ServiceRedirector); err == nil {
		t.Fatal("expected error when redirector is configured with SMSHUB_DB_APP_URL")
	}
}

func TestLoadDefaults(t *testing.T) {
	t.Setenv("SMSHUB_ENV", "")
	t.Setenv("SMSHUB_DB_APP_URL", "postgres://smshub_dev_app:pw@192.168.1.27:5432/smshub_dev?sslmode=prefer")
	t.Setenv("SMSHUB_DB_EDGE_RO_URL", "")

	cfg, err := Load(ServiceAPI)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Timezone != "Asia/Tehran" {
		t.Fatalf("expected Asia/Tehran timezone, got %q", cfg.Timezone)
	}
	if cfg.Pool.OTPMaxConns != 24 || cfg.Pool.EdgeMaxConns != 16 {
		t.Fatalf("unexpected pool budgets: %+v", cfg.Pool)
	}
	if cfg.OTPLookupCapMs != 250 {
		t.Fatalf("expected default OTPLookupCapMs=250, got %d", cfg.OTPLookupCapMs)
	}
}

func TestBoundedOTPLookupCap(t *testing.T) {
	t.Setenv("OTP_LOCAL_ID_LOOKUP_CAP_MS", "999")
	cfg, err := Load(ServiceWorkerOTP)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.OTPLookupCapMs != 500 {
		t.Fatalf("expected upper bound 500, got %d", cfg.OTPLookupCapMs)
	}

	t.Setenv("OTP_LOCAL_ID_LOOKUP_CAP_MS", "100")
	cfg2, _ := Load(ServiceWorkerOTP)
	if cfg2.OTPLookupCapMs != 250 {
		t.Fatalf("expected lower bound 250, got %d", cfg2.OTPLookupCapMs)
	}
}
