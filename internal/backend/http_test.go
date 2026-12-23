package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

func TestDialRequiresAddressOrHTTPURL(t *testing.T) {
	_, err := Dial(context.Background(), DialOptions{TokenSource: staticToken("sa")})
	require.Error(t, err)
	require.Contains(t, err.Error(), "httpURL")
}

func TestDialPrefersGRPCWhenAddressSet(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("HTTP gateway must not be used when grpc address is set")
	}))
	t.Cleanup(ts.Close)

	c, err := Dial(context.Background(), DialOptions{
		Address:     "127.0.0.1:1",
		HTTPURL:     ts.URL,
		TokenSource: staticToken("sa-jwt"),
		Timeout:     time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	_, ok := c.(*grpcClient)
	require.True(t, ok)
}

func TestDialHTTPIdentityAndList(t *testing.T) {
	var gotAuth, gotOrg, gotCookie string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotOrg = r.Header.Get("x-organization-id")
		gotCookie = r.Header.Get("Cookie")
		require.Equal(t, http.MethodGet, r.Method)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/organization":
			_, _ = io.WriteString(w, `{"organization":{"id":"org-1","name":"acme"}}`)
		case "/v1/organizations":
			_, _ = io.WriteString(w, `{"organizations":[{"id":"org-1","name":"acme"}]}`)
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer ts.Close()

	c, err := Dial(context.Background(), DialOptions{
		HTTPURL:        ts.URL,
		TokenSource:    staticToken("sa-jwt"),
		OrganizationID: "org-1",
		Timeout:        time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })

	ident, err := c.GetIdentity(context.Background())
	require.NoError(t, err)
	require.True(t, ident.IsService)
	require.Equal(t, "org-1", ident.OrgID)
	require.Equal(t, "acme", ident.Name)
	require.Equal(t, "Bearer sa-jwt", gotAuth)
	require.Equal(t, "org-1", gotOrg)
	require.Empty(t, gotCookie)

	orgs, err := c.ListOrganizations(context.Background())
	require.NoError(t, err)
	require.Equal(t, []OrganizationSummary{{ID: "org-1", Name: "acme"}}, orgs)
}

func TestHTTPGetIdentityUnpinnedDoesNotPickFirstOfMany(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/organizations", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"organizations":[{"id":"org-a","name":"alpha"},{"id":"org-b","name":"beta"}]}`)
	}))
	defer ts.Close()

	c, err := Dial(context.Background(), DialOptions{
		HTTPURL:     ts.URL,
		TokenSource: staticToken("sa-jwt"),
		Timeout:     time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })

	ident, err := c.GetIdentity(context.Background())
	require.NoError(t, err)
	require.True(t, ident.IsService)
	require.Empty(t, ident.OrgID)
	require.Empty(t, ident.Name)
}

func TestHTTPClientMapsForbidden(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"message":"no"}`)
	}))
	defer ts.Close()

	c, err := Dial(context.Background(), DialOptions{
		HTTPURL:     ts.URL,
		TokenSource: staticToken("sa-jwt"),
		Timeout:     time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })

	_, err = c.ListOrganizations(context.Background())
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok)
	require.Equal(t, codes.PermissionDenied, st.Code())
	te := toolerr.Map(err)
	require.Equal(t, toolerr.CodeForbidden, te.Code)
}

func TestHTTPClientDoesNotUseCallerAuthorization(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer sa-jwt", r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"organizations":[]}`)
	}))
	defer ts.Close()

	c, err := Dial(context.Background(), DialOptions{
		HTTPURL:     ts.URL,
		TokenSource: staticToken("sa-jwt"),
		Timeout:     time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })

	ctx := context.WithValue(context.Background(), struct{ k string }{"authorization"}, "Bearer user-stolen")
	_, err = c.ListOrganizations(ctx)
	require.NoError(t, err)
}

func TestParseGatewayURLRejectsUserinfo(t *testing.T) {
	_, err := parseGatewayURL("https://sa:secret@gateway.example")
	require.Error(t, err)
	require.Contains(t, err.Error(), "userinfo")
}

