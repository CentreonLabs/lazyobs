package resourcesview

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/source/fake"
	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
	"github.com/CentreonLabs/lazyobs/internal/ui/uitest"
)

// 10:02:30 UTC: web-02 HTTP critical, cache-01 down (acknowledged), the
// mail queue in downtime, db-01 /var in warning.
var now = time.Date(2026, 12, 14, 10, 2, 30, 0, time.UTC)

type harness struct {
	d     *uitest.Driver
	view  *Model
	ticks []tea.Msg
}

func newHarness(t *testing.T, width int, build func(Options) *Model) *harness {
	t.Helper()
	return newTallHarness(t, width, 30, build)
}

func newTallHarness(t *testing.T, width, height int, build func(Options) *Model) *harness {
	t.Helper()
	h := &harness{}
	th := theme.New(true)
	opts := Options{
		Source: fake.NewResources(func() time.Time { return now }), Theme: th, Now: func() time.Time { return now },
		After: func(_ time.Duration, msg tea.Msg) tea.Cmd { h.ticks = append(h.ticks, msg); return nil },
	}
	if build == nil {
		build = New
	}
	h.view = build(opts)
	h.view.utc = true
	h.d = uitest.New(t, app.New("lab", th, app.Tab{Title: "Resources", View: h.view}), width, height)
	return h
}

func row(screen, s string) int {
	for i, l := range strings.Split(screen, "\n") {
		if strings.Contains(l, s) {
			return i
		}
	}
	return -1
}

func TestProblemsWorstFirst(t *testing.T) {
	h := newHarness(t, 160, nil)
	s := h.d.Screen()
	for _, want := range []string{
		"resources ● 1 CRITICAL  ● 2 WARNING", "✓ 2 handled", "Problems",
		"STATUS", "RESOURCE", "TRIES", "SINCE", "CHECKED", "OUTPUT",
		"HTTP · web-02", "502 Bad Gateway", "▪ cache-01", "✓ ack", "◌ downtime",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("screen misses %q:\n%s", want, s)
		}
	}
	// Unhandled problems first, the handled ones after.
	if http, disk, cache := row(s, "HTTP · web-02"), row(s, "Disk-/var · db-01"), row(s, "cache-01"); http > disk || disk > cache {
		t.Errorf("order:\n%s", s)
	}
	if strings.Contains(s, "lb-01") {
		t.Errorf("only problems by default:\n%s", s)
	}
	if b := h.view.Badge(); !strings.Contains(b, "●1") {
		t.Errorf("badge = %q", b)
	}
}

func TestFiltersAndScope(t *testing.T) {
	h := newHarness(t, 160, nil)
	h.d.Keys("u")
	if s := h.d.Screen(); strings.Contains(s, "cache-01") || !strings.Contains(s, "HTTP · web-02") || !strings.Contains(s, "unhandled") {
		t.Errorf("unhandled only:\n%s", s)
	}
	h.d.Keys("u", "p")
	if s := h.d.Screen(); !strings.Contains(s, "All resources") || !strings.Contains(s, "HTTPS · lb-01") || !strings.Contains(s, "● 5 UP  ● 22 OK") {
		t.Errorf("all resources:\n%s", s)
	}
	h.d.Keys("/")
	h.d.Type("mysql")
	h.d.Keys("enter")
	s := h.d.Screen()
	if !strings.Contains(s, "MySQL-Connections · db-01") || strings.Contains(s, "web-01") || !strings.Contains(s, "“mysql”") {
		t.Errorf("filter:\n%s", s)
	}
}

func TestDetails(t *testing.T) {
	h := newTallHarness(t, 160, 44, nil)
	h.d.Keys("enter")
	s := h.d.Screen()
	for _, want := range []string{
		"web-02 / HTTP", "status", "CRITICAL", "since", "state", "hard: confirmed",
		"METRICS", "warning 80", "critical 90", "last check", "next check", "COMMAND", "--mode=HTTP",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("details miss %q:\n%s", want, s)
		}
	}
	h.d.Keys("G", "k") // cache-01, acknowledged, before the mail queue in downtime
	if s := h.d.Screen(); !strings.Contains(s, "acknowledged") || !strings.Contains(s, "known: the cache cluster") || !strings.Contains(s, "being replaced") {
		t.Errorf("ack:\n%s", s)
	}
}

func TestSoftProblems(t *testing.T) {
	// 10:20:30: web-02 HTTP started 30 s ago, not confirmed yet.
	soft := time.Date(2026, 12, 14, 10, 20, 30, 0, time.UTC)
	h := &harness{}
	th := theme.New(true)
	view := New(Options{
		Source: fake.NewResources(func() time.Time { return soft }), Theme: th, Now: func() time.Time { return soft },
		After: func(time.Duration, tea.Msg) tea.Cmd { return nil },
	})
	h.d = uitest.New(t, app.New("lab", th, app.Tab{Title: "Resources", View: view}), 160, 30)
	h.d.Keys("enter")
	s := h.d.Screen()
	if !strings.Contains(s, "1/3~") || !strings.Contains(s, "~ 2 soft") || !strings.Contains(s, "soft: check 1 of 3, not confirmed yet") {
		t.Errorf("soft problem:\n%s", s)
	}
}

func TestRefreshAndSession(t *testing.T) {
	h := newHarness(t, 160, nil)
	h.d.Keys("j", "enter", "u")
	st := h.view.Snapshot()
	if st.Resource == "" || !st.Details || !st.UnhandledOnly {
		t.Fatalf("state = %+v", st)
	}
	r := newHarness(t, 160, func(o Options) *Model { return Restore(o, st) })
	if got := r.view.Selected().Key(); got != st.Resource {
		t.Errorf("restored selection %s, want %s", got, st.Resource)
	}
	// A refresh tick reads the platform again.
	before := r.view.readAt
	r.view.opts.Now = func() time.Time { return now.Add(time.Minute) }
	r.d.Send(r.ticks[len(r.ticks)-1])
	if !r.view.readAt.After(before) {
		t.Error("the tick should read the resources again")
	}
}

func TestWordWrap(t *testing.T) {
	got := wordWrap("/usr/lib/centreon/plugins/centreon_plugins.pl --hostname=web-02 --mode=HTTP", 30)
	want := "/usr/lib/centreon/plugins/cent\nreon_plugins.pl\n--hostname=web-02 --mode=HTTP"
	if got != want {
		t.Errorf("wrap:\n%s\nwant:\n%s", got, want)
	}
	if wordWrap("a b", 10) != "a b" || wordWrap("", 10) != "" {
		t.Error("short")
	}
}

func TestParsePerfData(t *testing.T) {
	got := parsePerfData(`'total_cpu_avg'=5.50%;0:80;0:90;0;100 'cpu 0'=5.00%;;;0;100 rta=0.273ms;200;500;0 pl=0%`)
	if len(got) != 4 || got[0] != (perf{"total_cpu_avg", "5.50", "%", "0:80", "0:90"}) ||
		got[1].label != "cpu 0" || got[2] != (perf{"rta", "0.273", "ms", "200", "500"}) || got[3].unit != "%" {
		t.Errorf("perf = %+v", got)
	}
}
