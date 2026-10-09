package tools

import "github.com/noderings/mcp/internal/backend"

// Audience says which kind of organization a tool group is useful to.
//
// It mirrors how the backend authorizes RPCs: client-scoped services are
// refused for provider organizations (except ticketing) and provider-scoped
// services are refused for client organizations. Hiding tools the backend
// would refuse is a usability and token-budget measure. It is not a security
// control; the backend remains the only authorization decision.
type Audience uint8

const (
	// AudienceAny tools work for every organization type, and are also the only
	// tools registered when the organization type is unknown.
	AudienceAny Audience = iota
	// AudienceClient tools call client-scoped RPCs.
	AudienceClient
	// AudienceProvider tools call provider-scoped RPCs.
	AudienceProvider
)

func (a Audience) String() string {
	switch a {
	case AudienceClient:
		return "client"
	case AudienceProvider:
		return "provider"
	default:
		return "any"
	}
}

// Allows reports whether tools for audience a should be offered to org.
// An unknown org only receives AudienceAny tools (fail safe: never guess).
func (a Audience) Allows(org backend.OrgType) bool {
	switch a {
	case AudienceClient:
		return org == backend.OrgTypeClient
	case AudienceProvider:
		return org == backend.OrgTypeProvider
	default:
		return true
	}
}