func TestHTTPClientMapsGatewayFailedPrecondition(t *testing.T) {
	const msg = "Insufficient prepaid credits. Minimum balance of $10.00 required to provision resources."
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"code":9,"message":"`+msg+`","details":[]}`)
	}))
	defer ts.Close()

	c, err := Dial(context.Background(), DialOptions{
		HTTPURL:     ts.URL,
		TokenSource: staticToken("sa-jwt"),
		Timeout:     time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })

	_, err = c.ListOrganizations(context.Background())
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok)
	require.Equal(t, codes.FailedPrecondition, st.Code())
	require.Equal(t, msg, st.Message())
	te := toolerr.Map(err)
	require.Equal(t, toolerr.CodeFailedPrecondition, te.Code)
	require.Equal(t, msg, te.Message)
}

func TestHTTPClientMapsBareBadRequestAsInvalid(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"message":"no"}`)
	}))
	defer ts.Close()

	c, err := Dial(context.Background(), DialOptions{
		HTTPURL:     ts.URL,
		TokenSource: staticToken("sa-jwt"),
		Timeout:     time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })

	_, err = c.ListOrganizations(context.Background())
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok)
	require.Equal(t, codes.InvalidArgument, st.Code())
	te := toolerr.Map(err)
	require.Equal(t, toolerr.CodeInvalid, te.Code)
	require.Equal(t, "invalid argument", te.Message)
}

func TestParseGatewayStatus(t *testing.T) {
	code, msg, ok := parseGatewayStatus([]byte(`{"code":"FAILED_PRECONDITION","message":"wallet frozen","details":[]}`))
	require.True(t, ok)
	require.Equal(t, codes.FailedPrecondition, code)
	require.Equal(t, "wallet frozen", msg)

	_, _, ok = parseGatewayStatus([]byte(`{"code":400,"message":"no"}`))
	require.False(t, ok)
}

func TestMapHTTPStatus(t *testing.T) {
	require.NoError(t, mapHTTPStatus(200))
	st, _ := status.FromError(mapHTTPStatus(401))
	require.Equal(t, codes.Unauthenticated, st.Code())
	st, _ = status.FromError(mapHTTPStatus(404))
	require.Equal(t, codes.NotFound, st.Code())
}

func TestHTTPClientHealthCheckServing(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/healthz", r.URL.Path)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "SERVING"})
	}))
	defer ts.Close()

	c, err := Dial(context.Background(), DialOptions{
		HTTPURL:     ts.URL,
		TokenSource: staticToken("sa-jwt"),
		Timeout:     time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	require.NoError(t, c.HealthCheck(context.Background()))
}

func TestHTTPGetOrganizationUnpinnedOmitsToolOrgHeader(t *testing.T) {
	const toolOrg = "11111111-1111-1111-1111-111111111111"
	var gotOrg string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/organization", r.URL.Path)
		gotOrg = r.Header.Get("x-organization-id")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"organization":{"id":"`+toolOrg+`","name":"other"}}`)
	}))
	defer ts.Close()

	c, err := Dial(context.Background(), DialOptions{
		HTTPURL:     ts.URL,
		TokenSource: staticToken("sa-jwt"),
		Timeout:     time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })

	_, err = c.GetOrganization(context.Background(), toolOrg)
	require.NoError(t, err)
	require.Empty(t, gotOrg)
	require.NotEqual(t, toolOrg, gotOrg)
}

func TestHTTPGetOrganizationPinnedUsesPinNotToolID(t *testing.T) {
	const pin = "11111111-1111-4111-8111-111111111111"
	const other = "11111111-1111-1111-1111-111111111111"
	var gotOrg string
	var hit bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		gotOrg = r.Header.Get("x-organization-id")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"organization":{"id":"`+pin+`","name":"pinned"}}`)
	}))
	defer ts.Close()

	c, err := Dial(context.Background(), DialOptions{
		HTTPURL:        ts.URL,
		TokenSource:    staticToken("sa-jwt"),
		OrganizationID: pin,
		Timeout:        time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })

	_, err = c.GetOrganization(context.Background(), other)
	require.Error(t, err)
	require.False(t, hit)
	require.Empty(t, gotOrg)

	got, err := c.GetOrganization(context.Background(), pin)
	require.NoError(t, err)
	require.Equal(t, pin, got.ID)
	require.Equal(t, pin, gotOrg)
}

