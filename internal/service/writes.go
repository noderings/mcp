package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

const (
	ticketTitleMin   = 10
	ticketTitleMax   = 255
	ticketMessageMin = 10
	ticketMessageMax = 16384
)

func validateRequired(name, value string) error {
	if strings.TrimSpace(value) == "" {
		return toolerr.New(toolerr.CodeInvalid, fmt.Sprintf("%s is required", name), "provide a non-empty value")
	}
	return nil
}

func validateRuneRange(name, value string, min, max int) error { //nolint:revive // redefines-builtin-id: min and max are the parameters' natural names; the builtins are not used here
	value = strings.TrimSpace(value)
	n := utf8.RuneCountInString(value)
	if n < min || n > max {
		return toolerr.New(toolerr.CodeInvalid,
			fmt.Sprintf("%s must be between %d and %d characters", name, min, max),
			"")
	}
	return nil
}

func (s *Service) CreateVirtualMachine(ctx context.Context, in backend.CreateVirtualMachineParams) (*backend.WriteResult, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateRequired("hostname", in.Hostname); err != nil {
		return nil, err
	}
	if err := validateUUID("plan_id", in.PlanID); err != nil {
		return nil, err
	}
	if err := validateUUID("region_id", in.RegionID); err != nil {
		return nil, err
	}
	distro, ok := backend.CanonicalDistro(in.Distro)
	if !ok {
		return nil, toolerr.New(toolerr.CodeInvalid, "distro is invalid", "use a distro value from list_distros, e.g. DISTRO_UBUNTU_24_04")
	}
	if len(in.SSHKeyIDs) == 0 {
		return nil, toolerr.New(toolerr.CodeInvalid, "ssh_key_ids is required", "provide at least one SSH key UUID; passwords are not accepted")
	}
	keys := make([]string, 0, len(in.SSHKeyIDs))
	seenKeys := make(map[string]struct{}, len(in.SSHKeyIDs))
	for _, id := range in.SSHKeyIDs {
		if err := validateUUID("ssh_key_ids", id); err != nil {
			return nil, err
		}
		id = strings.TrimSpace(id)
		if _, dup := seenKeys[id]; dup {
			continue
		}
		seenKeys[id] = struct{}{}
		keys = append(keys, id)
	}
	providedKey := strings.TrimSpace(in.IdempotencyKey)
	if providedKey != "" {
		if err := validateUUID("idempotency_key", providedKey); err != nil {
			return nil, err
		}
	}
	if err := s.requirePlanRegion(ctx, in.PlanID, in.RegionID); err != nil {
		return nil, err
	}
	if err := s.requireSSHKeys(ctx, keys); err != nil {
		return nil, err
	}
	hostname := strings.TrimSpace(in.Hostname)
	planID := strings.TrimSpace(in.PlanID)
	regionID := strings.TrimSpace(in.RegionID)
	subject, org := s.createVMScope(ctx)
	idempotencyKey := s.createVMs.resolve(
		createVMIntentFingerprint(subject, org, hostname, planID, regionID, distro, keys),
		providedKey,
	)
	out, err := s.client.CreateVirtualMachine(s.withTimeout(ctx), backend.CreateVirtualMachineParams{
		Hostname:       hostname,
		PlanID:         planID,
		RegionID:       regionID,
		Distro:         distro,
		SSHKeyIDs:      keys,
		IdempotencyKey: idempotencyKey,
	})
	return out, mapErr(err)
}

func (s *Service) UpdateVirtualMachinePower(ctx context.Context, id, action string) (*backend.VMSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("id", id); err != nil {
		return nil, err
	}
	canonical, ok := backend.CanonicalPowerAction(action)
	if !ok {
		return nil, toolerr.New(toolerr.CodeInvalid, "action is invalid", "use start, stop, or reboot")
	}
	if err := s.requireVM(ctx, id); err != nil {
		return nil, err
	}
	out, err := s.client.UpdateVirtualMachinePower(s.withTimeout(ctx), strings.TrimSpace(id), canonical)
	return out, mapErr(err)
}

