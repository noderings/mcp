package toolerr

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Code is a stable machine-readable tool error class.
type Code string

const (
	CodeUnauthenticated Code = "unauthenticated"
	CodeForbidden       Code = "forbidden"
	CodeNotFound        Code = "not_found"
	CodeInvalid         Code = "invalid"
	CodeBackend         Code = "backend"
	CodeInternal        Code = "internal"
)

// Error is returned to MCP clients as structured JSON (no secrets / stacks).
type Error struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint,omitempty"`
}

func (e Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func New(code Code, message, hint string) Error {
	return Error{Code: code, Message: message, Hint: hint}
}

// Result builds an MCP tool error result with structured JSON body.
func Result(err error) *mcp.CallToolResult {
	var te Error
	if !errors.As(err, &te) {
		te = Map(err)
	}
	b, _ := json.Marshal(te)
	return mcp.NewToolResultError(string(b))
}

// Map converts backend / validation errors into safe tool errors.
func Map(err error) Error {
	if err == nil {
		return New(CodeInternal, "unexpected nil error", "")
	}
	var te Error
	if errors.As(err, &te) {
		return te
	}
	if st, ok := status.FromError(err); ok {
		switch st.Code() {
		case codes.Unauthenticated:
			return New(CodeUnauthenticated, "authentication required", "check TOKEN / TOKEN_FILE")
		case codes.PermissionDenied:
			return New(CodeForbidden, "permission denied", "check service-account roles")
		case codes.NotFound:
			return New(CodeNotFound, "resource not found", "")
		case codes.InvalidArgument:
			return New(CodeInvalid, "invalid argument", "")
		default:
			return New(CodeBackend, "backend request failed", "")
		}
	}
	return New(CodeInternal, "internal error", "")
}
