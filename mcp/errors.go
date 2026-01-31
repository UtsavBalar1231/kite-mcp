package mcp

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// MCP Server Error Codes (-32000 to -32099)
// Per JSON-RPC 2.0 spec, -32000 to -32099 are reserved for implementation-defined server errors

// ErrorCode represents a structured error code for MCP tool responses
type ErrorCode int

const (
	// Authentication & Authorization (-32000 to -32009)
	ErrCodeNotAuthenticated  ErrorCode = -32000
	ErrCodeSessionExpired    ErrorCode = -32001
	ErrCodeInvalidToken      ErrorCode = -32002
	ErrCodeInsufficientScope ErrorCode = -32003
	ErrCodeLoginRequired     ErrorCode = -32004

	// Validation (-32010 to -32019)
	ErrCodeInvalidParameter ErrorCode = -32010
	ErrCodeMissingParameter ErrorCode = -32011
	ErrCodeInvalidFormat    ErrorCode = -32012
	ErrCodeOutOfRange       ErrorCode = -32013

	// Kite API (-32020 to -32029)
	ErrCodeKiteAPIError     ErrorCode = -32020
	ErrCodeKiteRateLimit    ErrorCode = -32021
	ErrCodeKiteUnavailable  ErrorCode = -32022
	ErrCodeKiteOrderRejected ErrorCode = -32023

	// Data (-32030 to -32039)
	ErrCodeNotFound ErrorCode = -32030
	ErrCodeNoData   ErrorCode = -32031

	// Business Logic (-32040 to -32049)
	ErrCodeMarketClosed       ErrorCode = -32040
	ErrCodeInsufficientMargin ErrorCode = -32041
)

// ErrorMessages provides user-friendly messages for each error code
var ErrorMessages = map[ErrorCode]string{
	ErrCodeNotAuthenticated:   "Not authenticated. Use the login tool first.",
	ErrCodeSessionExpired:     "Session expired. Please login again.",
	ErrCodeInvalidToken:       "Invalid or expired access token.",
	ErrCodeInsufficientScope:  "Insufficient permissions for this operation.",
	ErrCodeLoginRequired:      "Login required. Please authenticate first.",
	ErrCodeInvalidParameter:   "Invalid parameter value.",
	ErrCodeMissingParameter:   "Required parameter missing.",
	ErrCodeInvalidFormat:      "Invalid format for parameter.",
	ErrCodeOutOfRange:         "Parameter value out of valid range.",
	ErrCodeKiteAPIError:       "Kite API error. Please try again.",
	ErrCodeKiteRateLimit:      "Rate limit exceeded. Wait before retrying.",
	ErrCodeKiteUnavailable:    "Kite API is temporarily unavailable.",
	ErrCodeKiteOrderRejected:  "Order was rejected by the exchange.",
	ErrCodeNotFound:           "Requested resource not found.",
	ErrCodeNoData:             "No data available for the request.",
	ErrCodeMarketClosed:       "Market is closed.",
	ErrCodeInsufficientMargin: "Insufficient margin for this trade.",
}

// NewToolResultWithCode creates an error result with structured error code in metadata
func NewToolResultWithCode(code ErrorCode, details string) *mcp.CallToolResult {
	msg := ErrorMessages[code]
	if msg == "" {
		msg = "An error occurred"
	}
	if details != "" {
		msg = msg + " " + details
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: msg},
		},
		IsError: true,
		Meta: map[string]any{
			"error_code":    int(code),
			"error_message": ErrorMessages[code],
		},
	}
}

// NewValidationError creates a validation error result for parameter issues
func NewValidationError(param, message string) *mcp.CallToolResult {
	return NewToolResultWithCode(ErrCodeInvalidParameter, "Parameter '"+param+"': "+message)
}

// NewAuthError creates an authentication error result
func NewAuthError(details string) *mcp.CallToolResult {
	return NewToolResultWithCode(ErrCodeNotAuthenticated, details)
}

// NewSessionExpiredError creates a session expired error result
func NewSessionExpiredError() *mcp.CallToolResult {
	return NewToolResultWithCode(ErrCodeSessionExpired, "")
}

// NewKiteAPIError creates a Kite API error result
func NewKiteAPIError(details string) *mcp.CallToolResult {
	return NewToolResultWithCode(ErrCodeKiteAPIError, details)
}

// NewNotFoundError creates a not found error result
func NewNotFoundError(resource string) *mcp.CallToolResult {
	return NewToolResultWithCode(ErrCodeNotFound, resource)
}
