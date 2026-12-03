package tools

import "sort"

// paidCreateTools starts a new billed purchase or plan order. The ChatGPT
// directory endpoint omits these so the listing does not initiate paid
// digital-service checkout. Existing clients on /mcp are unchanged.
//
// Audited 2026-11-29: the MCP catalog has no one-click app install, plan
// order, or top-up tools. create_virtual_machine starts a new charge.
// Power, delete, snapshots, DNS, tickets, and provider inventory writes
// are not included here.
//
// 2026-12-03: create_domain_order and renew_domain create domain purchase
// orders. They never charge (payment is in the portal), but they start a
// paid purchase, so the directory endpoint leaves them out too.
var paidCreateTools = map[string]struct{}{
	"create_virtual_machine": {},
	"create_domain_order":    {},
	"renew_domain":           {},
}

// IsPaidCreate reports whether name starts a new billed purchase.
func IsPaidCreate(name string) bool {
	_, ok := paidCreateTools[name]
	return ok
}

// PaidCreateToolNames returns the omitted ChatGPT paid-create tool names.
func PaidCreateToolNames() []string {
	out := make([]string, 0, len(paidCreateTools))
	for name := range paidCreateTools {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
