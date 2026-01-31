<!-- Parent: /kc/AGENTS.md -->
<!-- Generated: 2026-01-31 -->

# instruments

## Purpose

Instrument data management for all tradeable securities on Kite Connect. Loads ~100K instruments daily from Kite API, provides fast lookup by multiple identifiers, and supports flexible search/filtering.

## Key Files

| File | Description |
|------|-------------|
| `manager.go` | Manager struct, HTTP loading, JSONL parsing, scheduled updates |
| `instruments.go` | Instrument struct definition and field mappings |
| `search.go` | Lookup methods: GetByID, GetByISIN, GetByToken, Filter |
| `manager_test.go` | Loading and update tests |

## For AI Agents

### Working In This Directory

The `Manager` provides instrument data access:

```go
// Create manager (loads instruments on init)
m, err := instruments.New(instruments.Config{Logger: logger})

// Lookup by various identifiers
inst, err := m.GetByID("NSE:INFY")
inst, err := m.GetByTradingsymbol("NSE", "INFY")
inst, err := m.GetByInstToken(408065)
insts, err := m.GetByISIN("INE009A01021")

// Search/filter
results := m.Filter(func(i instruments.Instrument) bool {
    return strings.Contains(i.Name, "Infosys")
})

// Get F&O for underlying
fnoList, _ := m.GetAllByUnderlying("NFO", "NIFTY")
```

### Instrument Struct

```go
type Instrument struct {
    InstrumentToken uint32  // Unique numeric identifier
    ExchangeToken   uint32  // Exchange-specific token
    Tradingsymbol   string  // Symbol for trading (e.g., "INFY")
    Name            string  // Full name
    Exchange        string  // NSE, BSE, NFO, BFO, MCX, CDS
    Segment         string  // Exchange segment
    InstrumentType  string  // EQ, FUT, CE, PE, etc.
    ISIN            string  // International Securities ID
    // ... plus expiry, strike, lot_size, tick_size
}
```

### Lookup Methods

| Method | Input | Returns |
|--------|-------|---------|
| `GetByID` | "NSE:INFY" | Single instrument |
| `GetByTradingsymbol` | exchange, symbol | Single instrument |
| `GetByInstToken` | uint32 token | Single instrument |
| `GetByExchToken` | exchange, token | Single instrument |
| `GetByISIN` | ISIN string | Multiple (NSE+BSE) |
| `GetAllByUnderlying` | exchange, underlying | F&O instruments |
| `Filter` | predicate func | Matching instruments |

### Update Schedule

- **Default Time**: 8:00 AM IST daily
- **Retry**: 3 attempts with 3-second delay
- **Skip Logic**: Won't re-fetch if already loaded today
- **Force Update**: `ForceUpdateInstruments()` bypasses skip

### Data Source

Instruments loaded from `https://api.kite.trade/instruments.json` as JSONL (one JSON object per line), gzip-compressed.

### Testing Requirements

- Test instrument lookup by all identifier types
- Test filter performance with large datasets
- Test scheduled update doesn't re-fetch same day
- Use `TestData` config field to inject test instruments

### Common Patterns

1. **Segment ID Extraction**: `GetSegmentID(token)` extracts exchange from token
2. **Token Conversion**: `ExchTokenToInstToken()` combines segment + exchange token
3. **Thread Safety**: All methods use RWMutex for concurrent access
4. **Compact Response**: `ToCompact()` returns essential fields only

## Dependencies

### External

| Package | Purpose |
|---------|---------|
| `compress/gzip` | Decompress API response |
| `bufio` | JSONL line scanning |

<!-- MANUAL: -->
