---
id: stdio-mode-oauth-flow
name: MCP Stdio Mode OAuth Authentication
description: Handling OAuth callbacks when MCP server runs in stdio mode without HTTP server
source: debugging-session
triggers:
  - "invalid session ID"
  - "request.Session.ID() empty"
  - "Failed to generate Kite login URL"
  - "stdio mode login"
  - "callback connection refused"
  - "localhost:8080/callback"
quality: high
---

# MCP Stdio Mode OAuth Authentication

## The Insight

In MCP stdio mode, two assumptions break:
1. `request.Session.ID()` returns **empty string** - the MCP SDK's StdioTransport doesn't manage sessions like HTTP does
2. There's **no HTTP server** to receive OAuth callbacks - the process communicates only via stdin/stdout

OAuth flows that rely on browser redirects to localhost callbacks fundamentally don't work in stdio mode without adaptation.

## Why This Matters

Symptoms when you don't know this:
- `login` tool returns "Failed to generate Kite login URL" (empty session ID passed to signer)
- After Kite login, browser shows "connection refused" at localhost:8080/callback
- Users can't authenticate, all tools requiring auth fail with "invalid session ID"

## Recognition Pattern

This applies when:
- MCP server runs with `APP_MODE=stdio`
- Tools use `request.Session.ID()` for session management
- OAuth flow requires redirect callback to localhost

## The Approach

### Fix 1: Default Session ID for Stdio Mode

In `mcp/common.go`, add fallback when session ID is empty:

```go
const defaultStdioSessionID = "stdio-default-session"

func (h *BaseToolHandler) WithKiteClient(request *mcp.CallToolRequest, ...) {
    var sessionID string
    if request.Extra != nil && request.Extra.Header != nil {
        sessionID = request.Extra.Header.Get("X-Kite-Session-Id")
    }
    if sessionID == "" {
        sessionID = request.Session.ID()
    }
    if sessionID == "" {
        sessionID = defaultStdioSessionID  // <-- Add this fallback
    }
    // ...
}
```

### Fix 2: Manual Token Exchange Tool

Since callbacks can't reach stdio process, create a `complete_login` tool:

```go
// In mcp/setup_tools.go
type CompleteLoginTool struct{}

func (*CompleteLoginTool) Handler(manager *kc.Manager) ToolHandler {
    return func(request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
        sessionID := getSessionID(request)
        args := GetArguments(request)
        requestToken := SafeAssertString(args["request_token"], "")
        
        creds, err := manager.CompleteLogin(requestToken)
        if err != nil {
            return NewToolResultError(fmt.Sprintf("Failed: %v", err)), nil
        }
        
        manager.SessionManager().UpdateCredentials(sessionID, creds)
        return NewToolResultText(fmt.Sprintf("Logged in as %s!", creds.UserID)), nil
    }
}
```

### Fix 3: Update Login Tool Instructions

Update `login` tool to explain the manual flow:

```go
return NewToolResultText(fmt.Sprintf(`Login to Kite: %s

**After login, copy the request_token from the URL and use complete_login tool.**
Example URL: localhost:8080/callback?request_token=ABC123&...
Then call: complete_login with request_token="ABC123"`, url)), nil
```

## The User Flow (Stdio Mode)

1. User calls `login` → Gets Kite URL
2. User clicks URL → Logs into Kite in browser
3. Browser redirects to localhost:8080/callback → **Connection refused** (expected!)
4. User copies `request_token` from the failed URL
5. User calls `complete_login` with the token → Success

## Files Changed

- `mcp/common.go` - Add `defaultStdioSessionID` constant and fallback
- `mcp/setup_tools.go` - Add `CompleteLoginTool`, update `LoginTool` message
- `mcp/mcp.go` - Register `CompleteLoginTool` in `GetAllTools()`
