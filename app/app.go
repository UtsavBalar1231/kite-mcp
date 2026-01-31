package app

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zerodha/kite-mcp-server/app/metrics"
	"github.com/zerodha/kite-mcp-server/kc"
	"github.com/zerodha/kite-mcp-server/kc/instruments"
	"github.com/zerodha/kite-mcp-server/kc/templates"
	"github.com/zerodha/kite-mcp-server/mcp"
	"github.com/zerodha/kite-mcp-server/oauth"
	"github.com/zerodha/kite-mcp-server/web"
)

// App represents the main application structure
type App struct {
	Config           *Config
	Version          string
	startTime        time.Time
	kcManager        *kc.Manager
	oauthServer      *oauth.Server
	jwtOauthHandlers *oauth.Handlers
	statusTemplate   *template.Template
	logger           *slog.Logger
	metrics          *metrics.Manager
	rateLimiter      *web.RateLimiter
}

// StatusPageData holds template data for the status page
type StatusPageData struct {
	Title   string
	Version string
	Mode    string
}

// Config holds the application configuration
type Config struct {
	KiteAPIKey         string
	KiteAPISecret      string
	AppMode            string
	AppPort            string
	AppHost            string
	ExcludedTools      string
	AdminSecretPath    string
	JWTSecret          string
	OAuthIssuer        string
	CredentialFilePath string // Path to encrypted credential file for session persistence
}

// Server mode constants
const (
	ModeSSE    = "sse"
	ModeStdIO  = "stdio"
	ModeHTTP   = "http"
	ModeHybrid = "hybrid"

	DefaultPort    = "8080"
	DefaultHost    = "localhost"
	DefaultAppMode = "http"
)

func NewApp(logger *slog.Logger) *App {
	// Default credential file path if not set
	credPath := os.Getenv("CREDENTIAL_FILE_PATH")
	if credPath == "" {
		credPath = "~/.config/kite-mcp/credentials.enc"
	}
	// Allow explicit disable with empty string or "none"
	if credPath == "none" || credPath == "disabled" {
		credPath = ""
	}

	return &App{
		Config: &Config{
			KiteAPIKey:         os.Getenv("KITE_API_KEY"),
			KiteAPISecret:      os.Getenv("KITE_API_SECRET"),
			AppMode:            os.Getenv("APP_MODE"),
			AppPort:            os.Getenv("APP_PORT"),
			AppHost:            os.Getenv("APP_HOST"),
			ExcludedTools:      os.Getenv("EXCLUDED_TOOLS"),
			AdminSecretPath:    os.Getenv("ADMIN_ENDPOINT_SECRET_PATH"),
			JWTSecret:          os.Getenv("JWT_SECRET"),
			OAuthIssuer:        os.Getenv("OAUTH_ISSUER"),
			CredentialFilePath: credPath,
		},
		Version:   "v0.0.0",
		startTime: time.Now(),
		logger:    logger,
	}
}

func (app *App) SetVersion(version string) {
	app.Version = version
}

func (app *App) LoadConfig() error {
	if app.Config.AppMode == "" {
		app.Config.AppMode = DefaultAppMode
	}
	if app.Config.AppPort == "" {
		app.Config.AppPort = DefaultPort
	}
	if app.Config.AppHost == "" {
		app.Config.AppHost = DefaultHost
	}
	if app.Config.KiteAPIKey == "" || app.Config.KiteAPISecret == "" {
		return fmt.Errorf("KITE_API_KEY or KITE_API_SECRET is missing")
	}
	if app.Config.JWTSecret == "" {
		return fmt.Errorf("JWT_SECRET is required (32+ bytes)")
	}
	// Default OAuth issuer to local URL if not set
	if app.Config.OAuthIssuer == "" {
		app.Config.OAuthIssuer = "http://" + app.Config.AppHost + ":" + app.Config.AppPort
	}
	return nil
}

