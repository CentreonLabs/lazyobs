package dashview

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/obs"
	"github.com/CentreonLabs/lazyobs/internal/obs/dashboards"
	"github.com/CentreonLabs/lazyobs/internal/obs/logs"
	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
	"github.com/CentreonLabs/lazyobs/internal/ui/uitest"
)

var now = time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)

var shop = dashboards.Dashboard{
	Summary: dashboards.Summary{ID: "shop", Name: "Web shop", Folder: "Prod", Description: "front servers", Period: time.Hour},
	Widgets: []dashboards.Widget{
		{Type: dashboards.TypeText, Title: "About", X: 0, Y: 0, W: 8, H: 3, Text: "Shop\nfront servers of the shop"},
		{Type: dashboards.TypeGraph, Title: "Requests", X: 8, Y: 0, W: 16, H: 3, Queries: []dashboards.Query{
			{Name: "req", Op: "count-doc", Query: "service_name:web", GroupBy: "severity_text"},
		}},
		{Type: dashboards.TypeLogs, Title: "Errors", X: 0, Y: 3, W: 12, H: 3, LogQuery: "severity_text:ERROR"},
		{Type: "resource-table", Title: "Hosts", X: 12, Y: 3, W: 12, H: 3},
		{Type: dashboards.TypeGraph, Title: "Latency", X: 0, Y: 6, W: 24, H: 3, Queries: []dashboards.Query{
			{Name: "p", Op: "avg", Field: "duration", Query: "*"},
		}},
	},
}

type stub struct {
	mu      sync.Mutex
	metrics []string // "query from→to step"
	failing string   // query whose metrics fail
}

func (s *stub) Dashboards(context.Context) ([]dashboards.Summary, error) {
	return []dashboards.Summary{
		{ID: "db", Name: "Database", Period: 24 * time.Hour},
		shop.Summary,
	}, nil
}

func (s *stub) Dashboard(_ context.Context, id string) (dashboards.Dashboard, error) {
	if id == shop.ID {
		return shop, nil
	}
	return dashboards.Dashboard{Summary: dashboards.Summary{ID: id, Name: "Database", Period: 24 * time.Hour}}, nil
}

func (s *stub) Metrics(_ context.Context, q dashboards.Query, from, to time.Time, step time.Duration) ([]obs.Series, error) {
	s.mu.Lock()
	s.metrics = append(s.metrics, q.Query+" "+to.Sub(from).String()+" "+step.String())
	s.mu.Unlock()
	if q.Query == s.failing {
		return nil, errors.New("datasource unavailable")
	}
	var out []obs.Series
	for i, lvl := range []string{"INFO", "ERROR"} {
		ser := obs.Series{Name: dashboards.SeriesName(q, lvl), Labels: map[string]string{"severity_text": lvl}}
		for t := from.Truncate(step); t.Before(to); t = t.Add(step) {
			ser.Points = append(ser.Points, obs.Point{Time: t, Value: float64(10 * (i + 1))})
		}
		out = append(out, ser)
	}
	return out, nil
}

type logStub struct{}

func (logStub) Search(_ context.Context, q obs.Query) (obs.Page[logs.Record], error) {
	var p obs.Page[logs.Record]
	for i := range 3 {
		p.Items = append(p.Items, logs.Record{
			Timestamp: now.Add(-time.Duration(i) * time.Minute), Severity: logs.SeverityError,
			Service: "web", Body: "payment declined #" + string(rune('1'+i)),
		})
	}
	p.Total = 42
	_ = q
	return p, nil
}

type harness struct {
	d        *uitest.Driver
	view     *Model
	src      *stub
	ticks    []tea.Msg
	logsAsks []string
}

func newHarness(t *testing.T, width int, build func(Options) *Model) *harness {
	t.Helper()
	h := &harness{src: &stub{}}
	th := theme.New(true)
	opts := Options{
		Source: h.src, Logs: logStub{}, Theme: th, Now: func() time.Time { return now },
		After: func(_ time.Duration, msg tea.Msg) tea.Cmd { h.ticks = append(h.ticks, msg); return nil },
		OpenLogs: func(query string, rng obs.TimeRange) tea.Cmd {
			h.logsAsks = append(h.logsAsks, query+" @ "+rng.String())
			return nil
		},
	}
	if build == nil {
		build = New
	}
	h.view = build(opts)
	h.view.utc = true
	h.d = uitest.New(t, app.New("test", th, app.Tab{Title: "Dashboards", View: h.view}), width, 40)
	return h
}

// row returns the screen line holding s, or -1.
func row(screen, s string) int {
	for i, l := range strings.Split(screen, "\n") {
		if strings.Contains(l, s) {
			return i
		}
	}
	return -1
}

