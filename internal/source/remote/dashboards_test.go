package remote_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/CentreonLabs/lazyobs/internal/api"
	"github.com/CentreonLabs/lazyobs/internal/obs/dashboards"
	"github.com/CentreonLabs/lazyobs/internal/source/remote"
)

type fakeDashboardsAPI struct {
	items []api.DashboardItem
	dash  api.Dashboard
	reqs  []api.MetricsRequest
	ds    string
}

func (f *fakeDashboardsAPI) ListDashboards(context.Context) ([]api.DashboardItem, error) {
	return f.items, nil
}

func (f *fakeDashboardsAPI) GetDashboard(context.Context, string) (api.Dashboard, error) {
	return f.dash, nil
}

func (f *fakeDashboardsAPI) QueryMetrics(_ context.Context, ds string, req api.MetricsRequest) ([]api.MetricsCurve, error) {
	f.ds = ds
	f.reqs = append(f.reqs, req)
	return []api.MetricsCurve{
		{Times: []int64{1796133600000, 1796133900000}, Data: []float64{3, 5}, Attributes: json.RawMessage(`[["severity_text","ERROR"]]`)},
		{Times: []int64{1796133600000}, Data: []float64{1}, Attributes: json.RawMessage(`[]`)},
	}, nil
}

func TestDashboardsListSortedByFolder(t *testing.T) {
	f := &fakeDashboardsAPI{items: []api.DashboardItem{
		{ID: "b", Name: "zeta ", Period: json.RawMessage(`600`)},
		{ID: "c", Name: "Alpha", Period: json.RawMessage(`{"start":"x","end":"y"}`), Parent: &api.DashboardDir{Name: "Prod"}},
		{ID: "a", Name: "beta", Period: json.RawMessage(`3600`)},
	}}
	ds, err := remote.NewDashboards(f).Dashboards(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 3 || ds[0].ID != "a" || ds[1].Name != "zeta" || ds[2].Folder != "Prod" {
		t.Fatalf("dashboards = %+v", ds)
	}
	if ds[1].Period != 10*time.Minute || ds[2].Period != time.Hour {
		t.Errorf("periods = %v %v", ds[1].Period, ds[2].Period)
	}
}

func TestDashboardWidgets(t *testing.T) {
	raw, err := os.ReadFile("../../api/testdata/dashboard.json")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeDashboardsAPI{}
	if err := json.Unmarshal(raw, &f.dash); err != nil {
		t.Fatal(err)
	}
	d, err := remote.NewDashboards(f).Dashboard(context.Background(), "dash-web")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Widgets) != 3 || d.Period != time.Hour {
		t.Fatalf("dashboard = %+v", d)
	}
	text, graph, list := d.Widgets[0], d.Widgets[1], d.Widgets[2]
	if want := "Web shop\nFront servers, production\n• payment\n• orders"; text.Type != dashboards.TypeText || text.Text != want {
		t.Errorf("text = %q", text.Text)
	}
	if graph.X != 12 || graph.W != 12 || !graph.Bars || len(graph.Queries) != 2 {
		t.Fatalf("graph = %+v", graph)
	}
	if q := graph.Queries[1]; q.Op != "avg" || q.Field != "attributes.duration_ms" || q.GroupBy != "" || q.Datasource != "centreon-log" {
		t.Errorf("query = %+v", q)
	}
	if list.Type != dashboards.TypeLogs || list.LogQuery != "service_name:web AND severity_text:ERROR" || list.W != 24 {
		t.Errorf("logs = %+v", list)
	}
}

func TestDashboardMetrics(t *testing.T) {
	f := &fakeDashboardsAPI{}
	from := time.Unix(1796133600, 0)
	series, err := remote.NewDashboards(f).Metrics(context.Background(),
		dashboards.Query{Name: "Requests", Op: "count-doc", Field: "ignored", Query: "*", GroupBy: "severity_text"},
		from, from.Add(time.Hour), 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	r := f.reqs[0]
	if f.ds != "centreon-log" || r.Field != "" || r.GroupBy != "severity_text" || r.IntervalSeconds != 300 || !r.Period.End.Equal(from.Add(time.Hour)) {
		t.Errorf("request = %s %+v", f.ds, r)
	}
	if len(series) != 2 || series[0].Name != "Requests · ERROR" || series[0].Labels["severity_text"] != "ERROR" ||
		len(series[0].Points) != 2 || series[0].Points[1].Value != 5 || series[1].Name != "Requests" {
		t.Errorf("series = %+v", series)
	}
}