func TestHTTPListOrganizationsPaginates(t *testing.T) {
	var pages []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/organizations", r.URL.Path)
		require.Equal(t, "100", r.URL.Query().Get("pageSize"))
		page := r.URL.Query().Get("page")
		pages = append(pages, page)
		w.Header().Set("Content-Type", "application/json")
		if page == "" || page == "0" {
			orgs := make([]map[string]string, 100)
			for i := range orgs {
				orgs[i] = map[string]string{"id": fmt.Sprintf("org-%03d", i), "name": "n"}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"organizations": orgs,
				"totalCount":    101,
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"organizations": []map[string]string{{"id": "org-100", "name": "n"}},
			"totalCount":    101,
		})
	}))
	defer ts.Close()

	c, err := Dial(context.Background(), DialOptions{
		HTTPURL:     ts.URL,
		TokenSource: staticToken("sa-jwt"),
		Timeout:     time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })

	orgs, err := c.ListOrganizations(context.Background())
	require.NoError(t, err)
	require.Equal(t, []string{"0", "1"}, pages)
	require.Len(t, orgs, 101)
	require.Equal(t, "org-000", orgs[0].ID)
	require.Equal(t, "org-100", orgs[100].ID)
}

func TestHTTPListVirtualMachinesPaginates(t *testing.T) {
	var pages []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/virtual-machines", r.URL.Path)
		require.Equal(t, "100", r.URL.Query().Get("pageSize"))
		page := r.URL.Query().Get("page")
		pages = append(pages, page)
		w.Header().Set("Content-Type", "application/json")
		if page == "" || page == "0" {
			vms := make([]map[string]string, 100)
			for i := range vms {
				vms[i] = map[string]string{"id": fmt.Sprintf("vm-%03d", i), "hostname": "h"}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"virtualMachines": vms,
				"totalCount":      101,
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"virtualMachines": []map[string]string{{"id": "vm-100", "hostname": "h"}},
			"totalCount":      101,
		})
	}))
	defer ts.Close()

	c, err := Dial(context.Background(), DialOptions{
		HTTPURL:     ts.URL,
		TokenSource: staticToken("sa-jwt"),
		Timeout:     time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })

	vms, err := c.ListVirtualMachines(context.Background())
	require.NoError(t, err)
	require.Equal(t, []string{"0", "1"}, pages)
	require.Len(t, vms, 101)
	require.Equal(t, "vm-000", vms[0].ID)
	require.Equal(t, "vm-100", vms[100].ID)
}

func TestHTTPListPrefixesSendsNetworkFilter(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/ipam/prefixes", r.URL.Path)
		require.Equal(t, "11111111-1111-4111-8111-111111111111", r.URL.Query().Get("filterNetworkId"))
		w.Header().Set("Content-Type", "application/json")
		b, err := protojson.Marshal(&protov1.ListPrefixesResponse{
			Prefixes: []*protov1.Prefix{{
				Id:        "22222222-2222-4222-8222-222222222222",
				Cidr:      "192.0.2.0/24",
				NetworkId: "11111111-1111-4111-8111-111111111111",
			}},
			Total: 1,
		})
		require.NoError(t, err)
		_, _ = w.Write(b)
	}))
	defer ts.Close()

	c, err := Dial(context.Background(), DialOptions{
		HTTPURL:     ts.URL,
		TokenSource: staticToken("sa-jwt"),
		Timeout:     time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })

	prefixes, err := c.ListPrefixes(context.Background(), "11111111-1111-4111-8111-111111111111")
	require.NoError(t, err)
	require.Equal(t, "22222222-2222-4222-8222-222222222222", prefixes[0].ID)
}

