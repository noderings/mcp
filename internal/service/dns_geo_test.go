package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

const geoZoneID = "55555555-5555-5555-5555-555555555555"

func geoFake() *backend.Fake {
	return &backend.Fake{
		Zones: []backend.DNSZoneSummary{{ID: geoZoneID, Name: "example.com"}},
		GeoLocations: []backend.DNSGeoLocation{
			{Code: "EU", Name: "Europe", Kind: "continent", Continent: "EU"},
			{Code: "DE", Name: "Germany", Kind: "country", Parent: "EU", Continent: "EU"},
			{Code: "US", Name: "United States", Kind: "country", Parent: "NA", Continent: "NA"},
			{Code: "US-CA", Name: "California", Kind: "region", Parent: "US", Continent: "NA"},
		},
	}
}

func validGeo() backend.UpsertDNSGeoRecordParams {
	return backend.UpsertDNSGeoRecordParams{
		ZoneID: geoZoneID,
		Record: backend.DNSGeoRecord{
			Name:          "www",
			Type:          "a",
			DefaultTarget: "203.0.113.1",
			Continents:    map[string]string{"eu": "203.0.113.2"},
			Countries:     map[string]string{"de": " 203.0.113.3 "},
			Regions:       map[string]string{"us-ca": "203.0.113.4"},
		},
	}
}

func TestUpsertDNSGeoRecordNormalizes(t *testing.T) {
	fake := geoFake()
	svc := New(fake)
	out, err := svc.UpsertDNSGeoRecord(testCtx(), validGeo())
	require.NoError(t, err)
	require.Equal(t, int64(60), out.TTL)
	got := fake.LastUpsertDNSGeoRecord.Record
	require.Equal(t, "A", got.Type)
	require.Equal(t, map[string]string{"EU": "203.0.113.2"}, got.Continents)
	require.Equal(t, map[string]string{"DE": "203.0.113.3"}, got.Countries)
	require.Equal(t, map[string]string{"US-CA": "203.0.113.4"}, got.Regions)
}

func TestUpsertDNSGeoRecordRequiresAllowOverwrite(t *testing.T) {
	fake := geoFake()
	fake.GeoRecords = []backend.DNSGeoRecord{{Name: "www", Type: "A", DefaultTarget: "203.0.113.9"}}
	svc := New(fake)

	in := validGeo()
	in.Record.Name = "WWW.example.com."
	_, err := svc.UpsertDNSGeoRecord(testCtx(), in)
	_ = requireToolErr(t, err, toolerr.CodeInvalid)
	require.Equal(t, 0, fake.UpsertDNSGeoRecordCalls)

	in.AllowOverwrite = true
	_, err = svc.UpsertDNSGeoRecord(testCtx(), in)
	require.NoError(t, err)
	require.Equal(t, 1, fake.UpsertDNSGeoRecordCalls)
}

func TestUpsertDNSGeoRecordValidation(t *testing.T) {
	cases := map[string]func(*backend.UpsertDNSGeoRecordParams){
		"bad zone":     func(p *backend.UpsertDNSGeoRecordParams) { p.ZoneID = "nope" },
		"txt type":     func(p *backend.UpsertDNSGeoRecordParams) { p.Record.Type = "TXT" },
		"ttl too high": func(p *backend.UpsertDNSGeoRecordParams) { p.Record.TTL = 300 },
		"ttl too low":  func(p *backend.UpsertDNSGeoRecordParams) { p.Record.TTL = 10 },
		"no default":   func(p *backend.UpsertDNSGeoRecordParams) { p.Record.DefaultTarget = "" },
		"v6 default":   func(p *backend.UpsertDNSGeoRecordParams) { p.Record.DefaultTarget = "2001:db8::1" },
		"bad continent": func(p *backend.UpsertDNSGeoRecordParams) {
			p.Record.Continents = map[string]string{"XX": "203.0.113.2"}
		},
		"bad country": func(p *backend.UpsertDNSGeoRecordParams) {
			p.Record.Countries = map[string]string{"DEU": "203.0.113.2"}
		},
		"bad region": func(p *backend.UpsertDNSGeoRecordParams) {
			p.Record.Regions = map[string]string{"California": "203.0.113.2"}
		},
		"bad target": func(p *backend.UpsertDNSGeoRecordParams) { p.Record.Countries = map[string]string{"DE": "not-an-ip"} },
		"duplicate code": func(p *backend.UpsertDNSGeoRecordParams) {
			p.Record.Countries = map[string]string{"DE": "203.0.113.2", "de": "203.0.113.3"}
		},
		"bad name": func(p *backend.UpsertDNSGeoRecordParams) { p.Record.Name = "bad name" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			fake := geoFake()
			in := validGeo()
			mutate(&in)
			_, err := New(fake).UpsertDNSGeoRecord(testCtx(), in)
			_ = requireToolErr(t, err, toolerr.CodeInvalid)
			require.Equal(t, 0, fake.UpsertDNSGeoRecordCalls)
		})
	}
}

