package config

import (
	"os"
	"strings"
	"time"
)

type ServerConfig struct {
	Address      string
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
}

// loadServerAddress returns SERVER_PORT when it is set. Otherwise it uses
// ":" + PORT, which is what hosting platforms usually provide. When neither
// is set it uses ":8080".
func loadServerAddress() string {
	if address, ok := os.LookupEnv("SERVER_PORT"); ok && strings.TrimSpace(address) != "" {
		return strings.TrimSpace(address)
	}
	if port, ok := os.LookupEnv("PORT"); ok && strings.TrimSpace(port) != "" {
		port = strings.TrimSpace(port)
		if strings.HasPrefix(port, ":") {
			return port
		}
		return ":" + port
	}
	return ":8080"
}

func LoadServerConfig() (*ServerConfig, error) {
	address := loadServerAddress()

	readTimeout, err := getTimeDurationEnv("SERVER_READ_TIMEOUT", 5*time.Second)
	if err != nil {
		return nil, err
	}
	writeTimeout, err := getTimeDurationEnv("SERVER_WRITE_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, err
	}
	idleTimeout, err := getTimeDurationEnv("SERVER_IDLE_TIMEOUT", 120*time.Second)
	if err != nil {
		return nil, err
	}

	return &ServerConfig{
		Address:      address,
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
		IdleTimeout:  idleTimeout,
	}, nil
}
