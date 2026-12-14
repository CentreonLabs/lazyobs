package fake

import (
	"context"
	"testing"
	"time"

	"github.com/CentreonLabs/lazyobs/internal/obs/resources"
)

func TestDemoResources(t *testing.T) {
	// 10:02:30 UTC: web-02 HTTP is critical (soft for 2 minutes), cache-01 down.
	at := time.Date(2026, 12, 14, 10, 2, 30, 0, time.UTC)
	r := NewResources(func() time.Time { return at })
	all, err := r.Resources(context.Background(), resources.All)
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Resources) != 6+4+5+5+6+3+3 {
		t.Errorf("%d resources", len(all.Resources))
	}
	probs, _ := r.Resources(context.Background(), resources.Problems)
	byName := map[string]resources.Resource{}
	for _, p := range probs.Resources {
		if !p.Problem() {
			t.Errorf("%s is not a problem", p.FullName())
		}
		byName[p.FullName()] = p
	}
	http := byName["web-02 / HTTP"]
	if http.Status != resources.StatusCritical || !http.Hard || probs.Resources[0].FullName() != "web-02 / HTTP" {
		t.Errorf("web-02 HTTP = %+v, first = %s", http, probs.Resources[0].FullName())
	}
	if c := byName["cache-01"]; c.Status != resources.StatusDown || !c.Acknowledged {
		t.Errorf("cache-01 = %+v", c)
	}
	if m := byName["mail-01 / Queue"]; !m.InDowntime {
		t.Errorf("mail-01 queue = %+v", m)
	}
	// One minute after a problem starts, it is soft.
	r2 := NewResources(func() time.Time { return time.Date(2026, 12, 14, 10, 20, 30, 0, time.UTC) })
	p2, _ := r2.Resources(context.Background(), resources.Problems)
	for _, p := range p2.Resources {
		if p.FullName() == "web-02 / HTTP" && (p.Hard || p.Try != 1) {
			t.Errorf("soft expected: %+v", p)
		}
	}
	d, err := r.Details(context.Background(), byName["cache-01"])
	if err != nil || d.Ack == nil || d.Command == "" || d.NextCheck.IsZero() {
		t.Errorf("details = %+v, %v", d, err)
	}
}