func TestUpsertDNSGeoRecordUnknownZone(t *testing.T) {
	fake := geoFake()
	in := validGeo()
	in.ZoneID = "66666666-6666-6666-6666-666666666666"
	_, err := New(fake).UpsertDNSGeoRecord(testCtx(), in)
	_ = requireToolErr(t, err, toolerr.CodeNotFound)
	require.Equal(t, 0, fake.UpsertDNSGeoRecordCalls)
}

func TestUpsertDNSGeoRecordKeepsBackendInvalidMessage(t *testing.T) {
	// SRV/NAPTR targets are validated by the backend; its reason must reach the caller.
	in := validGeo()
	in.Record.Type = "SRV"
	in.Record.DefaultTarget = "garbage"
	in.Record.Continents, in.Record.Countries, in.Record.Regions = nil, nil, nil
	_, err := New(&errOnUpsert{Fake: geoFake()}).UpsertDNSGeoRecord(testCtx(), in)
	te := requireToolErr(t, err, toolerr.CodeInvalid)
	require.Contains(t, te.Message, "default target")
}

type errOnUpsert struct{ *backend.Fake }

func (e *errOnUpsert) UpsertDNSGeoRecord(ctx context.Context, in backend.UpsertDNSGeoRecordParams) (*backend.DNSGeoRecord, error) {
	return nil, status.Error(codes.InvalidArgument, "default target: invalid SRV rdata")
}

func TestDeleteAndCheckDNSGeoRecord(t *testing.T) {
	fake := geoFake()
	svc := New(fake)
	_, err := svc.UpsertDNSGeoRecord(testCtx(), validGeo())
	require.NoError(t, err)

	res, err := svc.CheckDNSGeoRecord(testCtx(), backend.CheckDNSGeoRecordParams{ZoneID: geoZoneID, Name: "www", Type: "A", Country: "de"})
	require.NoError(t, err)
	require.Equal(t, "203.0.113.3", res.Target)
	require.Equal(t, "country", res.MatchedBy)

	_, err = svc.CheckDNSGeoRecord(testCtx(), backend.CheckDNSGeoRecordParams{ZoneID: geoZoneID, Name: "www", Type: "A"})
	_ = requireToolErr(t, err, toolerr.CodeInvalid)
	_, err = svc.CheckDNSGeoRecord(testCtx(), backend.CheckDNSGeoRecordParams{ZoneID: geoZoneID, Name: "www", Type: "A", Continent: "XX"})
	_ = requireToolErr(t, err, toolerr.CodeInvalid)

	recs, err := svc.ListDNSGeoRecords(testCtx(), geoZoneID)
	require.NoError(t, err)
	require.Len(t, recs, 1)

	out, err := svc.DeleteDNSGeoRecord(testCtx(), geoZoneID, "www", "a")
	require.NoError(t, err)
	require.True(t, out.Success)
	recs, err = svc.ListDNSGeoRecords(testCtx(), geoZoneID)
	require.NoError(t, err)
	require.Empty(t, recs)

	_, err = svc.DeleteDNSGeoRecord(testCtx(), geoZoneID, "www", "a")
	_ = requireToolErr(t, err, toolerr.CodeNotFound)
}

func TestListDNSGeoLocationsFilters(t *testing.T) {
	svc := New(geoFake())
	all, err := svc.ListDNSGeoLocations(testCtx(), "", "", "")
	require.NoError(t, err)
	require.Len(t, all, 4)

	us, err := svc.ListDNSGeoLocations(testCtx(), "region", "us", "")
	require.NoError(t, err)
	require.Len(t, us, 1)
	require.Equal(t, "US-CA", us[0].Code)

	eu, err := svc.ListDNSGeoLocations(testCtx(), "", "EU", "")
	require.NoError(t, err)
	require.Len(t, eu, 2)

	q, err := svc.ListDNSGeoLocations(testCtx(), "", "", "germ")
	require.NoError(t, err)
	require.Len(t, q, 1)

	_, err = svc.ListDNSGeoLocations(testCtx(), "planet", "", "")
	_ = requireToolErr(t, err, toolerr.CodeInvalid)
}

func TestRelativeGeoName(t *testing.T) {
	for in, want := range map[string]string{
		"@": "@", "example.com": "@", "EXAMPLE.com.": "@",
		"www": "www", "www.example.com": "www", "a.b.example.com.": "a.b",
	} {
		require.Equal(t, want, relativeGeoName("example.com", in), in)
	}
}

func TestUpsertDNSGeoRecordAcceptsSRVServiceLabels(t *testing.T) {
	fake := geoFake()
	in := validGeo()
	in.Record.Name = "_sip._tcp"
	in.Record.Type = "SRV"
	in.Record.DefaultTarget = "10 5 5060 sip.example.com."
	in.Record.Continents, in.Record.Countries, in.Record.Regions = nil, nil, nil
	_, err := New(fake).UpsertDNSGeoRecord(testCtx(), in)
	require.NoError(t, err)
	require.Equal(t, "_sip._tcp", fake.LastUpsertDNSGeoRecord.Record.Name)
}
