<!-- Parent: /kc/AGENTS.md -->
<!-- Generated: 2026-01-31 -->

# templates

## Purpose

Embedded HTML templates for web UI pages served by the Kite MCP server. Uses Go's `embed` package for compile-time bundling.

## Key Files

| File | Description |
|------|-------------|
| `templates.go` | Embed directive exposing `FS` filesystem |
| `base.html` | Base layout template with common structure |
| `login_success.html` | Shown after successful Kite OAuth login |
| `status.html` | Server status page at root URL |

## For AI Agents

### Working In This Directory

Templates are embedded at compile time:

```go
//go:embed login_success.html status.html base.html
var FS embed.FS
```

Usage in other packages:

```go
import "github.com/zerodha/kite-mcp-server/kc/templates"

// Parse templates
tmpl, err := template.ParseFS(templates.FS, "base.html", "status.html")

// Execute with data
tmpl.ExecuteTemplate(w, "base", data)
```

### Template Inheritance

Templates use Go's `template` block system:

```html
<!-- base.html -->
{{define "base"}}
<!DOCTYPE html>
<html>
<head><title>{{.Title}}</title></head>
<body>{{template "content" .}}</body>
</html>
{{end}}

<!-- status.html -->
{{define "content"}}
<h1>Server Status</h1>
<p>Version: {{.Version}}</p>
{{end}}
```

### Template Data

| Template | Data Struct |
|----------|-------------|
| `status.html` | `{Title, Version, Mode}` |
| `login_success.html` | `{Title}` |

### Testing Requirements

- Verify templates parse without errors
- Test template execution with sample data
- Ensure embedded files are included in binary

### Common Patterns

1. **Embed at Package Level**: Single `FS` variable for all templates
2. **Parse Multiple**: Always include `base.html` when parsing
3. **Execute Named**: Use `ExecuteTemplate(w, "base", data)` for inheritance

## Dependencies

### Standard Library

| Package | Purpose |
|---------|---------|
| `embed` | Compile-time file embedding |
| `html/template` | Template parsing and execution |

<!-- MANUAL: -->
