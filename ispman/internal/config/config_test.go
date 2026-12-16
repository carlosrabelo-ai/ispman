package config

import "testing"

func TestLoad(t *testing.T) {
	t.Run("missing DATABASE_URL", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "")
		if _, err := Load(); err == nil {
			t.Fatal("expected error when DATABASE_URL is missing")
		}
	})

	t.Run("defaults and overrides", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/ispman")
		t.Setenv("HTTP_ADDR", ":9090")
		t.Setenv("AUTO_MIGRATE", "false")
		t.Setenv("SEED_DEMO", "0")
		t.Setenv("FREERADIUS_DEFAULT_SECRET", "s3cr3t")

		cfg, err := Load()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.HTTPAddr != ":9090" {
			t.Fatalf("HTTPAddr = %q, want :9090", cfg.HTTPAddr)
		}
		if cfg.AutoMigrate {
			t.Fatal("AutoMigrate = true, want false")
		}
		if cfg.SeedDemo {
			t.Fatal("SeedDemo = true, want false")
		}
		if cfg.FreeradiusDefaultSecret != "s3cr3t" {
			t.Fatalf("FreeradiusDefaultSecret = %q, want s3cr3t", cfg.FreeradiusDefaultSecret)
		}
	})
}
