package mcp

import (
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zerodha/kite-mcp-server/kc"
)

func getSessionID(request *mcp.CallToolRequest) string {
	sessionID := request.Session.ID()
	if sessionID == "" {
		return defaultStdioSessionID
	}
	return sessionID
}

type LoginTool struct{}

func (*LoginTool) Definition() *mcp.Tool {
	return NewTool("login",
		"Login to Kite or refresh an expired 24-hour Kite session. Returns a link that the user should click to authorize access.",
		nil,
	)
}

func (*LoginTool) Handler(manager *kc.Manager) ToolHandler {
	return func(request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		sessionID := getSessionID(request)
		manager.Logger.Info("Login tool called", "session_id", sessionID)

		if client, err := manager.GetAuthenticatedClient(sessionID); err == nil {
			profile, err := client.GetUserProfile()
			if err == nil {
				return NewToolResultText(fmt.Sprintf("You are already logged in as %s.", profile.UserName)), nil
			}
		}

		url, err := manager.GenerateLoginURL(sessionID)
		if err != nil {
			manager.Logger.Error("Error generating Kite login URL", "session_id", sessionID, "error", err)
			return NewToolResultError("Failed to generate Kite login URL"), nil
		}

		return NewToolResultText(fmt.Sprintf(`Login to Kite: %s

**After login, copy the request_token from the URL and use complete_login tool.**
Example URL: localhost:8080/callback?request_token=ABC123&...
Then call: complete_login with request_token="ABC123"`, url)), nil
	}
}

type CompleteLoginTool struct{}

var completeLoginSchema = json.RawMessage(`{
	"type": "object",
	"properties": {
		"request_token": {
			"type": "string",
			"description": "The request_token from the Kite callback URL"
		}
	},
	"required": ["request_token"]
}`)

func (*CompleteLoginTool) Definition() *mcp.Tool {
	return NewTool("complete_login",
		"Complete Kite login using request_token from callback URL. Use after clicking login link in stdio mode.",
		completeLoginSchema,
	)
}

func (*CompleteLoginTool) Handler(manager *kc.Manager) ToolHandler {
	return func(request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		sessionID := getSessionID(request)
		args := GetArguments(request)

		requestToken := SafeAssertString(args["request_token"], "")
		if requestToken == "" {
			return NewToolResultError("request_token is required"), nil
		}

		creds, err := manager.CompleteLogin(requestToken)
		if err != nil {
			manager.Logger.Error("Failed to complete Kite login", "error", err)
			return NewToolResultError(fmt.Sprintf("Failed to complete login: %v", err)), nil
		}

		if err := manager.SessionManager().UpdateCredentials(sessionID, creds); err != nil {
			return NewToolResultError("Failed to store credentials"), nil
		}

		return NewToolResultText(fmt.Sprintf("Successfully logged in as %s!", creds.UserID)), nil
	}
}
