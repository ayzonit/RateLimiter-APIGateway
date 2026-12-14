# Cloud Rate Limiter Platform

An API Gateway written in Go that implements distributed rate limiting using Redis, Lua, and the token bucket algorithm.

---

## Overview

This project demonstrates a backend system where all client requests pass through an API Gateway that enforces authentication and rate limiting before routing them to downstream services.

The gateway handles high concurrency with Go's lightweight goroutines and ensures controlled traffic flow by limiting requests to a fixed rate per client.

---

## Architecture

```mermaid
flowchart LR
    Client([Client]) -->|Bearer JWT| GW

    subgraph GW[API Gateway - Go]
        direction LR
        Auth[JWT Auth] --> RL[Token Bucket<br/>Rate Limiter] --> Proxy[Reverse Proxy]
    end

    RL <-->|EVALSHA token_bucket.lua| Redis[(Redis)]
    Proxy -->|X-User-ID| Backend[Downstream Service]

    Auth -.->|invalid token| E401[401 Unauthorized]
    RL -.->|bucket empty| E429[429 Too Many Requests]
```

### Request Flow

1. Client sends request with a JWT bearer token
2. Gateway validates the token (HS256 signature, expiry, subject)
3. Gateway runs the token bucket Lua script in Redis for that user
4. Rate limiting logic is executed atomically inside Redis
5. If within limit → request is forwarded to the downstream service
6. If limit exceeded → request is rejected with HTTP 429

---

## Components

### main.go

Loads configuration, registers routes, and reverse-proxies requests to downstream services.

### auth.go

Validates JWT bearer tokens and forwards the user id to downstream services as `X-User-ID`.

### ratelimit.go

Runs the token bucket check for each user and sets the `X-RateLimit-*` and `Retry-After` headers.

### token_bucket.lua

The token bucket algorithm, executed atomically inside Redis.

### backend (httpbin)

Example downstream service to demonstrate routing through the gateway.

### tests

Unit tests (`gateway_test.go`) and a k6 load test (`tests/load-test.js`).

---

## Tech Stack

* Backend: Go
* HTTP: net/http, httputil.ReverseProxy
* Authentication: JWT (HS256)
* Rate Limiting: Redis + Lua scripting
* Containerization: Docker, Docker Compose
* Load Testing: k6

---

## Project Structure

```
RateLimiter-APIGateway/
│
├── main.go
├── auth.go
├── ratelimit.go
├── token_bucket.lua
├── gateway_test.go
├── tests/
│   └── load-test.js
├── Dockerfile
├── docker-compose.yml
└── go.mod
```

---

## Rate Limiting Design

### Algorithm: Token Bucket

* Each client has a bucket of tokens
* Tokens are refilled at a fixed rate
* Each request consumes one token
* Requests are rejected when tokens are unavailable

### Why Token Bucket

* Allows controlled bursts
* Maintains smooth request flow
* Avoids fixed-window boundary spikes

---

## Redis + Lua Integration

Rate limiting requires atomic operations:

* Read token count
* Update token state

Lua scripts are used to ensure both operations execute atomically inside Redis, preventing race conditions under concurrent load. The script uses Redis' own clock (`TIME`), so multiple gateway instances agree on time.

If Redis is unavailable, the gateway fails open: requests are allowed through and the error is logged.

---

## Setup and Installation

### Prerequisites

* Go 1.23+
* Redis
* Docker (optional)

### Run using Docker Compose

```bash
docker compose up --build
```

### Run manually

```bash
git clone https://github.com/ayzonit/RateLimiter-APIGateway.git
cd RateLimiter-APIGateway
go mod tidy
```

Start Redis:

```bash
redis-server
```

Run the gateway:

```bash
JWT_SECRET=dev-secret-change-me ROUTES=/api/=http://localhost:9000 go run .
```

Generate a token:

```bash
JWT_SECRET=dev-secret-change-me go run . token alice
```

### Configuration

| Env var | Default | Meaning |
|---------|---------|---------|
| `JWT_SECRET` | required | HS256 signing secret |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `RATE_CAPACITY` | `10` | Bucket size (max burst) |
| `RATE_REFILL_PER_SEC` | `5` | Tokens added per second |
| `ROUTES` | `/api/=http://localhost:9000` | `prefix=url` pairs, comma separated |
| `PORT` | `8080` | Listen port |

### Run tests

```bash
go test ./...
k6 run tests/load-test.js
```

---

## API Behavior

### Successful Request

* Status: 200 OK
* Headers: `X-RateLimit-Limit`, `X-RateLimit-Remaining`

### Unauthorized Request

* Status: 401 Unauthorized

### Rate Limited Request

* Status: 429 Too Many Requests
* Headers: `Retry-After`

---

## Future Improvements

* Dynamic rate limits per user tier
* Distributed tracing and observability
* Circuit breaker integration
* Centralized logging and monitoring
* Autoscaling with Kubernetes

---

## Author

Ayush Bhattacharjee
