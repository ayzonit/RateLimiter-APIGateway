package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

var secret = []byte("test-secret")

func TestAuth(t *testing.T) {
	var gotUser, gotHeader string
	h := Auth(secret, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser, gotHeader = userFrom(r.Context()), r.Header.Get("X-User-ID")
	}))

	good, _ := NewToken(secret, "alice", time.Minute)
	expired, _ := NewToken(secret, "alice", -time.Minute)
	wrongKey, _ := NewToken([]byte("other"), "alice", time.Minute)

	for name, tc := range map[string]struct {
		header string
		want   int
	}{
		"no token":    {"", 401},
		"garbage":     {"Bearer abc", 401},
		"expired":     {"Bearer " + expired, 401},
		"wrong key":   {"Bearer " + wrongKey, 401},
		"valid token": {"Bearer " + good, 200},
	} {
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("Authorization", tc.header)
		req.Header.Set("X-User-ID", "spoofed")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d", name, rec.Code, tc.want)
		}
	}
	if gotUser != "alice" || gotHeader != "alice" {
		t.Errorf("user = %q, X-User-ID = %q, want alice", gotUser, gotHeader)
	}
}

// Needs Redis at REDIS_ADDR (default localhost:6379): `docker compose up -d redis`.
func TestRateLimit(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: env("REDIS_ADDR", "localhost:6379")})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal(err)
		}
		t.Skipf("redis not reachable: %v", err)
	}
	lim := &Limiter{rdb: rdb, capacity: 3, refill: 2}
	user := fmt.Sprintf("test-%d", time.Now().UnixNano())

	h := lim.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	call := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/", nil)
		req = req.WithContext(context.WithValue(req.Context(), userKey{}, user))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	for i := 1; i <= 3; i++ {
		if rec := call(); rec.Code != 200 {
			t.Fatalf("request %d: status %d, want 200 (burst of 3)", i, rec.Code)
		}
	}
	rec := call()
	if rec.Code != 429 || rec.Header().Get("Retry-After") == "" || rec.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Fatalf("request 4: status %d headers %v, want 429 with Retry-After", rec.Code, rec.Header())
	}

	time.Sleep(600 * time.Millisecond) // refill 2/s, so one token is back after 500 ms
	if rec := call(); rec.Code != 200 {
		t.Fatalf("after refill: status %d, want 200", rec.Code)
	}
}

func TestParseRoutes(t *testing.T) {
	r, err := parseRoutes("/api/=http://a:80, /b/=http://b:81")
	if err != nil || len(r) != 2 || r["/b/"].Host != "b:81" {
		t.Fatalf("got %v, %v", r, err)
	}
	for _, bad := range []string{"/api=http://a", "api/=http://a", "/api/", "/api/=nohost"} {
		if _, err := parseRoutes(bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}
