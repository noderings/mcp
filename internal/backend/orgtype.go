package backend

import (
	"fmt"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
)

// OrgType is the kind of Noderings organization a service account belongs to.
// The backend authorizes client-scoped and provider-scoped RPCs by this type, so
// the MCP server uses it to decide which tools are worth advertising.
type OrgType string

const (
	// OrgTypeUnknown means the type could not be determined (detection failed,
	// several organizations are visible, or the backend did not report one).
	OrgTypeUnknown  OrgType = ""
	OrgTypeClient   OrgType = "client"
	OrgTypeProvider OrgType = "provider"
)

// String implements fmt.Stringer; unknown renders as "unknown" for logs and errors.
func (t OrgType) String() string {
	if t == OrgTypeUnknown {
		return "unknown"
	}
	return string(t)
}

// Known reports whether t is a concrete organization type.
func (t OrgType) Known() bool {
	return t == OrgTypeClient || t == OrgTypeProvider
}

// ParseOrgType parses a concrete organization type. It is exact-match, like the
// tools.orgType config validation, so both reject the same inputs.
func ParseOrgType(s string) (OrgType, error) {
	switch t := OrgType(s); t {
	case OrgTypeClient, OrgTypeProvider:
		return t, nil
	default:
		return OrgTypeUnknown, fmt.Errorf("invalid organization type %q (want client or provider)", s)
	}
}

func orgTypeFromProto(t protov1.OrganizationType) OrgType {
	switch t {
	case protov1.OrganizationType_ORGANIZATION_TYPE_CLIENT:
		return OrgTypeClient
	case protov1.OrganizationType_ORGANIZATION_TYPE_PROVIDER:
		return OrgTypeProvider
	default:
		return OrgTypeUnknown
	}
}
