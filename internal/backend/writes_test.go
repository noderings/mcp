package backend

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCanonicalDistro(t *testing.T) {
	got, ok := CanonicalDistro("distro_ubuntu_24_04")
	require.True(t, ok)
	require.Equal(t, "DISTRO_UBUNTU_24_04", got)

	_, ok = CanonicalDistro("DISTRO_UNSPECIFIED")
	require.False(t, ok)
	_, ok = CanonicalDistro("")
	require.False(t, ok)
	_, ok = CanonicalDistro("UBUNTU")
	require.False(t, ok)
}

func TestCanonicalPowerAction(t *testing.T) {
	got, ok := CanonicalPowerAction(" Reboot ")
	require.True(t, ok)
	require.Equal(t, "reboot", got)

	_, ok = CanonicalPowerAction("restart")
	require.False(t, ok)
	_, ok = CanonicalPowerAction("")
	require.False(t, ok)
}

func TestCanonicalDNSRecordType(t *testing.T) {
	got, ok := CanonicalDNSRecordType("aaaa")
	require.True(t, ok)
	require.Equal(t, "AAAA", got)

	_, ok = CanonicalDNSRecordType("FOO")
	require.False(t, ok)
	_, ok = CanonicalDNSRecordType("")
	require.False(t, ok)
	_, ok = CanonicalDNSRecordType("NS")
	require.False(t, ok)
}

func TestValidDNSRdata(t *testing.T) {
	require.True(t, ValidDNSRdata("A", "1.2.3.4"))
	require.False(t, ValidDNSRdata("A", "999.999.999.999"))
	require.True(t, ValidDNSRdata("AAAA", "2001:db8::1"))
	require.False(t, ValidDNSRdata("AAAA", "1.2.3.4"))
	require.True(t, ValidDNSRdata("CNAME", "www.example.com"))
	require.False(t, ValidDNSRdata("CNAME", "http://evil"))
	require.True(t, ValidDNSRdata("MX", "10 mail.example.com"))
	require.False(t, ValidDNSRdata("MX", "mail.example.com"))
	require.True(t, ValidDNSRdata("TXT", "v=spf1 -all"))
	require.False(t, ValidDNSRdata("TXT", strings.Repeat("x", 256)))
}

func TestCanonicalDNSZoneName(t *testing.T) {
	got, ok := CanonicalDNSZoneName(" Example.COM. ")
	require.True(t, ok)
	require.Equal(t, "example.com", got)

	_, ok = CanonicalDNSZoneName("")
	require.False(t, ok)
	_, ok = CanonicalDNSZoneName("@")
	require.False(t, ok)
	_, ok = CanonicalDNSZoneName("localhost")
	require.False(t, ok)
	_, ok = CanonicalDNSZoneName("1.2.3.4")
	require.False(t, ok)
	_, ok = CanonicalDNSZoneName("exa mple.com")
	require.False(t, ok)
	_, ok = CanonicalDNSZoneName("*.example.com")
	require.False(t, ok)
	_, ok = CanonicalDNSZoneName("-bad.example.com")
	require.False(t, ok)
	_, ok = CanonicalDNSZoneName("under_score.example.com")
	require.False(t, ok)
	_, ok = CanonicalDNSZoneName("a..example.com")
	require.False(t, ok)
	_, ok = CanonicalDNSZoneName(strings.Repeat("a", 64) + ".com")
	require.False(t, ok)
	_, ok = CanonicalDNSZoneName(strings.Repeat("a.", 127) + "com")
	require.False(t, ok)

	got, ok = CanonicalDNSZoneName("bücher.example")
	require.True(t, ok)
	require.Equal(t, "xn--bcher-kva.example", got)
}
