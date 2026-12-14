package ledger

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	redisPingTimeout  = 300 * time.Millisecond
	redisDialTimeout  = 100 * time.Millisecond
	redisReadTimeout  = 50 * time.Millisecond
	redisWriteTimeout = 50 * time.Millisecond
	redisPoolTimeout  = 30 * time.Millisecond
)

func openRedis(ctx context.Context) (*redis.Client, error) {
	addr := getEnv("REDIS_ADDR", "localhost:6379")
	password := os.Getenv("REDIS_PASSWORD")

	dbNumber := 0

	if value := os.Getenv("REDIS_DB"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return nil, fmt.Errorf("invalid REDIS_DB: %w", err)
		}
		if parsed < 0 {
			return nil, fmt.Errorf("invalid REDIS_DB: %d", parsed)
		}

		dbNumber = parsed
	}

	client := redis.NewClient(&redis.Options{
		ContextTimeoutEnabled: true,
		Addr:                  addr,
		Password:              password,
		DB:                    dbNumber,
		DialTimeout:           redisDialTimeout,
		ReadTimeout:           redisReadTimeout,
		WriteTimeout:          redisWriteTimeout,
		PoolTimeout:           redisPoolTimeout,
		MaxRetries:            -1,
		DialerRetries:         1,
	})

	pingCtx, cancel := context.WithTimeout(ctx, redisPingTimeout)
	defer cancel()

	err := client.Ping(pingCtx).Err()

	if ctx.Err() != nil {
		client.Close()
		return nil, ctx.Err()
	}

	if err != nil {
		log.Printf("redis unavailable, continue with Postgres: %v", err)
	} else {
		log.Printf("redis connected successfully (addr=%s, db=%d)", addr, dbNumber)
	}

	return client, nil
}
