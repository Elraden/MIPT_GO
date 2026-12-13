package ledger

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/redis/go-redis/v9"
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
	})

	if err := client.Ping(ctx).Err(); err != nil {
		client.Close()
		return nil, fmt.Errorf("failed to connect to Redis: %w", err)
	}

	log.Printf("Redis connected successfully (addr=%s db=%d)", addr, dbNumber)
	return client, nil
}