func (app *App) RunServer() error {
	url := app.buildServerURL()
	app.configureHTTPClient()
	mcpServer, err := app.initializeServices()
	if err != nil {
		return err
	}
	srv := app.createHTTPServer(url)
	app.setupGracefulShutdown(srv)
	return app.startServer(srv, mcpServer, url)
}

func (app *App) buildServerURL() string {
	return app.Config.AppHost + ":" + app.Config.AppPort
}

func (app *App) configureHTTPClient() {
	http.DefaultClient.Timeout = 30 * time.Second
}

func (app *App) initializeServices() (*mcpsdk.Server, error) {
	app.logger.Info("Initializing services...")
	// --- Instruments Manager ---
	instManager, err := instruments.New(instruments.Config{Logger: app.logger})
	if err != nil {
		return nil, fmt.Errorf("failed to create instruments manager: %w", err)
	}

	// --- Metrics & Rate Limiter ---
	app.metrics = metrics.New(metrics.Config{
		ServiceName:     "kite-mcp-server",
		AdminSecretPath: app.Config.AdminSecretPath,
		AutoCleanup:     true,
	})
	app.rateLimiter = web.NewRateLimiter()

	// --- Kite Connect Manager ---
	kcManager, err := kc.New(kc.Config{
		APIKey:             app.Config.KiteAPIKey,
		APISecret:          app.Config.KiteAPISecret,
		Logger:             app.logger,
		Metrics:            app.metrics,
		Instruments:        instManager,
		CredentialFilePath: app.Config.CredentialFilePath,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create Kite Connect manager: %w", err)
	}
	app.kcManager = kcManager

	// --- JWT OAuth Server ---
	app.oauthServer = oauth.New(oauth.Config{
		Issuer:    app.Config.OAuthIssuer,
		JWTSecret: []byte(app.Config.JWTSecret),
		TokenTTL:  24 * time.Hour,
	})
	app.jwtOauthHandlers = oauth.NewHandlers(app.oauthServer, app.kcManager, app.logger)

	if err := app.initStatusPageTemplate(); err != nil {
		app.logger.Warn("Failed to initialize status template", "error", err)
	}

	// --- MCP Server & Tools ---
	app.logger.Info("Creating MCP server and registering tools...")
	mcpServer := mcpsdk.NewServer(
		&mcpsdk.Implementation{Name: "Kite MCP Server", Version: app.Version},
		&mcpsdk.ServerOptions{
			Capabilities: &mcpsdk.ServerCapabilities{
				Tools: &mcpsdk.ToolCapabilities{},
			},
			Instructions: serverInstructions,
		},
	)
	mcp.RegisterTools(mcpServer, kcManager, app.Config.ExcludedTools, app.logger)

	app.logger.Info("All services initialized.")
	return mcpServer, nil
}

func (app *App) createHTTPServer(url string) *http.Server {
	return &http.Server{
		Addr:         url,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
}

func (app *App) setupGracefulShutdown(srv *http.Server) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	go func() {
		defer stop()
		<-ctx.Done()
		app.logger.Info("Shutting down server...")

		// Shutdown services
		app.kcManager.Shutdown()
		app.metrics.Shutdown()

		// Shutdown HTTP server
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			app.logger.Error("Server shutdown error", "error", err)
		}
		app.logger.Info("Server shutdown complete")
	}()
}

func (app *App) setupMux() *http.ServeMux {
	mux := http.NewServeMux()

	// Health endpoints (before auth middleware, no rate limiting)
	mux.HandleFunc("GET /healthz", app.handleHealthz)
	mux.HandleFunc("GET /readyz", app.handleReadyz)

	if app.Config.AdminSecretPath != "" {
		mux.HandleFunc("/admin/", app.metrics.AdminHTTPHandler())
	}
	mux.HandleFunc("/", app.serveStatusPage)
	// OAuth endpoints (JWT-based)
	mux.HandleFunc("/callback", app.jwtOauthHandlers.HandleCallback)
	mux.Handle("/authorize", app.rateLimiter.Middleware(http.HandlerFunc(app.jwtOauthHandlers.HandleAuthorize)))
	mux.Handle("/token", app.rateLimiter.Middleware(http.HandlerFunc(app.jwtOauthHandlers.HandleToken)))
	mux.HandleFunc("/.well-known/oauth-authorization-server", app.jwtOauthHandlers.HandleDiscovery)
	mux.HandleFunc("/.well-known/oauth-protected-resource", app.jwtOauthHandlers.HandleProtectedResourceMetadata)
	mux.HandleFunc("/register", app.jwtOauthHandlers.HandleRegister)
	return mux
}

