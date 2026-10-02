package backend

import (
	"testing"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
	"github.com/stretchr/testify/require"
)

func TestIdentityFromOrganizations(t *testing.T) {
	first := OrganizationSummary{ID: "org-a", Name: "alpha", Type: OrgTypeClient}
	pinned := OrganizationSummary{ID: "org-b", Name: "beta", Type: OrgTypeProvider}

	got, err := identityFromOrganizations("org-b", []OrganizationSummary{first, pinned})
	require.NoError(t, err)
	require.Equal(t, &Identity{IsService: true, OrgID: "org-b", Name: "beta", OrgType: OrgTypeProvider}, got)

	_, err = identityFromOrganizations("org-missing", []OrganizationSummary{first, pinned})
	require.Error(t, err)

	got, err = identityFromOrganizations("", []OrganizationSummary{first})
	require.NoError(t, err)
	require.Equal(t, &Identity{IsService: true, OrgID: "org-a", Name: "alpha", OrgType: OrgTypeClient}, got)

	// Several visible orgs and no pin: never guess, so the type stays unknown.
	got, err = identityFromOrganizations("", []OrganizationSummary{first, pinned})
	require.NoError(t, err)
	require.Equal(t, &Identity{IsService: true}, got)
	require.False(t, got.OrgType.Known())
}

func TestMapOrganizationType(t *testing.T) {
	tests := []struct {
		in   protov1.OrganizationType
		want OrgType
	}{
		{protov1.OrganizationType_ORGANIZATION_TYPE_CLIENT, OrgTypeClient},
		{protov1.OrganizationType_ORGANIZATION_TYPE_PROVIDER, OrgTypeProvider},
		{protov1.OrganizationType_ORGANIZATION_TYPE_UNSPECIFIED, OrgTypeUnknown},
	}
	for _, tc := range tests {
		got := mapOrganization(&protov1.Organization{Id: "o", Name: "n", Type: tc.in})
		require.Equal(t, tc.want, got.Type, tc.in.String())
	}
	require.Equal(t, OrganizationSummary{}, mapOrganization(nil))
}

func TestParseOrgType(t *testing.T) {
	for in, want := range map[string]OrgType{
		"client": OrgTypeClient, " Provider ": OrgTypeProvider, "PROVIDER": OrgTypeProvider,
	} {
		got, err := ParseOrgType(in)
		require.NoError(t, err, in)
		require.Equal(t, want, got, in)
	}
	for _, in := range []string{"", "auto", "tenant"} {
		_, err := ParseOrgType(in)
		require.Error(t, err, in)
	}
	require.Equal(t, "unknown", OrgTypeUnknown.String())
	require.False(t, OrgTypeUnknown.Known())
}
