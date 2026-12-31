package config

import (
	"fmt"
	"strings"
	"time"
)

type RateLimitConfig struct {
	RegisterLimit     int
	RegisterWindow    time.Duration
	LoginLimit        int
	LoginWindow       time.Duration
	RefreshLimit      int
	RefreshWindow     time.Duration
	LogoutLimit       int
	LogoutWindow      time.Duration
	CardDetailsLimit  int
	CardDetailsWindow time.Duration
	TrustedProxies    []string
}

func LoadRateLimitConfig() (*RateLimitConfig, error) {
	registerLimit, err := getIntEnv("RATE_LIMIT_REGISTER_MAX", 5)
	if err != nil {
		return nil, err
	}
	registerWindow, err := getTimeDurationEnv("RATE_LIMIT_REGISTER_WINDOW", 15*time.Minute)
	if err != nil {
		return nil, err
	}
	loginLimit, err := getIntEnv("RATE_LIMIT_LOGIN_MAX", 5)
	if err != nil {
		return nil, err
	}
	loginWindow, err := getTimeDurationEnv("RATE_LIMIT_LOGIN_WINDOW", 15*time.Minute)
	if err != nil {
		return nil, err
	}
	refreshLimit, err := getIntEnv("RATE_LIMIT_REFRESH_MAX", 10)
	if err != nil {
		return nil, err
	}
	refreshWindow, err := getTimeDurationEnv("RATE_LIMIT_REFRESH_WINDOW", time.Minute)
	if err != nil {
		return nil, err
	}
	logoutLimit, err := getIntEnv("RATE_LIMIT_LOGOUT_MAX", 20)
	if err != nil {
		return nil, err
	}
	logoutWindow, err := getTimeDurationEnv("RATE_LIMIT_LOGOUT_WINDOW", time.Minute)
	if err != nil {
		return nil, err
	}
	cardDetailsLimit, err := getIntEnv("RATE_LIMIT_CARD_DETAILS_MAX", 10)
	if err != nil {
		return nil, err
	}
	cardDetailsWindow, err := getTimeDurationEnv("RATE_LIMIT_CARD_DETAILS_WINDOW", time.Minute)
	if err != nil {
		return nil, err
	}

	values := getEnv("RATE_LIMIT_TRUSTED_PROXIES", "")
	proxies := make([]string, 0)
	for _, value := range strings.Split(values, ",") {
		value = strings.TrimSpace(value)
		if value != "" {
			proxies = append(proxies, value)
		}
	}

	if registerLimit <= 0 || loginLimit <= 0 || refreshLimit <= 0 || logoutLimit <= 0 || cardDetailsLimit <= 0 {
		return nil, fmt.Errorf("rate limit maximums must be positive")
	}
	if registerWindow <= 0 || loginWindow <= 0 || refreshWindow <= 0 || logoutWindow <= 0 || cardDetailsWindow <= 0 {
		return nil, fmt.Errorf("rate limit windows must be positive")
	}

	return &RateLimitConfig{
		RegisterLimit:     registerLimit,
		RegisterWindow:    registerWindow,
		LoginLimit:        loginLimit,
		LoginWindow:       loginWindow,
		RefreshLimit:      refreshLimit,
		RefreshWindow:     refreshWindow,
		LogoutLimit:       logoutLimit,
		LogoutWindow:      logoutWindow,
		CardDetailsLimit:  cardDetailsLimit,
		CardDetailsWindow: cardDetailsWindow,
		TrustedProxies:    proxies,
	}, nil
}
