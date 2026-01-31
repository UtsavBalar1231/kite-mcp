<!-- Parent: /AGENTS.md -->
<!-- Generated: 2026-01-31 -->

# scripts

## Purpose

Utility scripts for development and testing of the Kite MCP server.

## Key Files

| File | Description |
|------|-------------|
| `test-oauth.sh` | Interactive OAuth flow tester with PKCE support |

## For AI Agents

### Working In This Directory

The `test-oauth.sh` script helps verify the OAuth 2.1 implementation:

```bash
./scripts/test-oauth.sh
```

### OAuth Test Flow

1. **Generate PKCE**: Creates code_verifier and code_challenge
2. **Display Auth URL**: Shows URL to open in browser
3. **Prompt for Code**: Waits for authorization code from callback
4. **Exchange Token**: POSTs to /token with code_verifier
5. **Test MCP**: Makes authenticated request to /mcp endpoint

### Testing Requirements

- Server must be running locally (`just run-http`)
- Valid KITE_API_KEY and KITE_API_SECRET in environment
- Browser access for Kite login

### Common Patterns

```bash
# Generate PKCE code challenge (S256)
CODE_VERIFIER=$(openssl rand -base64 32 | tr -d '=+/' | cut -c1-43)
CODE_CHALLENGE=$(echo -n "$CODE_VERIFIER" | openssl dgst -sha256 -binary | base64 | tr -d '=' | tr '+/' '-_')
```

## Dependencies

### External Tools

| Tool | Purpose |
|------|---------|
| `curl` | HTTP requests |
| `openssl` | PKCE challenge generation |
| `jq` | JSON parsing (optional) |

<!-- MANUAL: -->
