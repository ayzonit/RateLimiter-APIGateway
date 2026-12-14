package main

import (
	"context"
	_ "embed"
	"log"
	"net/http"
	"strconv"

	"github.com/redis/go-redis/v9"
)

//go:embed token_bucket.lua
var tokenBucketLua string

// NewScript sends EVALSHA and falls back to EVAL once, so the script is cached in Redis.
var tokenBucket = redis.NewScript(tokenBucketLua)

type Limiter struct {
	rdb      *redis.Client
	capacity int     // burst size
	refill   float64 // tokens per second
}

type Result struct {
	Allowed      bool
	Remaining    int64
	RetryAfterMs int64
}

func (l *Limiter) Allow(ctx context.Context, key string) (Result, error) {
	v, err := tokenBucket.Run(ctx, l.rdb, []string{"ratelimit:" + key}, l.capacity, l.refill).Int64Slice()
	if err != nil {
		return Result{}, err
	}
	return Result{Allowed: v[0] == 1, Remaining: v[1], RetryAfterMs: v[2]}, nil
}

// Middleware limits each authenticated user separately. It must run after Auth.
func (l *Limiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res, err := l.Allow(r.Context(), "user:"+userFrom(r.Context()))
		if err != nil {
			// Fail open: a Redis outage should turn limiting off, not take the whole API down.
			log.Printf("rate limiter unavailable, allowing request: %v", err)
			next.ServeHTTP(w, r)
			return
		}

		h := w.Header()
		h.Set("X-RateLimit-Limit", strconv.Itoa(l.capacity))
		h.Set("X-RateLimit-Remaining", strconv.FormatInt(res.Remaining, 10))
		if !res.Allowed {
			h.Set("Retry-After", strconv.FormatInt((res.RetryAfterMs+999)/1000, 10))
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}
