package api_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/CentreonLabs/lazyobs/internal/api"
)

func TestListDashboards(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/orgs/my-org_1/dashboards" || r.URL.Query().Get("page") != "1" {
			t.Errorf("unexpected %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		_, _ = w.Write(fixture(t, "dashboards.json"))
	})
	ds, err := c.ListDashboards(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 2 || ds[0].Name != "Web shop" || ds[0].Parent == nil || ds[0].Parent.Name != "Production" || ds[1].Parent != nil {
		t.Fatalf("dashboards = %+v", ds)
	}
	if s, ok := api.PeriodSeconds(ds[0].Period); !ok || s != 3600 {
		t.Errorf("period = %d %v", s, ok)
	}
	if s, ok := api.PeriodSeconds(ds[1].Period); !ok || s != 86400 {
		t.Errorf("string period = %d %v", s, ok)
	}
	if _, ok := api.PeriodSeconds(json.RawMessage(`{"start":"2026-01-01T00:00:00Z","end":"2026-01-02T00:00:00Z"}`)); ok {
		t.Error("absolute periods have no length in seconds")
	}
}

func TestGetDashboard(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/orgs/my-org_1/dashboards/dash-web" {
			t.Errorf("unexpected %s", r.URL.Path)
		}
		_, _ = w.Write(fixture(t, "dashboard.json"))
	})
	d, err := c.GetDashboard(context.Background(), "dash-web")
	if err != nil {
		t.Fatal(err)
	}
	ws := d.Content.Widgets
	if d.Name != "Web shop" || len(ws) != 3 {
		t.Fatalf("dashboard = %+v", d)
	}
	g := ws[1]
	if g.Width != 12 || g.StartX != 12 || g.Options.Common.WidgetType != "metrics-graph" || g.Options.Common.Title != "Payment requests" {
		t.Errorf("graph = %+v", g)
	}
	var qs []api.WidgetQuery
	if err := json.Unmarshal(g.Options.Queries, &qs); err != nil || len(qs) != 2 {
		t.Fatalf("queries = %v %+v", err, qs)
	}
	if o := qs[0].Datasource.Options; qs[0].Datasource.ID != "centreon-log" || o.Op != "count-doc" || o.GroupBy == nil || *o.GroupBy != "severity_text" || o.Field != nil {
		t.Errorf("query = %+v", qs[0])
	}
}

func TestQueryMetrics(t *testing.T) {
	start := time.Date(2026, 12, 1, 14, 0, 0, 0, time.FixedZone("CET", 3600))
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || r.URL.Path != "/v1/orgs/my-org_1/datasources/centreon-log/query/metrics" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		for _, want := range []string{`"version":"1"`, `"op":"count-doc"`, `"group_by":"severity_text"`, `"start":"2026-12-01T13:00:00Z"`, `"interval":300`} {
			if !strings.Contains(string(body), want) {
				t.Errorf("body misses %s: %s", want, body)
			}
		}
		if strings.Contains(string(body), `"field"`) {
			t.Errorf("count-doc has no field: %s", body)
		}
		_, _ = io.WriteString(w, `{"curves":[{"metric":"count","times":[1796133600000],"data":[25.0],"attributes":[["severity_text","INFO"]]}]}`)
	})
	curves, err := c.QueryMetrics(context.Background(), "centreon-log", api.MetricsRequest{
		Op: "count-doc", Query: "*", GroupBy: "severity_text",
		Period: api.AlertPeriod{Start: start, End: start.Add(time.Hour)}, IntervalSeconds: 300,
	})
	if err != nil || len(curves) != 1 || curves[0].Data[0] != 25 || string(curves[0].Attributes) != `[["severity_text","INFO"]]` {
		t.Fatalf("curves = %+v, err = %v", curves, err)
	}
	if _, err := c.QueryMetrics(context.Background(), "../alerts", api.MetricsRequest{}); err == nil {
		t.Error("datasource IDs must be checked")
	}
}
