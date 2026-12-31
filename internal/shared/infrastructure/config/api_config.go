package config

type APIConfig struct {
	BaseURL string // e.g. "/api/v1" or "http://localhost:8080"
}

func LoadAPIConfig() (*APIConfig, error) {
	return &APIConfig{
		BaseURL: getEnv("API_BASE_URL", "/api/v1"),
	}, nil
}
