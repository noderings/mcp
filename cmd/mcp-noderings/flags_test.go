package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/noderings/mcp/internal/config"
)

func resetCLIFlags() {
	configPath = ""
	transport = ""
	address = ""
	endpointPath = ""
	disableWrite = true
	enabledTools = nil
	orgType = config.OrgTypeAuto
	serverAuthToken = ""
}

func TestApplyFlagOverridesUnspecifiedLeavesConfig(t *testing.T) {
	t.Cleanup(resetCLIFlags)
	resetCLIFlags()
	root := newRoot()
	cfg := config.Default()
	wantEnabled := append([]string(nil), cfg.Tools.Enabled...)
	applyFlagOverrides(root, &cfg)
	require.True(t, cfg.Tools.DisableWrite)
	require.Equal(t, wantEnabled, cfg.Tools.Enabled)
	require.Equal(t, config.OrgTypeAuto, cfg.Tools.OrgType)
	require.Empty(t, cfg.HTTP.ServerAuthToken)
}

func TestApplyFlagOverridesGrafanaFlags(t *testing.T) {
	t.Cleanup(resetCLIFlags)
	resetCLIFlags()
	root := newRoot()
	require.NoError(t, root.ParseFlags([]string{
		"--disable-write=false",
		"--enabled-tools", "identity,vms",
		"--org-type", "provider",
		"--server-auth-token", "caller-secret",
		"-t", "sse",
	}))
	cfg := config.Default()
	applyFlagOverrides(root, &cfg)
	require.False(t, cfg.Tools.DisableWrite)
	require.Equal(t, []string{"identity", "vms"}, cfg.Tools.Enabled)
	require.Equal(t, config.OrgTypeProvider, cfg.Tools.OrgType)
	require.Equal(t, "caller-secret", cfg.HTTP.ServerAuthToken)
	require.Equal(t, "sse", cfg.Transport)
}
