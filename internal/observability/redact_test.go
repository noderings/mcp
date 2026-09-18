package observability

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRedactOmitsSecrets(t *testing.T) {
	const secret = "super-secret-caller-token"
	in := "rpc failed Authorization: Bearer " + secret + " cookie=session=abc"
	out := Redact(in)
	require.NotContains(t, out, secret)
	require.NotContains(t, out, "Bearer "+secret)
	require.Contains(t, out, "REDACTED")
	require.NotContains(t, out, "session=abc")
	require.Equal(t, "", Redact(""))
}

func TestRedactJWTAndTokenAssignment(t *testing.T) {
	jwt := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U"
	out := Redact("TOKEN=" + jwt + " leftover")
	require.NotContains(t, out, jwt)
	require.Contains(t, out, "REDACTED")
	require.Contains(t, out, "leftover")
}
