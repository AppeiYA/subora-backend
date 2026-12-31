package testutil

import (
	"context"
	"fmt"
	"time"

	rediscontainer "github.com/testcontainers/testcontainers-go/modules/redis"

	"github.com/AppeiYA/subora-backend/internal/shared/infrastructure/config"
	redisinfra "github.com/AppeiYA/subora-backend/internal/shared/infrastructure/redis"
)

const (
	RedisImage = "redis:7-alpine"
	redisPort  = "6379/tcp"
)

// TestRedis holds a Redis container and the application Redis handle opened
// through shared/infrastructure/redis.
type TestRedis struct {
	Container *rediscontainer.RedisContainer
	Redis     *redisinfra.Redis
	Config    config.RedisConfig
}

func SetupTestRedis(ctx context.Context) (*TestRedis, error) {
	container, err := rediscontainer.Run(ctx, RedisImage)
	if err != nil {
		return nil, fmt.Errorf("start redis container: %w", err)
	}

	host, err := container.Host(ctx)
	if err != nil {
		_ = terminateRedisContainer(container)
		return nil, fmt.Errorf("get redis host: %w", err)
	}

	port, err := container.MappedPort(ctx, redisPort)
	if err != nil {
		_ = terminateRedisContainer(container)
		return nil, fmt.Errorf("get redis port: %w", err)
	}

	redisConfig := config.RedisConfig{
		Host: host,
		Port: port.Port(),
	}

	redisClient, err := redisinfra.Connect(redisConfig)
	if err != nil {
		_ = terminateRedisContainer(container)
		return nil, fmt.Errorf("connect redis through shared redis: %w", err)
	}

	return &TestRedis{
		Container: container,
		Redis:     redisClient,
		Config:    redisConfig,
	}, nil
}

func (r *TestRedis) Close() error {
	if r == nil {
		return nil
	}

	var clientErr error
	if r.Redis != nil {
		clientErr = r.Redis.Close()
	}

	var containerErr error
	if r.Container != nil {
		containerErr = terminateRedisContainer(r.Container)
	}

	if clientErr != nil {
		return fmt.Errorf("close redis client: %w", clientErr)
	}
	return containerErr
}

func terminateRedisContainer(container *rediscontainer.RedisContainer) error {
	if container == nil {
		return nil
	}

	cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := container.Terminate(cleanupCtx); err != nil {
		return fmt.Errorf("terminate redis container: %w", err)
	}
	return nil
}