func TestHTTPListTemplatePlansAndCreatePlanOmitsPrices(t *testing.T) {
	var created protov1.CreatePlanRequest
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/plans":
			require.Equal(t, "true", r.URL.Query().Get("isTemplate"))
			b, err := protojson.Marshal(&protov1.ListPlansResponse{
				Plans:      []*protov1.Plan{{Id: "11111111-1111-1111-1111-111111111111", Name: "Shared", Code: "SC-GC", Currency: "EUR"}},
				TotalCount: 1,
			})
			require.NoError(t, err)
			_, _ = w.Write(b)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/plans":
			body, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			require.NoError(t, protojson.Unmarshal(body, &created))
			require.NotContains(t, string(body), "planPrices")
			require.NotContains(t, string(body), "cpuLimit")
			_, _ = w.Write([]byte(`{"success":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	c, err := Dial(context.Background(), DialOptions{HTTPURL: ts.URL, TokenSource: staticToken("sa-jwt"), Timeout: time.Second})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })

	plans, err := c.ListTemplatePlans(context.Background())
	require.NoError(t, err)
	require.Equal(t, "SC-GC", plans[0].Code)
	out, err := c.CreatePlan(context.Background(), CreatePlanParams{
		TemplatePlanID: plans[0].ID, RegionID: "22222222-2222-2222-2222-222222222222",
		NodeIDs: []string{"33333333-3333-3333-3333-333333333333"}, Currency: "EUR",
	})
	require.NoError(t, err)
	require.True(t, out.Success)
	require.Equal(t, "EUR", created.GetCurrency())
	require.Empty(t, created.GetPlanPrices())
}

func TestCollectPaged(t *testing.T) {
	t.Run("stops on short page", func(t *testing.T) {
		got, err := collectPaged(2, func(page int32) ([]int, int32, error) {
			switch page {
			case 0:
				return []int{1, 2}, 3, nil
			case 1:
				return []int{3}, 3, nil
			default:
				t.Fatalf("unexpected page %d", page)
				return nil, 0, nil
			}
		})
		require.NoError(t, err)
		require.Equal(t, []int{1, 2, 3}, got)
	})

	t.Run("stops when total reached", func(t *testing.T) {
		got, err := collectPaged(2, func(page int32) ([]int, int32, error) {
			return []int{int(page*2 + 1), int(page*2 + 2)}, 2, nil
		})
		require.NoError(t, err)
		require.Equal(t, []int{1, 2}, got)
	})

	t.Run("errors at page cap", func(t *testing.T) {
		_, err := collectPaged(1, func(page int32) ([]int, int32, error) {
			return []int{int(page)}, 0, nil
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), strconv.Itoa(int(maxListPages)))
	})
}

func TestHTTPCreateReturnsCreatedIDs(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/virtual-machines":
			_, _ = io.WriteString(w, `{"success":true,"virtualMachine":{"id":"vm-1"}}`)
		case "/v1/virtual-machines/vm-1/snapshots":
			_, _ = io.WriteString(w, `{"success":true,"snapshot":{"id":"snap-1"}}`)
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer ts.Close()

	c, err := Dial(context.Background(), DialOptions{HTTPURL: ts.URL, TokenSource: staticToken("sa-jwt"), Timeout: time.Second})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })

	vm, err := c.CreateVirtualMachine(context.Background(), CreateVirtualMachineParams{
		Hostname: "web-1", PlanID: "p", RegionID: "r", Distro: "DISTRO_UBUNTU_24_04", IdempotencyKey: "k",
	})
	require.NoError(t, err)
	require.Equal(t, &WriteResult{Success: true, ID: "vm-1"}, vm)

	snap, err := c.CreateSnapshot(context.Background(), "vm-1", "nightly")
	require.NoError(t, err)
	require.Equal(t, &WriteResult{Success: true, ID: "snap-1"}, snap)
}
