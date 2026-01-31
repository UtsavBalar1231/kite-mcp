<!-- Parent: /AGENTS.md -->
<!-- Generated: 2026-01-31 -->

# oauth

## Purpose

OAuth 2.1 with PKCE implementation for secure MCP authentication. Bridges Kite Connect's OAuth flow with MCP clients by issuing JWT tokens that authenticate subsequent MCP requests.

## Key Files

| File | Description |
|------|-------------|
| `jwt.go` | Server struct, JWT creation/validation, OAuth metadata, middleware |
| `handlers_jwt.go` | HTTP handlers for /authorize, /callback, /token, /register, discovery |

## For AI Agents

### Working In This Directory

The OAuth flow bridges Kite Connect auth with MCP clients:

```
MCP Client                    Kite MCP Server                 Kite Connect
    |                               |                              |
    |------ /authorize ------------>|                              |
    |                               |------ Login URL ------------>|
    |                               |                              |
    |                               |<----- Callback --------------|
    |<----- Auth Code --------------|                              |
    |                               |                              |
    |------ /token (code) --------->|                              |
    |<----- JWT Token --------------|                              |
    |                               |                              |
    |------ /mcp (Bearer JWT) ----->| Validates JWT, extracts      |
    |                               | session, calls Kite API      |
```

### Key Types

| Type | Purpose |
|------|---------|
| `Server` | OAuth server with client registry, auth codes, JWT signing |
| `Handlers` | HTTP handlers wrapping Server + kc.Manager |
| `Client` | Registered OAuth client with redirect URIs |
| `AuthCode` | Temporary code for token exchange |
| `pendingAuth` | Stores OAuth request during Kite login |

### OAuth Endpoints

| Endpoint | Method | Purpose |
|----------|--------|---------|
| `/.well-known/oauth-authorization-server` | GET | Discovery metadata |
| `/.well-known/oauth-protected-resource` | GET | Protected resource metadata |
| `/authorize` | GET | Start OAuth flow with PKCE |
| `/callback` | GET | Handle Kite redirect |
| `/token` | POST | Exchange code for JWT |
| `/register` | POST | Dynamic client registration (RFC 7591) |

### JWT Claims

```go
type Claims struct {
    SessionID string `json:"session_id"` // Links to kc.Session
    UserID    string `json:"user_id"`    // Kite user ID
    jwt.RegisteredClaims                 // Standard: iss, sub, exp, iat
}
```

### Testing Requirements

- Test PKCE code_challenge validation
- Test JWT expiration handling
- Test rate limiting on /register endpoint
- Verify middleware rejects invalid tokens

### Common Patterns

1. **PKCE Validation**: `VerifyCodeChallenge()` for S256 method
2. **JWT Middleware**: `server.Middleware()` extracts session from token
3. **Client Auto-Registration**: Clients registered on first /authorize
4. **Rate Limiting**: 10 registrations per IP per hour

### Security Considerations

- JWT_SECRET must be 32+ bytes for HS256
- Auth codes expire in 5 minutes
- Tokens include session binding to prevent reuse
- CORS headers for discovery endpoints

## Dependencies

### Internal

| Package | Purpose |
|---------|---------|
| `kc` | Session management, Kite login completion |

### External

| Package | Purpose |
|---------|---------|
| `github.com/golang-jwt/jwt/v5` | JWT creation and validation |
| `crypto/sha256` | PKCE code challenge verification |

<!-- MANUAL: -->
