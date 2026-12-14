package remote_test

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/CentreonLabs/lazyobs/internal/api/cim"
	"github.com/CentreonLabs/lazyobs/internal/obs/resources"
	"github.com/CentreonLabs/lazyobs/internal/source/remote"
)

type fakeCIM struct {
	pages   [][]cim.Resource
	total   int
	queries []cim.ResourceQuery
	details cim.Details
}

func (f *fakeCIM) Resources(_ context.Context, q cim.ResourceQuery) ([]cim.Resource, cim.Meta, error) {
	f.queries = append(f.queries, q)
	if q.Page > len(f.pages) {
		return nil, cim.Meta{Total: f.total}, nil
	}
	return f.pages[q.Page-1], cim.Meta{Page: q.Page, Total: f.total}, nil
}

func (f *fakeCIM) HostDetails(context.Context, int64) (cim.Details, error) { return f.details, nil }

func (f *fakeCIM) Version(context.Context) (string, error) { return "26.10.0", nil }

func (f *fakeCIM) ServiceDetails(context.Context, int64, int64) (cim.Details, error) {
	return f.details, nil
}

func load[T any](t *testing.T, name string) T {
	t.Helper()
	b, err := os.ReadFile("../../api/cim/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestResourcesFromTheLab(t *testing.T) {
	page := load[struct {
		Result []cim.Resource `json:"result"`
	}](t, "resources.json").Result
	f := &fakeCIM{pages: [][]cim.Resource{page}, total: len(page)}
	ov, err := remote.NewResources(f).Resources(context.Background(), resources.Problems)
	if err != nil {
		t.Fatal(err)
	}
	q := f.queries[0]
	if !slices.Equal(q.Statuses, resources.ProblemStatuses) || len(q.States) != 0 || q.Page != 1 || q.Limit != 1000 {
		t.Errorf("query = %+v", q)
	}
	if ov.Version != "26.10.0" {
		t.Errorf("version = %q", ov.Version)
	}
	first := ov.Resources[0]
	if first.Name != "lazyobs-unreachable" || first.Kind != resources.Host || first.Status != "DOWN" ||
		!first.Acknowledged || !first.Hard || first.Try != 1 || first.MaxTries != 5 { // "1/5 (H)" in the fixture
		t.Errorf("first = %+v", first)
	}
	var cpu resources.Resource
	for _, r := range ov.Resources {
		if r.Name == "CPU" {
			cpu = r
		}
	}
	if cpu.Kind != resources.Service || cpu.HostID != 14 || cpu.ID != 29 || cpu.HostName != "Centreon-Server" ||
		!cpu.HasGraph || cpu.FullName() != "Centreon-Server / CPU" {
		t.Errorf("cpu = %+v", cpu)
	}
	if _, err := remote.NewResources(f).Resources(context.Background(), resources.All); err != nil || len(f.queries[1].Statuses) != 0 {
		t.Errorf("all: %v %+v", err, f.queries[1])
	}
}

func TestResourcesPaging(t *testing.T) {
	full := make([]cim.Resource, 1000)
	for i := range full {
		full[i] = cim.Resource{ID: int64(i), Type: "host", Name: "h", Status: cim.Status{Name: "UP", SeverityCode: 5}}
	}
	f := &fakeCIM{pages: [][]cim.Resource{full, full[:10]}, total: 1010}
	ov, _ := remote.NewResources(f).Resources(context.Background(), resources.All)
	if len(ov.Resources) != 1010 || len(f.queries) != 2 || ov.Truncated {
		t.Errorf("%d resources, %d pages, truncated %v", len(ov.Resources), len(f.queries), ov.Truncated)
	}
	many := make([][]cim.Resource, 12)
	for i := range many {
		many[i] = full
	}
	f = &fakeCIM{pages: many, total: 12000}
	ov, _ = remote.NewResources(f).Resources(context.Background(), resources.All)
	if len(ov.Resources) != 10000 || !ov.Truncated {
		t.Errorf("%d resources, truncated %v", len(ov.Resources), ov.Truncated)
	}
}

func TestResourceDetailsFromTheLab(t *testing.T) {
	f := &fakeCIM{details: load[cim.Details](t, "service.json")}
	d, err := remote.NewResources(f).Details(context.Background(),
		resources.Resource{Kind: resources.Service, HostID: 14, ID: 29, HostName: "Centreon-Server", Name: "CPU"})
	if err != nil {
		t.Fatal(err)
	}
	if d.FullName() != "Centreon-Server / CPU" || d.PerformanceData == "" || d.LastCheck.IsZero() || d.NextCheck.IsZero() || d.Command == "" {
		t.Errorf("details = %+v", d)
	}
	f.details = load[cim.Details](t, "host.json")
	h, _ := remote.NewResources(f).Details(context.Background(), resources.Resource{Kind: resources.Host, HostID: 15, ID: 15})
	if h.Ack == nil || h.Ack.By != "admin" || h.Ack.Comment != "lazyobs: known test host" {
		t.Errorf("host = %+v", h)
	}
}
