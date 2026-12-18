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
}
