package tools

import (
	"testing"

	"github.com/noderings/mcp/internal/backend"
	"github.com/stretchr/testify/require"
)

func TestToolAudienceTableCoversClientAndProvider(t *testing.T) {
	require.Equal(t, AudienceClient, ToolAudience("list_virtual_machines"))
	require.Equal(t, AudienceClient, ToolAudience("create_virtual_machine"))
	require.Equal(t, AudienceProvider, ToolAudience("list_nodes"))
	require.Equal(t, AudienceAny, ToolAudience("get_identity"))

	require.True(t, ToolAudience("list_virtual_machines").Allows(backend.OrgTypeClient))
	require.False(t, ToolAudience("list_virtual_machines").Allows(backend.OrgTypeProvider))
	require.True(t, ToolAudience("list_nodes").Allows(backend.OrgTypeProvider))
	require.False(t, ToolAudience("list_nodes").Allows(backend.OrgTypeClient))
	require.True(t, ToolAudience("get_identity").Allows(backend.OrgTypeUnknown))
}

func TestRegisterAllIncludesBothAudiences(t *testing.T) {
	// Covered indirectly: RegisterAll registers every enabled group once.
	// Ensure the catalog still distinguishes audiences used by oauth filtering.
	seenClient, seenProvider := false, false
	for _, g := range groups {
		if g.audience == AudienceClient {
			seenClient = true
		}
		if g.audience == AudienceProvider {
			seenProvider = true
		}
	}
	require.True(t, seenClient)
	require.True(t, seenProvider)
}
