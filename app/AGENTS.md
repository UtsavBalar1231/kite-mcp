<!-- Parent: /AGENTS.md -->
<!-- Generated: 2026-01-31 -->

# app

## Purpose

Application core managing server lifecycle, configuration, HTTP routing, and middleware. Orchestrates all services (Kite Connect, OAuth, MCP, metrics) and supports multiple deployment modes: stdio for CLI integration, HTTP for REST-style access, SSE for streaming, and hybrid for production.

## Key Files

| File | Description |
|------|-------------|
| `app.go` | Main App struct, NewApp(), LoadConfig(), RunServer(), server mode handlers |
| `middleware.go` | SecurityHeaders(), RecoveryMiddleware() for HTTP hardening |
| `app_test.go` | Application initialization and configuration tests |

## Subdirectories

| Directory | Purpose |
|-----------|---------|
| `metrics/` | Prometheus metrics collection and daily user tracking |

## For AI Agents

### Working In This Directory

The `App` struct is the central orchestrator:

```go
type App struct {
    Config           *Config
    kcManager        *kc.Manager      // Kite Connect client
    oauthServer      *oauth.Server    // OAuth 2.1 server
    jwtOauthHandlers *oauth.Handlers  // HTTP handlers
    metrics          *metrics.Manager // Prometheus metrics
    rateLimiter      *web.RateLimiter // Request throttling
}
```

### Server Mode Selection

Mode is set via `APP_MODE` environment variable:

| Mode | Method | Use Case |
|------|--------|----------|
| `stdio` | `startStdIOServer()` | Claude Desktop, CLI tools |
| `http` | `startHTTPServerMode()` | REST API clients |
| `sse` | `startSSEServerMode()` | Streaming clients |
| `hybrid` | `startHybridServerMode()` | Production (both endpoints) |

### HTTP Routes

```
GET  /              → Status page
GET  /healthz       → Liveness probe (Kubernetes)
GET  /readyz        → Readiness probe (Kubernetes)
GET  /authorize     → OAuth authorization start
POST /token         → OAuth token exchange
GET  /callback      → OAuth callback from Kite
POST /mcp           → MCP endpoint (OAuth protected)
GET  /sse           → SSE endpoint
```

### Testing Requirements

- Test configuration loading with various env combinations
- Test graceful shutdown behavior
- Middleware tests should verify security headers

### Common Patterns

1. **Service Initialization**: `initializeServices()` creates all managers in order
2. **Graceful Shutdown**: Signal handling via `setupGracefulShutdown()`
3. **Middleware Chain**: `wrapWithMiddleware()` applies security + recovery

## Dependencies

### Internal

| Package | Purpose |
|---------|---------|
| `kc` | Kite Connect manager |
| `oauth` | OAuth server and handlers |
| `mcp` | Tool registration |
| `web` | Rate limiter |
| `app/metrics` | Metrics manager |

### External

| Package | Purpose |
|---------|---------|
| `github.com/modelcontextprotocol/go-sdk/mcp` | MCP SDK server types |

<!-- MANUAL: -->
