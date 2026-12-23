package main

import (
	"context"
	"fmt"
	"time"

	"github.com/rs/zerolog"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/config"
	"github.com/noderings/mcp/internal/observability"
)

const (
	orgDetectAttempts = 3
	orgDetectBackoff  = time.Second
)

// orgDetectBudget caps total detection time so a slow backend cannot hold back
// the MCP handshake (stdio clients typically give up after 30s). Each call is
// additionally bounded by the client's backend.timeout. A variable only so
// tests can shorten it.
var orgDetectBudget = 12 * time.Second

// identityReader is the slice of backend.Client needed to learn the org type.
type identityReader interface {
	GetIdentity(ctx context.Context) (*backend.Identity, error)
}

// detectOrgType asks the backend which organization the service account
// belongs to. Transient failures (backend still starting) are retried a few
// times; everything else returns at once. An unknown type with a nil error means
// the backend answered but the type is ambiguous (for example several visible
// organizations and no backend.organizationID pin).
func detectOrgType(ctx context.Context, c identityReader, backoff time.Duration) (backend.OrgType, error) {
	budget, cancelBudget := context.WithTimeout(ctx, orgDetectBudget)
	defer cancelBudget()

	var lastErr error
	for attempt := 1; attempt <= orgDetectAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return backend.OrgTypeUnknown, err
		}
		if budget.Err() != nil {
			break
		}
		id, err := c.GetIdentity(budget)
		if err == nil {
			if id == nil {
				return backend.OrgTypeUnknown, nil
			}
			return id.OrgType, nil
		}
		lastErr = err
		if !isTransient(err) || attempt == orgDetectAttempts {
			break
		}
		timer := time.NewTimer(backoff * time.Duration(attempt))
		select {
		case <-budget.Done():
			timer.Stop()
			if err := ctx.Err(); err != nil {
				return backend.OrgTypeUnknown, err
			}
		case <-timer.C:
		}
	}
	return backend.OrgTypeUnknown, lastErr
}

func isTransient(err error) bool {
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded:
		return true
	default:
		return false
	}
}

// resolveOrgType decides which organization type the tool set is built for.
//
//   - auto:     use the detected type; if it cannot be determined, return
//     OrgTypeUnknown so only organization-agnostic tools are registered.
//   - client / provider: use the configured type. If detection succeeds and
//     disagrees, refuse to start rather than advertise tools that cannot work.
//     If detection is unavailable, trust the operator and warn.
//
// Detection failures never stop startup: the backend stays the authority on
// every call, and an unreachable backend must not crash-loop the server.
func resolveOrgType(ctx context.Context, c identityReader, configured string, log zerolog.Logger, backoff time.Duration) (backend.OrgType, error) {
	var pinned backend.OrgType
	if configured != "" && configured != config.OrgTypeAuto {
		t, err := backend.ParseOrgType(configured)
		if err != nil {
			return backend.OrgTypeUnknown, fmt.Errorf("tools.orgType: %w", err)
		}
		pinned = t
	}

	detected, err := detectOrgType(ctx, c, backoff)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return backend.OrgTypeUnknown, ctxErr
	}
	switch {
	case err != nil:
		ev := log.Warn().Str("error", observability.Redact(err.Error()))
		if pinned.Known() {
			ev.Str("org_type", pinned.String()).
				Msg("could not verify organization type; using tools.orgType as configured")
			return pinned, nil
		}
		ev.Msg("could not detect organization type; registering only tools that work for every organization " +
			"(set tools.orgType to client or provider, or restart once the backend is reachable)")
		return backend.OrgTypeUnknown, nil
	case !detected.Known():
		if pinned.Known() {
			log.Info().Str("org_type", pinned.String()).
				Msg("organization type not reported by backend; using tools.orgType as configured")
			return pinned, nil
		}
		log.Warn().Msg("organization type is ambiguous (set backend.organizationID or tools.orgType); " +
			"registering only tools that work for every organization")
		return backend.OrgTypeUnknown, nil
	case pinned.Known() && pinned != detected:
		return backend.OrgTypeUnknown, fmt.Errorf(
			"tools.orgType is %q but the service account belongs to a %s organization", pinned, detected)
	default:
		log.Info().Str("org_type", detected.String()).Msg("organization type resolved")
		return detected, nil
	}
}
