package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadVibedConfig(t *testing.T) {
	t.Run("development accepts test key", func(t *testing.T) {
		t.Setenv("VIBED_BASE_URL", "https://vibed.cards/api/v1/")
		t.Setenv("VIBED_API_KEY", "vbd_test_abc123")
		t.Setenv("VIBED_WEBHOOK_SECRET", "whsec_test")
		t.Setenv("VIBED_REQUEST_TIMEOUT", "3s")

		cfg, err := LoadVibedConfig(DevEnv)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.BaseURL != "https://vibed.cards/api/v1" {
			t.Errorf("BaseURL = %q", cfg.BaseURL)
		}
		if cfg.IsLive() {
			t.Error("test key reported as live")
		}
		if cfg.RequestTimeout != 3*time.Second {
			t.Errorf("RequestTimeout = %v", cfg.RequestTimeout)
		}
	})

	t.Run("production accepts live key", func(t *testing.T) {
		t.Setenv("VIBED_API_KEY", "vbd_live_abc123")
		t.Setenv("VIBED_WEBHOOK_SECRET", "whsec_live")
		cfg, err := LoadVibedConfig(ProdEnv)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !cfg.IsLive() {
			t.Error("live key not reported as live")
		}
		if cfg.BaseURL != "https://vibed.cards/api/v1" {
			t.Errorf("default BaseURL = %q", cfg.BaseURL)
		}
	})

	t.Run("staging and test accept test key", func(t *testing.T) {
		for _, env := range []Environment{TestEnv, StagingEnv} {
			t.Setenv("VIBED_API_KEY", "vbd_test_abc123")
			t.Setenv("VIBED_WEBHOOK_SECRET", "whsec_test")
			if _, err := LoadVibedConfig(env); err != nil {
				t.Fatalf("%s: unexpected error: %v", env, err)
			}
		}
	})

	cases := []struct {
		name    string
		env     Environment
		key     string
		wantErr string
	}{
		{"missing key", DevEnv, "", "required"},
		{"test key in production", ProdEnv, "vbd_test_abc123", "vbd_live_"},
		{"live key in development", DevEnv, "vbd_live_abc123", "vbd_test_"},
		{"staging refuses live key", StagingEnv, "vbd_live_abc123", "vbd_test_"},
		{"prefix without value", DevEnv, "vbd_test_", "vbd_test_"},
		{"wrong prefix", TestEnv, "pk_test_abc123", "vbd_test_"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("VIBED_API_KEY", tc.key)
			t.Setenv("VIBED_WEBHOOK_SECRET", "whsec_test")
			_, err := LoadVibedConfig(tc.env)
			if err == nil {
				t.Fatalf("expected error containing %q", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want it to contain %q", err.Error(), tc.wantErr)
			}
			if tc.key != "" && tc.key != VibedTestKeyPrefix && tc.key != VibedLiveKeyPrefix && strings.Contains(err.Error(), tc.key) {
				t.Fatalf("error leaks the API key: %q", err.Error())
			}
		})
	}

	t.Run("webhook secret is required", func(t *testing.T) {
		t.Setenv("VIBED_API_KEY", "vbd_test_abc123")
		t.Setenv("VIBED_WEBHOOK_SECRET", "")
		if _, err := LoadVibedConfig(DevEnv); err == nil {
			t.Fatal("expected error for missing webhook secret")
		}
	})
}
