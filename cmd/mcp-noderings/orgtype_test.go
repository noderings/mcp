package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/config"
)

// scriptedIdentity returns the queued results in order, then repeats the last one.
type scriptedIdentity struct {
	results []identityResult
	calls   int
}

type identityResult struct {
	id  *backend.Identity
	err error
}

func (s *scriptedIdentity) GetIdentity(context.Context) (*backend.Identity, error) {
	i := s.calls
	if i >= len(s.results) {
		i = len(s.results) - 1
	}
	s.calls++
	return s.results[i].id, s.results[i].err
}

func identityOf(t backend.OrgType) identityResult {
	return identityResult{id: &backend.Identity{IsService: true, OrgType: t}}
}

func errResult(code codes.Code) identityResult {
	return identityResult{err: status.Error(code, "boom")}
}

func TestResolveOrgType(t *testing.T) {
	tests := []struct {
		name       string
		configured string
		results    []identityResult
		want       backend.OrgType
		wantErr    string
		wantCalls  int
	}{
		{name: "auto detects client", configured: config.OrgTypeAuto, results: []identityResult{identityOf(backend.OrgTypeClient)}, want: backend.OrgTypeClient, wantCalls: 1},
		{name: "auto detects provider", configured: config.OrgTypeAuto, results: []identityResult{identityOf(backend.OrgTypeProvider)}, want: backend.OrgTypeProvider, wantCalls: 1},
		{name: "empty config behaves as auto", configured: "", results: []identityResult{identityOf(backend.OrgTypeClient)}, want: backend.OrgTypeClient, wantCalls: 1},
		{name: "auto with ambiguous org stays unknown", configured: config.OrgTypeAuto, results: []identityResult{identityOf(backend.OrgTypeUnknown)}, want: backend.OrgTypeUnknown, wantCalls: 1},
		{name: "auto with nil identity stays unknown", configured: config.OrgTypeAuto, results: []identityResult{{}}, want: backend.OrgTypeUnknown, wantCalls: 1},
		{name: "auto with permission error fails safe without retry", configured: config.OrgTypeAuto, results: []identityResult{errResult(codes.PermissionDenied)}, want: backend.OrgTypeUnknown, wantCalls: 1},
		{name: "auto retries transient error then succeeds", configured: config.OrgTypeAuto, results: []identityResult{errResult(codes.Unavailable), identityOf(backend.OrgTypeProvider)}, want: backend.OrgTypeProvider, wantCalls: 2},
		{name: "auto gives up after transient retries", configured: config.OrgTypeAuto, results: []identityResult{errResult(codes.Unavailable)}, want: backend.OrgTypeUnknown, wantCalls: orgDetectAttempts},
		{name: "pinned matches detected", configured: config.OrgTypeClient, results: []identityResult{identityOf(backend.OrgTypeClient)}, want: backend.OrgTypeClient, wantCalls: 1},
		{name: "pinned mismatch is a startup error", configured: config.OrgTypeClient, results: []identityResult{identityOf(backend.OrgTypeProvider)}, wantErr: `tools.orgType is "client" but the service account belongs to a provider organization`, wantCalls: 1},
		{name: "pinned used when detection fails", configured: config.OrgTypeProvider, results: []identityResult{errResult(codes.PermissionDenied)}, want: backend.OrgTypeProvider, wantCalls: 1},
		{name: "pinned used when backend reports no type", configured: config.OrgTypeClient, results: []identityResult{identityOf(backend.OrgTypeUnknown)}, want: backend.OrgTypeClient, wantCalls: 1},
		{name: "invalid configured value", configured: "tenant", results: []identityResult{identityOf(backend.OrgTypeClient)}, wantErr: "tools.orgType", wantCalls: 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			src := &scriptedIdentity{results: tc.results}
			got, err := resolveOrgType(context.Background(), src, tc.configured, zerolog.Nop(), 0)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.want, got)
			}
			require.Equal(t, tc.wantCalls, src.calls)
		})
	}
}

func TestDetectOrgTypeStopsWhenContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	src := &scriptedIdentity{results: []identityResult{{err: status.Error(codes.Unavailable, "down")}}}
	_, err := detectOrgType(ctx, src, 0)
	require.ErrorIs(t, err, context.Canceled)
	require.Zero(t, src.calls)
}

// blockingIdentity blocks until the context passed to GetIdentity is done.
type blockingIdentity struct{ calls int }

func (b *blockingIdentity) GetIdentity(ctx context.Context) (*backend.Identity, error) {
	b.calls++
	<-ctx.Done()
	return nil, status.FromContextError(ctx.Err()).Err()
}

func TestResolveOrgTypeStopsWithinBudgetAndFailsSafe(t *testing.T) {
	prev := orgDetectBudget
	orgDetectBudget = 50 * time.Millisecond
	t.Cleanup(func() { orgDetectBudget = prev })

	src := &blockingIdentity{}
	start := time.Now()
	got, err := resolveOrgType(context.Background(), src, config.OrgTypeAuto, zerolog.Nop(), 0)
	require.NoError(t, err)
	require.Equal(t, backend.OrgTypeUnknown, got)
	require.Equal(t, 1, src.calls, "budget exhausted: no further attempts")
	require.Less(t, time.Since(start), 2*time.Second)
}

func TestResolveOrgTypeBudgetExhaustedUsesPinnedType(t *testing.T) {
	prev := orgDetectBudget
	orgDetectBudget = 50 * time.Millisecond
	t.Cleanup(func() { orgDetectBudget = prev })

	got, err := resolveOrgType(context.Background(), &blockingIdentity{}, config.OrgTypeProvider, zerolog.Nop(), 0)
	require.NoError(t, err)
	require.Equal(t, backend.OrgTypeProvider, got)
}

func TestResolveOrgTypeReturnsContextErrorOnShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	src := &scriptedIdentity{results: []identityResult{identityOf(backend.OrgTypeClient)}}
	_, err := resolveOrgType(ctx, src, config.OrgTypeProvider, zerolog.Nop(), 0)
	require.ErrorIs(t, err, context.Canceled)
}

func TestIsTransient(t *testing.T) {
	require.True(t, isTransient(status.Error(codes.Unavailable, "x")))
	require.True(t, isTransient(status.Error(codes.DeadlineExceeded, "x")))
	require.False(t, isTransient(status.Error(codes.PermissionDenied, "x")))
	require.False(t, isTransient(errors.New("plain")))
}
