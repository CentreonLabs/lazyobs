package fake

import (
	"context"
	"testing"
	"time"

	"github.com/CentreonLabs/lazyobs/internal/obs"
	"github.com/CentreonLabs/lazyobs/internal/obs/dashboards"
)

func TestDemoDashboards(t *testing.T) {
	d := NewDashboards(NewLogs(1, nil))
	list, err := d.Dashboards(context.Background())
	if err != nil || len(list) != len(demoDashboards) {
		t.Fatalf("list = %+v, %v", list, err)
	}
	for _, s := range list {
		db, err := d.Dashboard(context.Background(), s.ID)
		if err != nil || len(db.Widgets) == 0 {
			t.Errorf("%s: %+v, %v", s.ID, db, err)
		}
		for _, w := range db.Widgets {
			for _, q := range w.Queries {
				if _, err := parseFilter(q.Query); err != nil {
					t.Errorf("%s/%s: %v", s.ID, w.Title, err)
				}
			}
			if _, err := parseFilter(w.LogQuery); err != nil {
				t.Errorf("%s/%s: %v", s.ID, w.Title, err)
			}
		}
	}
	if _, err := d.Dashboard(context.Background(), "nope"); err == nil {
		t.Error("unknown dashboard")
	}
}

func TestDemoMetricsMatchTheLogs(t *testing.T) {
	now := time.Unix(1796133600, 0)
	l := NewLogs(3, func() time.Time { return now })
	d := NewDashboards(l)
	from, to := now.Add(-time.Hour), now
	series, err := d.Metrics(context.Background(), dashboards.Query{Op: "count-doc", Query: "*", GroupBy: "service_name"}, from, to, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(series) != len(services) {
		t.Fatalf("%d series", len(series))
	}
	var total float64
	for _, s := range series {
		if len(s.Points) != 13 || s.Labels["service_name"] != s.Name || !s.Points[0].Time.Equal(from) {
			t.Errorf("series %s: %d points from %v", s.Name, len(s.Points), s.Points[0].Time)
		}
		for _, p := range s.Points {
			total += p.Value
		}
	}
	page, err := l.Search(context.Background(), obs.Query{Range: obs.Between(from, to), Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if int64(total) != page.Total {
		t.Errorf("metrics count %v logs, search %d", total, page.Total)
	}

	avg, err := d.Metrics(context.Background(), dashboards.Query{Name: "status", Op: "avg", Field: "attributes.http.status_code", Query: "*"}, from, to, time.Hour)
	if err != nil || len(avg) != 1 || avg[0].Points[0].Value < 200 || avg[0].Points[0].Value > 599 {
		t.Errorf("avg = %+v, %v", avg, err)
	}
	if _, err := d.Metrics(context.Background(), dashboards.Query{Op: "p95", Field: "x"}, from, to, time.Hour); err == nil {
		t.Error("p95 is not supported by the platform")
	}
}
