package config

import "fmt"

type Environment string

var (
	DevEnv     Environment = "development"
	TestEnv    Environment = "test"
	StagingEnv Environment = "staging"
	ProdEnv    Environment = "production"
)

func (e Environment) IsValid() bool {
	return e == DevEnv || e == StagingEnv || e == ProdEnv || e == TestEnv
}

type AppConfig struct {
	Env Environment
}

func LoadAppConfig() (*AppConfig, error) {
	env := getEnv("APP_ENV", "development")
	appEnv := Environment(env)
	if !appEnv.IsValid() {
		return nil, fmt.Errorf("invalid value for APP_ENV: %s", env)
	}

	return &AppConfig{
		Env: appEnv,
	}, nil
}
