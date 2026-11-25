package toolerr

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/mark3labs/mcp-go/mcp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Code is a stable machine-readable tool error class.
type Code string

const (
	CodeUnauthenticated    Code = "unauthenticated"
	CodeForbidden          Code = "forbidden"
	CodeNotFound           Code = "not_found"
	CodeInvalid            Code = "invalid"
	CodeAlreadyExists      Code = "already_exists"
	CodeFailedPrecondition Code = "failed_precondition"
	CodeBackend            Code = "backend"
	CodeInternal           Code = "internal"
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
		case codes.AlreadyExists:
			return New(CodeAlreadyExists, clientFacingMessage(st.Message(), "resource already exists"), "")
		case codes.FailedPrecondition:
			return New(CodeFailedPrecondition, clientFacingMessage(st.Message(), "request cannot be completed"), "")
		case codes.ResourceExhausted:
			return New(CodeFailedPrecondition, clientFacingMessage(st.Message(), "quota exceeded"), "")
		default:
			return New(CodeBackend, "backend request failed", "")
		}
	}
	return New(CodeInternal, "internal error", "")
}

// MapKeepingInvalidMessage is Map, except that a backend InvalidArgument keeps
// its client-safe message (for example "this domain is reserved and cannot be
// hosted") instead of the generic "invalid argument". Use it only for RPCs whose
// validation messages are written for end users.
func MapKeepingInvalidMessage(err error) Error {
	te := Map(err)
	if te.Code != CodeInvalid || te.Message != "invalid argument" {
		return te
	}
	if st, ok := status.FromError(err); ok && st.Code() == codes.InvalidArgument {
		te.Message = clientFacingMessage(st.Message(), te.Message)
	}
	return te
}

const maxClientStatusMessage = 300

// clientFacingMessage keeps a gateway sentence such as a credit refusal.
// Internal details, tokens, and multi-line traces stay on the fallback.
func clientFacingMessage(msg, fallback string) string {
	msg = strings.TrimSpace(msg)
	if msg == "" || strings.ContainsAny(msg, "\r\n") || utf8.RuneCountInString(msg) > maxClientStatusMessage {
		return fallback
	}
	lower := strings.ToLower(msg)
	for _, bad := range []string{"bearer ", "eyj", "password", "secret", "stack trace", "panic"} {
		if strings.Contains(lower, bad) {
			return fallback
		}
	}
	return platformName.ReplaceAllString(msg, "this provider")
}

// platformName matches hypervisor product names. Which hypervisor runs a VM is
// the provider's business, so backend sentences such as "Snapshots are not
// available on <hypervisor>." reach clients as "... on this provider.".
var platformName = regexp.MustCompile(`(?i)\b(?:proxmox(?: ve)?|virtfusion|solusvm(?: 2)?|pterodactyl)\b`)
