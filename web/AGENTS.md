<!-- Parent: /AGENTS.md -->
<!-- Generated: 2026-01-31 -->

# web

## Purpose

HTTP utilities for the MCP server, primarily providing IP-based rate limiting to protect against abuse.

## Key Files

| File | Description |
|------|-------------|
| `ratelimit.go` | RateLimiter with per-IP token buckets and automatic cleanup |

## For AI Agents

### Working In This Directory

The `RateLimiter` provides HTTP middleware for request throttling:

```go
// Create rate limiter
limiter := web.NewRateLimiter()

// Use as middleware
mux.Handle("/authorize", limiter.Middleware(handler))
```

### Rate Limit Configuration

| Setting | Value | Description |
|---------|-------|-------------|
| Rate | 5 requests | Bucket refill rate |
| Interval | 12 seconds | Per request allowance |
| Cleanup | 30 minutes | Check interval for stale limiters |
| Idle Timeout | 1 hour | Remove unused limiters after this |

### Key Features

1. **Per-IP Limiting**: Each IP gets its own token bucket
2. **Lazy Cleanup**: Background routine removes idle limiters
3. **Resource Efficient**: Cleanup stops when no limiters exist
4. **Thread-Safe**: Mutex-protected limiter map

### Testing Requirements

- Test rate limit enforcement (429 responses)
- Test cleanup of stale limiters
- Test concurrent access to same IP limiter

### Common Patterns

```go
// The middleware extracts IP from RemoteAddr
func (m *RateLimiter) Middleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        ip, _, _ := net.SplitHostPort(r.RemoteAddr)
        if !m.getLimiter(ip).Allow() {
            http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
            return
        }
        next.ServeHTTP(w, r)
    })
}
```

## Dependencies

### External

| Package | Purpose |
|---------|---------|
| `golang.org/x/time/rate` | Token bucket implementation |

<!-- MANUAL: -->
