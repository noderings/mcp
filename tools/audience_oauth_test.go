package tools

import (
	"testing"

	"github.com/noderings/mcp/internal/backend"
	"github.com/stretchr/testify/require"
)

func TestToolAudienceTableCoversClientAndProvider(t *testing.T) {
	client, ok := ToolAudience("list_virtual_machines")
	require.True(t, ok)
	require.Equal(t, AudienceClient, client)
	create, ok := ToolAudience("create_virtual_machine")
	require.True(t, ok)
	require.Equal(t, AudienceClient, create)
	provider, ok := ToolAudience("list_nodes")
	require.True(t, ok)
	require.Equal(t, AudienceProvider, provider)
	identity, ok := ToolAudience("get_identity")
	require.True(t, ok)
	require.Equal(t, AudienceAny, identity)

	require.True(t, client.Allows(backend.OrgTypeClient))
	require.False(t, client.Allows(backend.OrgTypeProvider))
	require.True(t, provider.Allows(backend.OrgTypeProvider))
	require.False(t, provider.Allows(backend.OrgTypeClient))
	require.True(t, identity.Allows(backend.OrgTypeUnknown))

	_, ok = ToolAudience("not_a_tool")
	require.False(t, ok)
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