func (app *App) serveHTTPServer(srv *http.Server) {
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		app.logger.Error("HTTP server error", "error", err)
	}
}

func (app *App) startServer(srv *http.Server, mcpServer *mcpsdk.Server, url string) error {
	switch app.Config.AppMode {
	default:
		return fmt.Errorf("invalid APP_MODE: %s", app.Config.AppMode)
	case ModeHybrid:
		app.startHybridServerMode(srv, mcpServer, url)
	case ModeHTTP:
		app.startHTTPServerMode(srv, mcpServer)
	case ModeSSE:
		app.startSSEServerMode(srv, mcpServer, url)
	case ModeStdIO:
		app.startStdIOServer(srv, mcpServer)
	}
	return nil
}

func (app *App) startHTTPServerMode(srv *http.Server, mcpServer *mcpsdk.Server) {
	app.logger.Info("Starting HTTP MCP server", "url", "http://"+srv.Addr+"/mcp")
	streamable := mcpsdk.NewStreamableHTTPHandler(
		func(r *http.Request) *mcpsdk.Server { return mcpServer },
		&mcpsdk.StreamableHTTPOptions{
			Logger:         app.logger,
			SessionTimeout: 30 * time.Minute,
		},
	)
	mux := app.setupMux()
	mux.Handle("/mcp", app.oauthServer.Middleware(http.HandlerFunc(streamable.ServeHTTP)))
	srv.Handler = app.wrapWithMiddleware(mux)
	app.serveHTTPServer(srv)
}

func (app *App) startSSEServerMode(srv *http.Server, mcpServer *mcpsdk.Server, url string) {
	app.logger.Info("Starting SSE MCP server", "url", "http://"+url+"/sse")
	sseHandler := mcpsdk.NewSSEHandler(
		func(r *http.Request) *mcpsdk.Server { return mcpServer },
		nil,
	)
	mux := app.setupMux()
	mux.HandleFunc("/sse", sseHandler.ServeHTTP)
	mux.HandleFunc("/message", sseHandler.ServeHTTP)
	srv.Handler = app.wrapWithMiddleware(mux)
	app.serveHTTPServer(srv)
}

func (app *App) startHybridServerMode(srv *http.Server, mcpServer *mcpsdk.Server, url string) {
	app.logger.Info("Starting Hybrid MCP server", "url", "http://"+url)
	sseHandler := mcpsdk.NewSSEHandler(
		func(r *http.Request) *mcpsdk.Server { return mcpServer },
		nil,
	)
	streamable := mcpsdk.NewStreamableHTTPHandler(
		func(r *http.Request) *mcpsdk.Server { return mcpServer },
		&mcpsdk.StreamableHTTPOptions{
			Logger:         app.logger,
			SessionTimeout: 30 * time.Minute,
		},
	)
	mux := app.setupMux()

	mux.HandleFunc("/sse", sseHandler.ServeHTTP)
	mux.HandleFunc("/message", sseHandler.ServeHTTP)
	mux.Handle("/mcp", app.oauthServer.Middleware(http.HandlerFunc(streamable.ServeHTTP)))

	srv.Handler = app.wrapWithMiddleware(mux)
	app.serveHTTPServer(srv)
}

