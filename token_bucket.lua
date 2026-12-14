-- Token bucket, executed atomically inside Redis.
-- KEYS[1] = bucket key
-- ARGV[1] = capacity (max tokens / burst size)
-- ARGV[2] = refill rate (tokens per second)
-- Returns {allowed (1|0), remaining tokens, retry_after_ms}

local key = KEYS[1]
local capacity = tonumber(ARGV[1])
local rate = tonumber(ARGV[2])

-- Use Redis' clock, not the caller's, so many gateway instances agree on time.
local t = redis.call("TIME")
local now = tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)

local data = redis.call("HMGET", key, "tokens", "ts")
local tokens = tonumber(data[1]) or capacity
local ts = tonumber(data[2]) or now

tokens = math.min(capacity, tokens + (now - ts) * rate / 1000)

local allowed = 0
local retry_ms = 0
if tokens >= 1 then
    tokens = tokens - 1
    allowed = 1
else
    retry_ms = math.ceil((1 - tokens) * 1000 / rate)
end

redis.call("HSET", key, "tokens", tokens, "ts", now)
-- An idle bucket refills completely after capacity/rate seconds, so it can be dropped then.
redis.call("PEXPIRE", key, math.ceil(capacity * 1000 / rate) + 1000)

return {allowed, math.floor(tokens), retry_ms}
