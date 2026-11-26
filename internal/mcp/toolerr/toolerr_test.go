package toolerr

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestMapGRPC(t *testing.T) {
	passthrough := New(CodeInvalid, "id must be a UUID", "use a canonical UUID string")
	tests := []struct {
		name string
		err  error
		want Code
	}{
		{"unauthenticated", status.Error(codes.Unauthenticated, "jwt expired"), CodeUnauthenticated},
		{"forbidden", status.Error(codes.PermissionDenied, "nope"), CodeForbidden},
		{"not_found", status.Error(codes.NotFound, "missing"), CodeNotFound},
		{"invalid", status.Error(codes.InvalidArgument, "bad field"), CodeInvalid},
		{"unavailable", status.Error(codes.Unavailable, "boom"), CodeBackend},
		{"unknown", status.Error(codes.Unknown, "x"), CodeBackend},
		{"internal_status", status.Error(codes.Internal, "stack"), CodeBackend},
		{"plain", errors.New("plain failure"), CodeInternal},
		{"nil", nil, CodeInternal},
		{"passthrough", passthrough, CodeInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := Map(tt.err)
			require.Equal(t, tt.want, e.Code)
			if st, ok := status.FromError(tt.err); ok && st.Message() != "" {
				require.NotContains(t, e.Message, st.Message())
				require.NotContains(t, e.Hint, st.Message())
			}
			if tt.name == "passthrough" {
				require.Equal(t, passthrough, e)
			}
		})
	}
}

func TestMapAlreadyExistsAndQuota(t *testing.T) {
	exists := Map(status.Error(codes.AlreadyExists, "Domain already hosted."))
	require.Equal(t, CodeAlreadyExists, exists.Code)
	require.Equal(t, "Domain already hosted.", exists.Message)

	unsafe := Map(status.Error(codes.AlreadyExists, "token eyJhbGciOiJIUzI1NiJ9.secret"))
	require.Equal(t, CodeAlreadyExists, unsafe.Code)
	require.Equal(t, "resource already exists", unsafe.Message)

	quota := Map(status.Error(codes.ResourceExhausted, "Quota check failed for 'DNS zones': limit reached."))
	require.Equal(t, CodeFailedPrecondition, quota.Code)
	require.Equal(t, "Quota check failed for 'DNS zones': limit reached.", quota.Message)

	quotaUnsafe := Map(status.Error(codes.ResourceExhausted, "panic: nil pointer"))
	require.Equal(t, CodeFailedPrecondition, quotaUnsafe.Code)
	require.Equal(t, "quota exceeded", quotaUnsafe.Message)
}

func TestMapKeepingInvalidMessage(t *testing.T) {
	reserved := "this domain is reserved and cannot be hosted"
	e := MapKeepingInvalidMessage(status.Error(codes.InvalidArgument, reserved))
	require.Equal(t, CodeInvalid, e.Code)
	require.Equal(t, reserved, e.Message)

	unsafe := MapKeepingInvalidMessage(status.Error(codes.InvalidArgument, "bearer abc123"))
	require.Equal(t, CodeInvalid, unsafe.Code)
	require.Equal(t, "invalid argument", unsafe.Message)

	// Other codes and passthrough errors behave exactly like Map.
	require.Equal(t, CodeNotFound, MapKeepingInvalidMessage(status.Error(codes.NotFound, "missing")).Code)
	passthrough := New(CodeInvalid, "id must be a UUID", "use a canonical UUID string")
	require.Equal(t, passthrough, MapKeepingInvalidMessage(passthrough))
}

func TestMapFailedPreconditionKeepsClientMessage(t *testing.T) {
	msg := "Insufficient prepaid credits. Minimum balance of $10.00 required to provision resources."
	e := Map(status.Error(codes.FailedPrecondition, msg))
	require.Equal(t, CodeFailedPrecondition, e.Code)
	require.Equal(t, msg, e.Message)
}

func TestMapFailedPreconditionDropsUnsafeMessage(t *testing.T) {
	e := Map(status.Error(codes.FailedPrecondition, "token eyJhbGciOiJIUzI1NiJ9.secret"))
	require.Equal(t, CodeFailedPrecondition, e.Code)
	require.Equal(t, "request cannot be completed", e.Message)
	require.NotContains(t, e.Message, "eyJ")
}

func TestMapFailedPreconditionHidesHypervisorName(t *testing.T) {
	for in, want := range map[string]string{
		"Snapshots are not available on VirtFusion.":                             "Snapshots are not available on this provider.",
		"Guest firewall rulesets are not available on SolusVM.":                  "Guest firewall rulesets are not available on this provider.",
		"This plan requires dedicated cores, which virtfusion does not support.": "This plan requires dedicated cores, which this provider does not support.",
		"Proxmox VE rejected the request.":                                       "this provider rejected the request.",
	} {
		e := Map(status.Error(codes.FailedPrecondition, in))
		require.Equal(t, CodeFailedPrecondition, e.Code)
		require.Equal(t, want, e.Message, in)
	}
}

func TestResultJSON(t *testing.T) {
	res := Result(New(CodeInvalid, "bad id", "use uuid"))
	require.True(t, res.IsError)
	require.Len(t, res.Content, 1)

	text := mcp.GetTextFromContent(res.Content[0])
	require.NotEmpty(t, text)

	var parsed Error
	require.NoError(t, json.Unmarshal([]byte(text), &parsed))
	require.Equal(t, CodeInvalid, parsed.Code)
	require.Equal(t, "bad id", parsed.Message)
	require.Equal(t, "use uuid", parsed.Hint)
}