func (app *App) startStdIOServer(srv *http.Server, mcpServer *mcpsdk.Server) {
	app.logger.Info("Starting STDIO MCP server...")
	mux := app.setupMux()
	srv.Handler = app.wrapWithMiddleware(mux)
	go app.serveHTTPServer(srv)
	// Run the server on stdio transport
	if err := mcpServer.Run(context.Background(), &mcpsdk.StdioTransport{}); err != nil {
		app.logger.Error("STDIO server error", "error", err)
	}
}

func (app *App) initStatusPageTemplate() error {
	tmpl, err := template.ParseFS(templates.FS, "base.html", "status.html")
	if err != nil {
		return fmt.Errorf("failed to parse status template: %w", err)
	}
	app.statusTemplate = tmpl
	return nil
}

func (app *App) getStatusData() StatusPageData {
	return StatusPageData{Title: "Status", Version: app.Version, Mode: app.Config.AppMode}
}

// wrapWithMiddleware applies security headers and panic recovery middleware
func (app *App) wrapWithMiddleware(handler http.Handler) http.Handler {
	return RecoveryMiddleware(SecurityHeaders(handler), app.logger)
}

func (app *App) serveStatusPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if app.statusTemplate == nil {
		http.Error(w, "Status template not available", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := app.statusTemplate.ExecuteTemplate(w, "base", app.getStatusData()); err != nil {
		app.logger.Error("Failed to execute status template", "error", err)
	}
}

// handleHealthz is a liveness probe for Kubernetes
func (app *App) handleHealthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("ok"))
}

// handleReadyz is a readiness probe for Kubernetes
func (app *App) handleReadyz(w http.ResponseWriter, r *http.Request) {
	checks := map[string]bool{
		"kite_manager": app.kcManager != nil,
		"oauth_server": app.oauthServer != nil,
		"metrics":      app.metrics != nil,
	}

	allReady := true
	for _, ok := range checks {
		if !ok {
			allReady = false
			break
		}
	}

	w.Header().Set("Content-Type", "application/json")
	if allReady {
		w.WriteHeader(http.StatusOK)
	} else {
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	json.NewEncoder(w).Encode(checks)
}

// serverInstructions provides context for Claude's Tool Search feature
const serverInstructions = `Kite MCP Server provides secure access to Indian stock market trading via Zerodha Kite Connect API.

## Tool Categories

**Market Data (read-only, no authentication required for some):**
- get_ltp - Get last traded price for instruments
- get_quote - Get full quote data including depth
- get_ohlc - Get OHLC (Open, High, Low, Close) data
- get_historical_data - Historical OHLC candles for analysis
- search_instruments - Find tradeable instruments by name/symbol

**Portfolio (requires authentication):**
- get_profile - User profile information
- get_margins - Available trading margins (equity/commodity)
- get_holdings - Long-term holdings (CNC positions)
- get_positions - Intraday and overnight positions

**Order Management (requires authentication):**
- place_order - Place new orders (market, limit, SL, SL-M)
- modify_order - Modify pending orders
- cancel_order - Cancel pending orders
- get_orders - List all orders for the day
- get_order_history - Get status history of an order
- get_trades - Get executed trades

**GTT Orders (Good Till Triggered):**
- place_gtt - Create GTT orders for automated trading
- modify_gtt - Modify existing GTT orders
- delete_gtt - Delete GTT orders
- get_gtt_orders - List all GTT orders

**Mutual Funds:**
- get_mf_holdings - Mutual fund portfolio

**Alerts:**
- get_alerts - Get price alerts

## Authentication
Most tools require authentication. Use the OAuth flow to authenticate:
1. Call authorize endpoint to get login URL
2. User completes Zerodha login
3. Callback provides session token
4. All subsequent tool calls use the session

## When to Use
Use these tools when users ask about:
- Stock prices, quotes, or market data for Indian markets
- Portfolio holdings, positions, or margins
- Placing, modifying, or canceling stock orders
- Historical price data for analysis
- Searching for stocks/instruments on NSE/BSE
- GTT (Good Till Triggered) order management
- Mutual fund investments via Zerodha`