func TestListAndOpen(t *testing.T) {
	h := newHarness(t, 120, nil)
	s := h.d.Screen()
	for _, want := range []string{"2 dashboards", "NAME", "Database", "Web shop", "Prod", "front servers", "24h", "1h"} {
		if !strings.Contains(s, want) {
			t.Errorf("list misses %q:\n%s", want, s)
		}
	}
	h.d.Keys("/")
	h.d.Type("shop")
	h.d.Keys("enter")
	if s := h.d.Screen(); strings.Contains(s, "Database") || !strings.Contains(s, "1 of 2") {
		t.Errorf("filter:\n%s", s)
	}
	h.d.Keys("enter")
	s = h.d.Screen()
	for _, want := range []string{
		"Dashboards › Prod › Web shop — front servers", "last 1h",
		"About", "front servers of the shop", // text
		"Requests", "━━ ERROR", "/min", // graph, counts as rates, named after their group
		"Errors", "payment declined #1", "3 of 42 logs", // log list
		"“resource-table” widgets are not supported",
		"Latency", "p · INFO 10", // averages: raw values, latest in the legend
	} {
		if !strings.Contains(s, want) {
			t.Errorf("dashboard misses %q:\n%s", want, s)
		}
	}
	if !strings.Contains(strings.Join(h.src.metrics, "\n"), "service_name:web 1h0m0s 30s") {
		t.Errorf("metrics asked: %v", h.src.metrics)
	}
	h.d.Keys("esc")
	if s := h.d.Screen(); !strings.Contains(s, "NAME") || !strings.Contains(s, "Web shop") {
		t.Errorf("esc should go back to the list:\n%s", s)
	}
}

func TestResponsiveLayout(t *testing.T) {
	for _, tc := range []struct {
		width      int
		sideBySide bool
	}{{160, true}, {120, true}, {90, false}, {70, false}} {
		h := newHarness(t, tc.width, nil)
		h.d.Keys("j", "enter")
		s := h.d.Screen()
		about, requests := row(s, "About"), row(s, "Requests")
		if about < 0 || requests < 0 {
			t.Fatalf("width %d: widgets missing:\n%s", tc.width, s)
		}
		if got := about == requests; got != tc.sideBySide {
			t.Errorf("width %d: side by side = %v:\n%s", tc.width, got, s)
		}
	}
}

func TestWidgetFocusLogsAndScroll(t *testing.T) {
	h := newHarness(t, 70, nil) // one widget per line: the dashboard scrolls
	h.d.Keys("j", "enter")
	if s := h.d.Screen(); strings.Contains(s, "100%") || !strings.Contains(s, "%") {
		t.Fatalf("the dashboard should be taller than the screen:\n%s", s)
	}
	h.d.Keys("enter") // the text has no query
	if len(h.logsAsks) != 0 {
		t.Errorf("logs asked for a text: %v", h.logsAsks)
	}
	h.d.Keys("tab", "enter")
	h.d.Keys("tab", "enter")
	if want := []string{"service_name:web @ last 1h", "severity_text:ERROR @ last 1h"}; strings.Join(h.logsAsks, "|") != strings.Join(want, "|") {
		t.Errorf("logs asked = %v", h.logsAsks)
	}
	h.d.Keys("G") // the last widget scrolls into view
	if s := h.d.Screen(); !strings.Contains(s, "Latency") || !strings.Contains(s, "100%") {
		t.Errorf("G should show the last widget:\n%s", s)
	}
}

func TestRangeRefreshAndErrors(t *testing.T) {
	h := newHarness(t, 120, nil)
	h.src.failing = "*"
	h.d.Keys("j", "enter")
	if s := h.d.Screen(); !strings.Contains(s, "datasource unavailable") {
		t.Errorf("a failing query shows its error in the widget:\n%s", s)
	}
	h.src.metrics = nil
	h.d.Keys("t")
	if s := h.d.Screen(); !strings.Contains(s, "last 3h") || !strings.Contains(strings.Join(h.src.metrics, "\n"), "service_name:web 3h0m0s 5m0s") {
		t.Errorf("t should read 3h with 5m steps: %v\n%s", h.src.metrics, s)
	}
	// The refresh tick reads the data again.
	h.src.metrics = nil
	h.d.Send(h.ticks[len(h.ticks)-1])
	if len(h.src.metrics) == 0 {
		t.Error("the refresh tick should read the widgets again")
	}
	// A tick of a closed dashboard does nothing.
	h.d.Keys("esc")
	h.src.metrics = nil
	h.d.Send(h.ticks[len(h.ticks)-1])
	if len(h.src.metrics) != 0 {
		t.Error("ticks stop with the dashboard")
	}
}

func TestSessionRestore(t *testing.T) {
	h := newHarness(t, 120, nil)
	h.d.Keys("j", "enter", "t", "t")
	st := h.view.Snapshot()
	if st.Dashboard != "shop" || st.Range != 6*time.Hour {
		t.Fatalf("state = %+v", st)
	}
	r := newHarness(t, 120, func(o Options) *Model { return Restore(o, st) })
	if s := r.d.Screen(); !strings.Contains(s, "Web shop — front servers") || !strings.Contains(s, "last 6h") {
		t.Errorf("restored:\n%s", s)
	}
	// Opening another dashboard starts from its own period.
	r.d.Keys("esc", "k", "enter")
	if s := r.d.Screen(); !strings.Contains(s, "last 24h") {
		t.Errorf("other dashboard:\n%s", s)
	}
}

func TestMouse(t *testing.T) {
	h := newHarness(t, 120, nil)
	_, y, ok := h.d.Find("Web shop")
	if !ok {
		t.Fatal("no Web shop row")
	}
	h.d.Click(5, y, tea.MouseLeft, 0) // select
	h.d.Click(5, y, tea.MouseLeft, 0) // open
	if s := h.d.Screen(); !strings.Contains(s, "Dashboards › Prod › Web shop") {
		t.Fatalf("click did not open:\n%s", s)
	}
	x, y, _ := h.d.Find("Errors")
	h.d.Click(x, y+2, tea.MouseLeft, 0)
	h.d.Keys("enter")
	if len(h.logsAsks) != 1 || !strings.HasPrefix(h.logsAsks[0], "severity_text:ERROR") {
		t.Errorf("logs asked = %v", h.logsAsks)
	}
}
