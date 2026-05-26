package redis

import (
	"context"
	"fmt"
	"remember/config"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	ReadTimeout  = 10 * time.Second
	WriteTimeout = 10 * time.Second
	PingTimeout  = 10 * time.Second
)

func New(ctx context.Context, config *config.Config) (*redis.Client, error) {
	opts := &redis.Options{
		Addr:         config.Redis.Addr,
		Password:     config.Redis.Password,
		DB:           config.Redis.DB,
		ReadTimeout:  ReadTimeout,
		WriteTimeout: WriteTimeout,
	}
	pingCtx, cancel := context.WithTimeout(ctx, PingTimeout)
	defer cancel()
	client := redis.NewClient(opts)
	if err := healthCheck(pingCtx, client); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("new - health check - ping: %w", err)
	}
	return client, nil
}

func healthCheck(ctx context.Context, client *redis.Client) error {
	if err := client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("health check - ping: %w", err)
	}
	return nil
}
