package cim

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CentreonLabs/lazyobs/internal/secret"
)

const testToken = "cim-test-token"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newTestClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, secret.New(testToken), Options{HTTP: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestResources(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/centreon/api/latest/monitoring/resources" || r.Header.Get("X-AUTH-TOKEN") != testToken ||
			q.Get("states") != `["unhandled_problems"]` || q.Get("types") != `["host","service"]` || q.Get("limit") != "100" {
			t.Errorf("unexpected %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		_, _ = w.Write(fixture(t, "resources.json"))
	})
	rs, meta, err := c.Resources(context.Background(), ResourceQuery{
		Types: []string{"host", "service"}, States: []string{"unhandled_problems"}, Limit: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 8 || meta.Total != 8 {
		t.Fatalf("%d resources, meta %+v", len(rs), meta)
	}
	host := rs[0]
	if host.Type != "host" || host.Name != "lazyobs-unreachable" || host.Status.Name != "DOWN" || host.Status.SeverityCode != 1 ||
		host.Parent != nil || !host.Acked || host.LastStatusChange == nil || host.Links.Endpoints.PerformanceGraph != nil {
		t.Errorf("host = %+v", host)
	}
	var cpu Resource
	for _, r := range rs {
		if r.Name == "CPU" {
			cpu = r
		}
	}
	if cpu.Type != "service" || cpu.Parent == nil || cpu.Parent.Name != "Centreon-Server" || cpu.Status.Name != "OK" ||
		cpu.LastCheck == "" || cpu.Links.Endpoints.PerformanceGraph == nil {
		t.Errorf("cpu = %+v", cpu)
	}
}

func TestDetails(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/centreon/api/latest/monitoring/resources/hosts/14/services/29":
			_, _ = w.Write(fixture(t, "service.json"))
		case "/centreon/api/latest/monitoring/resources/hosts/15":
			_, _ = w.Write(fixture(t, "host.json"))
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	})
	s, err := c.ServiceDetails(context.Background(), 14, 29)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.PerformanceData, "total_cpu_avg") || s.LastCheckTime == nil || s.NextCheck == nil ||
		!strings.Contains(s.CommandLine, "centreon_linux_snmp.pl") || s.Name != "CPU" {
		t.Errorf("service = %+v", s)
	}
	h, err := c.HostDetails(context.Background(), 15)
	if err != nil {
		t.Fatal(err)
	}
	if h.Acknowledgement == nil || h.Acknowledgement.Author != "admin" || !h.Acknowledgement.Sticky || h.Status.Name != "DOWN" {
		t.Errorf("host = %+v (ack %+v)", h, h.Acknowledgement)
	}
}

func TestErrorsAndURL(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":401,"message":"Invalid credentials."}`))
	})
	_, _, err := c.Resources(context.Background(), ResourceQuery{})
	if err == nil || StatusCode(err) != 401 || !strings.Contains(err.Error(), "Invalid credentials.") ||
		!strings.Contains(err.Error(), "invalid, revoked or expired") || strings.Contains(err.Error(), testToken) {
		t.Errorf("err = %v", err)
	}
	for _, bad := range []string{"", "centreon.example.com", "ftp://x/centreon"} {
		if _, err := New(bad, secret.New(testToken), Options{}); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := New("https://x/centreon", secret.String{}, Options{}); err == nil {
		t.Error("a token is required")
	}
	// The web interface path is assumed when missing.
	c2, _ := New("https://centreon.example.com", secret.New(testToken), Options{})
	if c2.api.String() != "https://centreon.example.com/centreon/api/latest" {
		t.Errorf("api = %s", c2.api)
	}
	if _, err := New("https://x", secret.New(testToken), Options{CAFile: "/nope.pem"}); err == nil {
		t.Error("a missing ca-file must fail")
	}
}
