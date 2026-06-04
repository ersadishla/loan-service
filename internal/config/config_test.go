package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Addr != ":8080" {
		t.Errorf("Addr = %q, want :8080", cfg.Addr)
	}
	if cfg.ReadTimeout != 15*time.Second {
		t.Errorf("ReadTimeout = %s, want 15s", cfg.ReadTimeout)
	}
	if cfg.MaxBodyBytes != 1<<20 {
		t.Errorf("MaxBodyBytes = %d, want %d", cfg.MaxBodyBytes, 1<<20)
	}
}

func TestLoadFromEnv(t *testing.T) {
	t.Setenv("ADDR", ":9999")
	t.Setenv("AGREEMENT_BASE_URL", "https://docs.example.com/a")
	t.Setenv("WRITE_TIMEOUT", "9s")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Addr != ":9999" {
		t.Errorf("Addr = %q, want :9999", cfg.Addr)
	}
	if cfg.AgreementBaseURL != "https://docs.example.com/a" {
		t.Errorf("AgreementBaseURL = %q", cfg.AgreementBaseURL)
	}
	if cfg.WriteTimeout != 9*time.Second {
		t.Errorf("WriteTimeout = %s, want 9s", cfg.WriteTimeout)
	}
}

func TestLoadInvalidDurationFailsFast(t *testing.T) {
	t.Setenv("READ_TIMEOUT", "nope")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for invalid READ_TIMEOUT")
	}
}
