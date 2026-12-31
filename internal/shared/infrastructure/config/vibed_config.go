package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	VibedTestKeyPrefix = "vbd_test_"
	VibedLiveKeyPrefix = "vbd_live_"
)

// VibedConfig holds the server-only Vibed Cards API settings. The API key and
// webhook secret must never be logged or sent to a client.
type VibedConfig struct {
	BaseURL        string
	APIKey         string
	WebhookSecret  string
	RequestTimeout time.Duration
}

// IsLive reports whether the configured key is a live (real money) key.
func (c VibedConfig) IsLive() bool {
	return strings.HasPrefix(c.APIKey, VibedLiveKeyPrefix)
}

// LoadVibedConfig reads the Vibed settings. The key prefix must match the
// environment: development, test and staging need vbd_test_; production needs
// vbd_live_. Missing or mismatched keys stop the app from starting.
func LoadVibedConfig(env Environment) (*VibedConfig, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(getEnv("VIBED_BASE_URL", "https://vibed.cards/api/v1")), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("VIBED_BASE_URL must not be empty")
	}

	rawKey, ok := os.LookupEnv("VIBED_API_KEY")
	if !ok || strings.TrimSpace(rawKey) == "" {
		return nil, fmt.Errorf("VIBED_API_KEY is required but not set")
	}
	apiKey := strings.TrimSpace(rawKey)

	requiredPrefix := VibedTestKeyPrefix
	if env == ProdEnv {
		requiredPrefix = VibedLiveKeyPrefix
	}
	if !strings.HasPrefix(apiKey, requiredPrefix) || len(apiKey) == len(requiredPrefix) {
		return nil, fmt.Errorf("VIBED_API_KEY must be a %s key for APP_ENV=%s", requiredPrefix, env)
	}

	webhookSecret, ok := os.LookupEnv("VIBED_WEBHOOK_SECRET")
	if !ok || strings.TrimSpace(webhookSecret) == "" {
		return nil, fmt.Errorf("VIBED_WEBHOOK_SECRET is required but not set")
	}

	timeout, err := getTimeDurationEnv("VIBED_REQUEST_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, err
	}
	if timeout <= 0 {
		return nil, fmt.Errorf("VIBED_REQUEST_TIMEOUT must be positive")
	}

	return &VibedConfig{
		BaseURL:        baseURL,
		APIKey:         apiKey,
		WebhookSecret:  webhookSecret,
		RequestTimeout: timeout,
	}, nil
}
