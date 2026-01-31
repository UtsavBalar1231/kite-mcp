<!-- Parent: /app/AGENTS.md -->
<!-- Generated: 2026-01-31 -->

# metrics

## Purpose

Prometheus-based metrics collection for monitoring MCP server usage. Tracks tool calls, errors, and daily unique users with automatic cleanup of historical data.

## Key Files

| File | Description |
|------|-------------|
| `metrics.go` | Manager struct, Prometheus counters/gauges, daily user tracking, cleanup |
| `metrics_test.go` | Counter increment and user tracking tests |
| `daily_metrics_test.go` | Daily aggregation and cleanup tests |

## For AI Agents

### Working In This Directory

The `Manager` provides metrics tracking:

```go
// Create manager
m := metrics.New(metrics.Config{
    ServiceName:     "kite-mcp-server",
    AdminSecretPath: "secret-path",
    AutoCleanup:     true,
})

// Track tool usage
m.IncrementDailyWithLabels("tool_calls", map[string]string{
    "tool":         "get_quotes",
    "session_type": "oauth",
})

// Track unique users
m.TrackDailyUser(userID)

// Get today's user count
count := m.GetTodayUserCount()
```

### Prometheus Metrics

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `tool_calls_total` | Counter | tool, session_type, date, service | Total tool invocations |
| `tool_errors_total` | Counter | tool, error_type, session_type, date, service | Tool failures |
| `daily_unique_users_total` | Gauge | date, service | Unique users per day |
| Dynamic counters | Counter | service | Generic `Increment()` calls |

### Admin Endpoint

Metrics exposed at `/admin/{secret}/metrics` where `{secret}` is `ADMIN_ENDPOINT_SECRET_PATH`.

```bash
curl http://localhost:8080/admin/my-secret/metrics
```

### Cleanup Schedule

- **Interval**: Every Saturday at 3 AM UTC
- **Retention**: 30 days (configurable)
- **Auto-cleanup**: Enabled by default

### Testing Requirements

- Test counter thread safety with concurrent increments
- Test daily user deduplication
- Test cleanup removes old data correctly
- Test admin endpoint path validation

### Common Patterns

1. **Daily Tracking**: Use `IncrementDaily*` for per-day aggregation
2. **Label Tracking**: Use `IncrementDailyWithLabels` for dimensional metrics
3. **User Tracking**: `TrackDailyUser` deduplicates automatically
4. **Graceful Shutdown**: Call `Shutdown()` to stop cleanup routine

## Dependencies

### External

| Package | Purpose |
|---------|---------|
| `github.com/prometheus/client_golang/prometheus` | Metric types |
| `github.com/prometheus/client_golang/prometheus/promhttp` | HTTP handler |

<!-- MANUAL: -->
