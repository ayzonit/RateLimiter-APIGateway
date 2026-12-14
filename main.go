package main

import (
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

func main() {
	secret := []byte(os.Getenv("JWT_SECRET"))
	if len(secret) == 0 {
		log.Fatal("JWT_SECRET is required")
	}

	// `gateway token <user>` prints a 1-hour token for trying the gateway out.
	if len(os.Args) == 3 && os.Args[1] == "token" {
		token, err := NewToken(secret, os.Args[2], time.Hour)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(token)
		return
	}

	routes, err := parseRoutes(env("ROUTES", "/api/=http://localhost:9000"))
	if err != nil {
		log.Fatal(err)
	}
	limiter := &Limiter{
		rdb:      redis.NewClient(&redis.Options{Addr: env("REDIS_ADDR", "localhost:6379")}),
		capacity: envNum("RATE_CAPACITY", 10),
		refill:   float64(envNum("RATE_REFILL_PER_SEC", 5)),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	for prefix, target := range routes {
		proxy := &httputil.ReverseProxy{Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.SetXForwarded()
		}}
		// /api/get is forwarded to <target>/get: authenticate, then rate limit, then proxy.
		mux.Handle(prefix, http.StripPrefix(strings.TrimSuffix(prefix, "/"), Auth(secret, limiter.Middleware(proxy))))
		log.Printf("route %s -> %s", prefix, target)
	}

	srv := &http.Server{
		Addr:              ":" + env("PORT", "8080"),
		Handler:           logRequests(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("gateway listening on %s (capacity %d, refill %.0f/s)", srv.Addr, limiter.capacity, limiter.refill)
	log.Fatal(srv.ListenAndServe())
}

// parseRoutes reads "/api/=http://a:80,/other/=http://b:80".
func parseRoutes(s string) (map[string]*url.URL, error) {
	routes := map[string]*url.URL{}
	for _, pair := range strings.Split(s, ",") {
		prefix, target, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if !ok || !strings.HasPrefix(prefix, "/") || !strings.HasSuffix(prefix, "/") {
			return nil, fmt.Errorf("bad route %q: want /prefix/=http://host", pair)
		}
		u, err := url.Parse(target)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return nil, fmt.Errorf("bad route target %q", target)
		}
		routes[prefix] = u
	}
	return routes, nil
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s %d %s", r.Method, r.URL.Path, rec.status, time.Since(start))
	})
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envNum(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		log.Fatalf("%s must be a positive integer, got %q", key, v)
	}
	return n
}