func (s *Service) DeleteVirtualMachine(ctx context.Context, id string) (*backend.WriteResult, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("id", id); err != nil {
		return nil, err
	}
	id = strings.TrimSpace(id)
	if err := s.requireVM(ctx, id); err != nil {
		return nil, err
	}
	out, err := s.client.DeleteVirtualMachine(s.withTimeout(ctx), id)
	if err != nil {
		return nil, mapErr(err)
	}
	if out == nil || !out.Success {
		return nil, toolerr.New(toolerr.CodeBackend, "virtual machine was not deleted", "")
	}
	return out, nil
}

func (s *Service) CreateSnapshot(ctx context.Context, vmID, description string) (*backend.WriteResult, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("vm_id", vmID); err != nil {
		return nil, err
	}
	vm, err := s.lookupVM(ctx, vmID)
	if err != nil {
		return nil, err
	}
	if err := requireCapability(vm, backend.CapabilitySnapshots, "Snapshots"); err != nil {
		return nil, err
	}
	out, err := s.client.CreateSnapshot(s.withTimeout(ctx), strings.TrimSpace(vmID), strings.TrimSpace(description))
	return out, mapErr(err)
}

func (s *Service) CreateDNSZone(ctx context.Context, name string) (*backend.DNSZoneSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	apex, ok := backend.CanonicalDNSZoneName(name)
	if !ok {
		return nil, toolerr.New(toolerr.CodeInvalid, "name is invalid", "use a fully qualified domain such as example.com")
	}
	out, err := s.client.CreateDNSZone(s.withTimeout(ctx), apex)
	if err != nil {
		return nil, toolerr.MapKeepingInvalidMessage(err)
	}
	return out, nil
}

func (s *Service) CreateDNSRecord(ctx context.Context, in backend.CreateDNSRecordParams) (*backend.DNSRecordSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("zone_id", in.ZoneID); err != nil {
		return nil, err
	}
	if err := validateRequired("name", in.Name); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	if !backend.ValidDNSRdata("CNAME", name) {
		return nil, toolerr.New(toolerr.CodeInvalid, "name is invalid", "use '@', a relative label, or a DNS hostname")
	}
	recordType, ok := backend.CanonicalDNSRecordType(in.Type)
	if !ok {
		return nil, toolerr.New(toolerr.CodeInvalid, "type is invalid", "use A, AAAA, CNAME, MX, or TXT")
	}
	if err := validateRequired("content", in.Content); err != nil {
		return nil, err
	}
	content := strings.TrimSpace(in.Content)
	if !backend.ValidDNSRdata(recordType, content) {
		return nil, toolerr.New(toolerr.CodeInvalid, "content is invalid for type", "use IPv4 for A, IPv6 for AAAA, a hostname for CNAME, 'priority hostname' for MX, or TXT ≤ 255 bytes")
	}
	if in.TTL < 0 || in.TTL > int64(math.MaxUint32) {
		return nil, toolerr.New(toolerr.CodeInvalid, "ttl is invalid", "use a TTL between 0 and 4294967295")
	}
	zoneID := strings.TrimSpace(in.ZoneID)
	if err := s.requireDNSZone(ctx, zoneID); err != nil {
		return nil, err
	}
	if !in.AllowOverwrite {
		existing, err := s.client.ListDNSRecords(s.withTimeout(ctx), zoneID)
		if err != nil {
			return nil, mapErr(err)
		}
		for _, rec := range existing {
			if strings.EqualFold(rec.Name, name) && strings.EqualFold(rec.Type, recordType) {
				return nil, toolerr.New(toolerr.CodeInvalid, "record already exists", "set allow_overwrite true to upsert")
			}
		}
	}
	out, err := s.client.CreateDNSRecord(s.withTimeout(ctx), backend.CreateDNSRecordParams{
		ZoneID:         zoneID,
		Name:           name,
		Type:           recordType,
		Content:        content,
		TTL:            in.TTL,
		AllowOverwrite: in.AllowOverwrite,
	})
	return out, mapErr(err)
}

func (s *Service) CreateTicket(ctx context.Context, title, message string) (*backend.TicketSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateRuneRange("title", title, ticketTitleMin, ticketTitleMax); err != nil {
		return nil, err
	}
	if err := validateRuneRange("message", message, ticketMessageMin, ticketMessageMax); err != nil {
		return nil, err
	}
	out, err := s.client.CreateTicket(s.withTimeout(ctx), strings.TrimSpace(title), strings.TrimSpace(message))
	return out, mapErr(err)
}
