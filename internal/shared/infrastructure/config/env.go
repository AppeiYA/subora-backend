package config

type Config struct {
	App       AppConfig
	API       APIConfig
	DB        DBConfig
	Redis     RedisConfig
	Server    ServerConfig
	JWT       JWTConfig
	Frontend  FrontendConfig
	RateLimit RateLimitConfig
	Log       LogConfig
	Vibed     VibedConfig
}
