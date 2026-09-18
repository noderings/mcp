package auth

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFromContextFailClosed(t *testing.T) {
	_, err := FromContext(context.Background())
	require.Error(t, err)

	ctx := WithIdentity(context.Background(), Identity{Subject: "caller", Source: "http-bearer"})
	id, err := FromContext(ctx)
	require.NoError(t, err)
	require.Equal(t, "caller", id.Subject)
}

func TestEqualConstantTime(t *testing.T) {
	require.True(t, EqualConstantTime("abc", "abc"))
	require.False(t, EqualConstantTime("abc", "abd"))
	require.False(t, EqualConstantTime("abc", ""))
	require.False(t, EqualConstantTime("", "abc"))
	require.False(t, EqualConstantTime("short", "much-longer-secret"))
}

func TestTokenFingerprintAndLength(t *testing.T) {
	require.False(t, CallerTokenLongEnough("short"))
	require.True(t, CallerTokenLongEnough("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"))
	a := TokenFingerprint("one")
	b := TokenFingerprint("two")
	require.Len(t, a, 64)
	require.NotEqual(t, a, b)
	require.NotContains(t, a, "one")
}

func TestParseBearer(t *testing.T) {
	tok, ok := ParseBearer("Bearer secret")
	require.True(t, ok)
	require.Equal(t, "secret", tok)
	_, ok = ParseBearer("Basic x")
	require.False(t, ok)
}

func TestTokenSourceGetParsesCommentsAndRejectsMultiple(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	require.NoError(t, os.WriteFile(path, []byte("# vault header\neyJhbGciOiJIUzI1NiJ9.payload.sig\n"), 0o600))
	ts := NewTokenSource("", path)
	v, err := ts.Get()
	require.NoError(t, err)
	require.Equal(t, "eyJhbGciOiJIUzI1NiJ9.payload.sig", v)

	require.NoError(t, os.WriteFile(path, []byte("# only comments\n"), 0o600))
	_, err = ts.Get()
	require.Error(t, err)
	require.Contains(t, err.Error(), "empty")

	require.NoError(t, os.WriteFile(path, []byte("first-jwt\nsecond-jwt\n"), 0o600))
	_, err = ts.Get()
	require.Error(t, err)
	require.Contains(t, err.Error(), "single secret")
	require.NotContains(t, err.Error(), "first-jwt")
}

func TestTokenSourceFileReread(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	require.NoError(t, os.WriteFile(path, []byte("one\n"), 0o600))
	ts := NewTokenSource("", path)
	v, err := ts.Get()
	require.NoError(t, err)
	require.Equal(t, "one", v)
	require.NoError(t, os.WriteFile(path, []byte("two\n"), 0o600))
	v, err = ts.Get()
	require.NoError(t, err)
	require.Equal(t, "two", v)
}

func TestParseSecretsAndMatch(t *testing.T) {
	got := ParseSecrets("\n# comment\ntoken-a\ntoken-a\n\ntoken-b\n")
	require.Equal(t, []string{"token-a", "token-b"}, got)
	require.True(t, MatchSecret("token-a", got, 0))
	require.True(t, MatchSecret("token-b", got, 0))
	require.False(t, MatchSecret("token-c", got, 0))
	require.False(t, MatchSecret("token-a", got, 32))
	require.False(t, MatchSecret("", got, 0))
}

func TestTokenSourceMatchMultipleAndReread(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "callers")
	require.NoError(t, os.WriteFile(path, []byte("token-aaaaaaaaaaaaaaaaaaaaaaaaaaaa\n"), 0o600))
	ts := NewTokenSource("", path)
	fp, ok, err := ts.Match("token-aaaaaaaaaaaaaaaaaaaaaaaaaaaa", MinCallerTokenLen)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, TokenFingerprint("token-aaaaaaaaaaaaaaaaaaaaaaaaaaaa"), fp)

	require.NoError(t, os.WriteFile(path, []byte("# rotation\ntoken-aaaaaaaaaaaaaaaaaaaaaaaaaaaa\ntoken-bbbbbbbbbbbbbbbbbbbbbbbbbbbb\n"), 0o600))
	_, ok, err = ts.Match("token-bbbbbbbbbbbbbbbbbbbbbbbbbbbb", MinCallerTokenLen)
	require.NoError(t, err)
	require.True(t, ok)
	_, ok, err = ts.Match("token-aaaaaaaaaaaaaaaaaaaaaaaaaaaa", MinCallerTokenLen)
	require.NoError(t, err)
	require.True(t, ok)
}

func TestTokenErrorsDoNotLeakSecret(t *testing.T) {
	tok, ok := ParseBearer("Bearer super-secret-value")
	require.True(t, ok)
	require.Equal(t, "super-secret-value", tok)

	_, err := FromContext(context.Background())
	require.Error(t, err)
	require.NotContains(t, err.Error(), "super-secret-value")
	require.NotContains(t, err.Error(), "Bearer")
}
