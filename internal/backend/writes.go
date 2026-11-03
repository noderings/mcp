package backend

import (
	"net"
	"strconv"
	"strings"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
	"golang.org/x/net/idna"
)

// CanonicalDistro returns the proto Distro enum name, or false if unknown/unspecified.
func CanonicalDistro(name string) (string, bool) {
	n := strings.ToUpper(strings.TrimSpace(name))
	v, ok := protov1.Distro_value[n]
	if !ok || protov1.Distro(v) == protov1.Distro_DISTRO_UNSPECIFIED {
		return "", false
	}
	return n, true
}

// CanonicalPowerAction returns start, stop, or reboot.
func CanonicalPowerAction(action string) (string, bool) {
	n := strings.ToLower(strings.TrimSpace(action))
	switch n {
	case "start", "stop", "reboot":
		return n, true
	default:
		return "", false
	}
}

// writableDNSRecordTypes are the only types MCP write tools may upsert.
// NS and other zone-delegation types are excluded.
var writableDNSRecordTypes = map[string]struct{}{
	"A": {}, "AAAA": {}, "CNAME": {}, "TXT": {}, "MX": {},
}

// CanonicalDNSRecordType returns the uppercase DNS type, or false if not allowed.
func CanonicalDNSRecordType(recordType string) (string, bool) {
	n := strings.ToUpper(strings.TrimSpace(recordType))
	if _, ok := writableDNSRecordTypes[n]; !ok {
		return "", false
	}
	return n, true
}

// CanonicalDNSZoneName normalizes an apex domain for CreateDnsZone.
// Stored form is lowercase ASCII (IDNA) without a trailing dot.
func CanonicalDNSZoneName(raw string) (string, bool) {
	s := strings.TrimSpace(strings.ToLower(raw))
	s = strings.TrimSuffix(s, ".")
	if s == "" || s == "@" {
		return "", false
	}
	if net.ParseIP(s) != nil {
		return "", false
	}
	if strings.ContainsAny(s, " /\\") || strings.Contains(s, "..") {
		return "", false
	}
	ascii, err := idna.Lookup.ToASCII(s)
	if err != nil {
		return "", false
	}
	if len(ascii) > 253 {
		return "", false
	}
	labels := strings.Split(ascii, ".")
	if len(labels) < 2 {
		return "", false
	}
	for _, label := range labels {
		if label == "" || len(label) > 63 {
			return "", false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return "", false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' {
				continue
			}
			return "", false
		}
	}
	return ascii, true
}

// ValidDNSRdata reports whether content matches the record type.
func ValidDNSRdata(recordType, content string) bool {
	content = strings.TrimSpace(content)
	if content == "" {
		return false
	}
	switch recordType {
	case "A":
		ip := net.ParseIP(content)
		return ip != nil && ip.To4() != nil
	case "AAAA":
		ip := net.ParseIP(content)
		return ip != nil && ip.To4() == nil
	case "CNAME":
		return validDNSName(content)
	case "TXT":
		return len(content) <= 255 && utf8Printable(content)
	case "MX":
		return validMXRdata(content)
	default:
		return false
	}
}

func validMXRdata(content string) bool {
	pri, host, ok := strings.Cut(content, " ")
	if !ok {
		return false
	}
	n, err := strconv.Atoi(strings.TrimSpace(pri))
	if err != nil || n < 0 || n > 65535 {
		return false
	}
	return validDNSName(strings.TrimSpace(host))
}

func validDNSName(name string) bool {
	name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
	if name == "@" {
		return true
	}
	if name == "" || len(name) > 253 {
		return false
	}
	for _, label := range strings.Split(name, ".") {
		if label == "*" {
			continue
		}
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' {
				continue
			}
			return false
		}
	}
	return true
}

func utf8Printable(s string) bool {
	for _, r := range s {
		if r < 32 && r != '\t' {
			return false
		}
	}
	return true
}
