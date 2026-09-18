package backend

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIdentityFromOrganizations(t *testing.T) {
	first := OrganizationSummary{ID: "org-a", Name: "alpha"}
	pinned := OrganizationSummary{ID: "org-b", Name: "beta"}

	got, err := identityFromOrganizations("org-b", []OrganizationSummary{first, pinned})
	require.NoError(t, err)
	require.Equal(t, &Identity{IsService: true, OrgID: "org-b", Name: "beta"}, got)

	_, err = identityFromOrganizations("org-missing", []OrganizationSummary{first, pinned})
	require.Error(t, err)

	got, err = identityFromOrganizations("", []OrganizationSummary{first})
	require.NoError(t, err)
	require.Equal(t, &Identity{IsService: true, OrgID: "org-a", Name: "alpha"}, got)

	got, err = identityFromOrganizations("", []OrganizationSummary{first, pinned})
	require.NoError(t, err)
	require.Equal(t, &Identity{IsService: true}, got)
}
