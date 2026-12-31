package config

import (
	"github.com/joho/godotenv"
)

func Load() (*Config, error) {
	_ = godotenv.Load()

	appConfig, err := LoadAppConfig()
	if err != nil {
		return nil, err
	}

	dbConfig, err := LoadDBConfig()
	if err != nil {
		return nil, err
	}

	redisConfig, err := LoadRedisConfig()
	if err != nil {
		return nil, err
	}

	apiConfig, err := LoadAPIConfig()
	if err != nil {
		return nil, err
	}

	serverConfig, err := LoadServerConfig()
	if err != nil {
		return nil, err
	}

	var jwtConfig *JWTConfig
	if appConfig.Env == ProdEnv {
		jwtConfig, err = ProdLoadJWTConfig()
	} else {
		jwtConfig, err = LoadJWTConfig()
	}
	if err != nil {
		return nil, err
	}

	frontendConfig, err := LoadFrontendConfig()
	if err != nil {
		return nil, err
	}

	rateLimitConfig, err := LoadRateLimitConfig()
	if err != nil {
		return nil, err
	}

	vibedConfig, err := LoadVibedConfig(appConfig.Env)
	if err != nil {
		return nil, err
	}

	logConfig, err := LoadLogConfig(appConfig.Env)
	if err != nil {
		return nil, err
	}

	return &Config{
		App:       *appConfig,
		API:       *apiConfig,
		DB:        *dbConfig,
		Redis:     *redisConfig,
		Server:    *serverConfig,
		JWT:       *jwtConfig,
		Frontend:  *frontendConfig,
		RateLimit: *rateLimitConfig,
		Log:       *logConfig,
		Vibed:     *vibedConfig,
	}, nil
}
