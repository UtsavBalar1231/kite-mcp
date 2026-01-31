<!-- Generated: 2026-01-31 -->

# Kite MCP Server

## Purpose

Go-based Model Context Protocol (MCP) server providing AI assistants with secure access to the Zerodha Kite Connect trading API. Enables AI agents to retrieve market data, manage portfolios, and execute trades through a standardized MCP interface with OAuth 2.1 authentication.

## Key Files

| File | Description |
|------|-------------|
| `main.go` | Application entry point - initializes logger, creates App, loads config, runs server |
| `go.mod` | Go module definition with dependencies |
| `justfile` | Task runner commands for build, test, lint, run |
| `Dockerfile` | Container deployment configuration |
| `.env.example` | Environment variable template |

## Subdirectories

| Directory | Purpose |
|-----------|---------|
| `app/` | Application lifecycle, server modes (stdio/http/sse/hybrid), middleware |
| `kc/` | Kite Connect API wrapper, session management, instrument data |
| `mcp/` | MCP protocol tool implementations (market, portfolio, orders, GTT) |
| `oauth/` | OAuth 2.1 with PKCE implementation, JWT token management |
| `web/` | HTTP utilities including rate limiting |
| `scripts/` | Utility scripts for testing OAuth flow |

## For AI Agents

### Architecture Overview

```
main.go
  └── app.NewApp()
        ├── kc.Manager (Kite Connect client)
        │     ├── SessionManager (session lifecycle)
        │     ├── SessionSigner (HMAC signing)
        │     └── instruments.Manager (instrument data)
        ├── oauth.Server (OAuth 2.1 + JWT)
        ├── metrics.Manager (Prometheus metrics)
        └── mcp.RegisterTools() (22 MCP tools)
```

### Server Modes

| Mode | Description | Entry Point |
|------|-------------|-------------|
| `stdio` | Direct stdin/stdout for MCP clients | `StdioTransport` |
| `http` | HTTP endpoint at `/mcp` | `StreamableHTTPHandler` |
| `sse` | Server-Sent Events at `/sse` | `SSEHandler` |
| `hybrid` | Both `/mcp` and `/sse` endpoints | Production mode |

### Development Commands

```bash
just build          # Build the binary
just run            # Run in default mode
just run-http       # Run HTTP server
just test           # Run tests (requires GOEXPERIMENT=synctest)
just lint           # Format and lint code
just coverage       # Generate coverage report
```

### Environment Variables

| Variable | Required | Description |
|----------|----------|-------------|
| `KITE_API_KEY` | Yes | Kite Connect API key |
| `KITE_API_SECRET` | Yes | Kite Connect API secret |
| `JWT_SECRET` | Yes | JWT signing secret (32+ bytes) |
| `APP_MODE` | No | Server mode: stdio, http, sse, hybrid |
| `APP_PORT` | No | Server port (default: 8080) |
| `APP_HOST` | No | Server host (default: localhost) |
| `EXCLUDED_TOOLS` | No | Comma-separated tools to exclude |

### Testing Requirements

- Go 1.23+ with `GOEXPERIMENT=synctest` for time-dependent tests
- Tests use `synctest.Run()` for deterministic timing
- Run `just test` which sets the experiment flag automatically

### Common Patterns

1. **Tool Registration**: Tools implement `mcp.Tool` interface with `Definition()` and `Handler()`
2. **Session Management**: All authenticated requests flow through `kc.Manager.GetAuthenticatedClient()`
3. **Error Handling**: Use `mcp.NewToolResultError()` for tool errors
4. **Metrics**: Track via `metrics.Manager.IncrementDailyWithLabels()`

## Dependencies

### External

| Package | Purpose |
|---------|---------|
| `github.com/modelcontextprotocol/go-sdk/mcp` | MCP SDK v1.2.0 |
| `github.com/zerodha/gokiteconnect/v4` | Kite Connect Go client |
| `github.com/prometheus/client_golang` | Metrics export |
| `github.com/google/uuid` | Session ID generation |
| `github.com/golang-jwt/jwt/v5` | JWT token handling |
| `golang.org/x/time/rate` | Rate limiting |

<!-- MANUAL: Add project-specific notes below -->
