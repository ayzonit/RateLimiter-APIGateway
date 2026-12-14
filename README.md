# Rate-Limited API Gateway (Go + Redis)

A small API gateway in Go that authenticates requests with JWTs, rate limits each user with a
distributed **token bucket** in Redis, and reverse-proxies allowed requests to backend services.

```
client ──► gateway ──► JWT check ──► token bucket (Redis + Lua) ──► reverse proxy ──► backend
                          │ 401              │ 429 + Retry-After
```

## How it works

| Step | What happens |
|------|--------------|
| Auth | `Authorization: Bearer <jwt>` must be an HS256 token with `sub` and `exp`. Otherwise **401**. The user id is forwarded to the backend as `X-User-ID`. |
| Rate limit | One bucket per user in Redis. Each request takes one token; tokens refill continuously at `RATE_REFILL_PER_SEC` up to `RATE_CAPACITY`. Empty bucket: **429** with `Retry-After`. |
| Proxy | `/api/<path>` is forwarded to the configured backend as `/<path>`. |

Every response carries `X-RateLimit-Limit` and `X-RateLimit-Remaining`.

### Why Redis + Lua
Checking a bucket is read-refill-decrement-write. Done as separate Redis calls, two gateway
instances could both read "1 token left" and both let a request through. The whole step runs
inside one Lua script ([token_bucket.lua](token_bucket.lua)), which Redis executes atomically, so
the limit holds no matter how many gateway instances run. The script reads Redis' own clock
(`TIME`), so instances with skewed clocks still agree.

### Why token bucket
It allows short bursts (up to `capacity`) while holding the long-run average to the refill rate,
and avoids the double-burst at window edges that fixed-window counters have.

### Failure mode
If Redis is down the gateway **fails open**: requests pass without limiting and an error is
logged. Availability of the API is kept over strict limiting.

## Run it

```bash
docker compose up --build
```

Get a token and send requests (burst of 10, refill 5/s by default):

```bash
TOKEN=$(docker compose exec gateway /gateway token alice)

curl -i localhost:8080/api/get -H "Authorization: Bearer $TOKEN"     # 200, X-RateLimit-Remaining: 9
for i in $(seq 1 15); do
  curl -s -o /dev/null -w "%{http_code}\n" localhost:8080/api/get -H "Authorization: Bearer $TOKEN"
done                                                                 # 200s, then 429s
curl -i localhost:8080/api/get                                       # 401
```

## Configuration

| Env var | Default | Meaning |
|---------|---------|---------|
| `JWT_SECRET` | required | HS256 signing secret |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `RATE_CAPACITY` | `10` | Bucket size (max burst) |
| `RATE_REFILL_PER_SEC` | `5` | Tokens added per second |
| `ROUTES` | `/api/=http://localhost:9000` | `prefix=url` pairs, comma separated |
| `PORT` | `8080` | Listen port |

## Tests

```bash
go mod tidy                          # first time only: creates go.sum
docker compose up -d redis
go test ./...                        # auth, route parsing, and rate limit against real Redis
k6 run tests/load-test.js            # load test, 800 virtual users each with own bucket
```

## Code

| File | Purpose |
|------|---------|
| [main.go](main.go) | Config, routes, reverse proxy, request logging |
| [auth.go](auth.go) | JWT validation middleware, token generation |
| [ratelimit.go](ratelimit.go) | Rate-limit middleware and headers |
| [token_bucket.lua](token_bucket.lua) | Atomic token bucket run inside Redis |
