package main

import (
	"github.com/redis/go-redis/v9"
)

// redisClient builds the shared Redis client; connection is lazy, first
// cart operation surfaces failures (the cart degrades loudly, not silently).
func redisClient(addr string) *redis.Client {
	return redis.NewClient(&redis.Options{Addr: addr})
}
