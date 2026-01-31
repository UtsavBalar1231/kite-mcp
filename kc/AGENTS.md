<!-- Parent: /AGENTS.md -->
<!-- Generated: 2026-01-31 -->

# kc

## Purpose

Kite Connect API wrapper providing session management, authentication flow handling, and instrument data access. The `Manager` is the central interface that MCP tools use to get authenticated Kite clients for API calls.

## Key Files

| File | Description |
|------|-------------|
| `manager.go` | Manager struct - orchestrates sessions, templates, instruments |
| `session.go` | SessionManager for MCP session lifecycle (12h default) |
| `session_signing.go` | HMAC-SHA256 signing for secure session ID transport |
| `manager_test.go` | Manager integration tests |
| `session_test.go` | Session management unit tests |
| `session_signing_test.go` | Signing verification tests |

## Subdirectories

| Directory | Purpose |
|-----------|---------|
| `instruments/` | Instrument data loading, caching, and search |
| `templates/` | HTML templates for login success and status pages |

## For AI Agents

### Working In This Directory

The `Manager` is the primary interface for MCP tools:

```go
// Get an authenticated Kite client for API calls
client, err := manager.GetAuthenticatedClient(sessionID)

// Complete OAuth login flow
creds, err := manager.CompleteLogin(requestToken)

// Generate login URL for user authentication
loginURL, err := manager.GenerateLoginURL(sessionID)
```

### Session Lifecycle

```
1. GenerateLoginURL(sessionID)  → User clicks login link
2. Kite OAuth redirect          → User authenticates
3. CompleteLogin(requestToken)  → Exchange for credentials
4. GetAuthenticatedClient()     → Use for API calls
5. Session expires (24h)        → Re-authenticate
```

### Key Types

| Type | Purpose |
|------|---------|
| `Manager` | Main orchestrator with Kite client factory |
| `SessionManager` | In-memory session store with cleanup |
| `SessionSigner` | HMAC signing for callback verification |
| `KiteCredentials` | AccessToken + UserID + ExpiresAt |
| `Session` | Full session with credentials and OAuth data |

### Testing Requirements

- Session expiry tests use `synctest` for time manipulation
- Test credential update race conditions
- Verify HMAC signature validation rejects tampering

### Common Patterns

1. **Client Factory**: `GetAuthenticatedClient()` handles all validation
2. **Signed Callbacks**: Session IDs are HMAC-signed in redirect URLs
3. **Cleanup Hooks**: Register via `AddCleanupHook()` for session termination
4. **Metrics Integration**: Tracks `user_logins` and daily users

## Dependencies

### Internal

| Package | Purpose |
|---------|---------|
| `kc/instruments` | Instrument manager for search |
| `kc/templates` | HTML template embedding |
| `app/metrics` | Login tracking |

### External

| Package | Purpose |
|---------|---------|
| `github.com/zerodha/gokiteconnect/v4` | Kite Connect Go SDK |
| `github.com/google/uuid` | Session ID generation |

<!-- MANUAL: -->
