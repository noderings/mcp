package tools

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPaidCreateTools(t *testing.T) {
	require.True(t, IsPaidCreate("create_virtual_machine"))
	require.False(t, IsPaidCreate("list_virtual_machines"))
	require.False(t, IsPaidCreate("update_virtual_machine_power"))
	require.False(t, IsPaidCreate("delete_virtual_machine"))
	require.False(t, IsPaidCreate("create_snapshot"))
	require.False(t, IsPaidCreate("create_dns_zone"))
	require.False(t, IsPaidCreate("create_ticket"))
	require.False(t, IsPaidCreate("create_plan"))
	require.Contains(t, PaidCreateToolNames(), "create_virtual_machine")
}
