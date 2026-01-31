<!-- Parent: /AGENTS.md -->
<!-- Generated: 2026-01-31 -->

# mcp

## Purpose

MCP protocol tool implementations providing AI assistants with access to Kite Connect API functionality. Contains 22 tools organized by category: setup, market data, portfolio, orders, GTT, and mutual funds.

## Key Files

| File | Description |
|------|-------------|
| `mcp.go` | Tool interface, GetAllTools(), RegisterTools(), helper functions |
| `common.go` | ToolHandler wrapper, argument parsing, pagination utilities |
| `errors.go` | Structured error codes (auth, validation, API, rate limit) |
| `setup_tools.go` | LoginTool, CompleteLoginTool for authentication |
| `market_tools.go` | QuotesTool, LTPTool, OHLCTool, HistoricalDataTool, InstrumentsSearchTool |
| `get_tools.go` | ProfileTool, MarginsTool, HoldingsTool, PositionsTool, OrdersTool, TradesTool |
| `post_tools.go` | PlaceOrderTool, ModifyOrderTool, CancelOrderTool, GTT tools |
| `mf_tools.go` | MFHoldingsTool for mutual fund data |
| `alerts_tool.go` | AlertsTool for price alerts |
| `common_test.go` | Shared test utilities |

## For AI Agents

### Working In This Directory

Each tool implements the `Tool` interface:

```go
type Tool interface {
    Definition() *mcp.Tool      // Returns tool name, description, schema
    Handler(*kc.Manager) ToolHandler  // Returns the handler function
}
```

### Tool Categories

| Category | Tools | Auth Required |
|----------|-------|---------------|
| **Setup** | login, complete_login | No |
| **Market Data** | get_quotes, get_ltp, get_ohlc, get_historical_data, search_instruments | Yes (except search) |
| **Portfolio** | get_profile, get_margins, get_holdings, get_positions | Yes |
| **Orders** | get_orders, get_trades, get_order_history, get_order_trades | Yes |
| **Trading** | place_order, modify_order, cancel_order | Yes |
| **GTT** | get_gtts, place_gtt_order, modify_gtt_order, delete_gtt_order | Yes |
| **Mutual Funds** | get_mf_holdings | Yes |
| **Alerts** | get_alerts | Yes |

### Creating a New Tool

```go
type MyNewTool struct{}

var myToolSchema = json.RawMessage(`{
    "type": "object",
    "properties": { ... },
    "required": ["param1"]
}`)

func (*MyNewTool) Definition() *mcp.Tool {
    return NewTool("my_tool", "Description here", myToolSchema)
}

func (*MyNewTool) Handler(manager *kc.Manager) ToolHandler {
    handler := NewToolHandler(manager)
    return func(request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
        args := GetArguments(request)
        // Validate, call Kite API, return result
        return handler.WithKiteClient(request, "my_tool", func(client *kiteconnect.Client) (*mcp.CallToolResult, error) {
            // Use client to call Kite API
            return handler.MarshalResponse(data, "my_tool")
        })
    }
}
```

Then add `&MyNewTool{}` to `GetAllTools()` in `mcp.go`.

### Testing Requirements

- Test argument validation for all required fields
- Test error responses for missing authentication
- Test pagination for list endpoints
- Mock Kite client responses where possible

### Common Patterns

1. **Argument Extraction**: `GetArguments()`, `SafeAssertString()`, `SafeAssertInt()`
2. **Validation**: `ValidateRequired(args, "field1", "field2")`
3. **Client Access**: `handler.WithKiteClient()` handles auth check
4. **Response**: `handler.MarshalResponse()` for JSON serialization
5. **Errors**: `NewToolResultError()` with structured error codes

### Error Codes

| Code | Meaning |
|------|---------|
| `AUTH_REQUIRED` | Not logged in |
| `SESSION_EXPIRED` | Kite session expired |
| `VALIDATION_ERROR` | Invalid parameters |
| `API_ERROR` | Kite API failure |
| `RATE_LIMITED` | Too many requests |

## Dependencies

### Internal

| Package | Purpose |
|---------|---------|
| `kc` | Manager for authenticated clients |
| `kc/instruments` | Instrument search functionality |

### External

| Package | Purpose |
|---------|---------|
| `github.com/modelcontextprotocol/go-sdk/mcp` | MCP types and server |
| `github.com/zerodha/gokiteconnect/v4` | Kite API client types |

<!-- MANUAL: -->
