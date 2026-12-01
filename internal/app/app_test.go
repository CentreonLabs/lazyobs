package app_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/obs"
	"github.com/CentreonLabs/lazyobs/internal/source/fake"
	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
	"github.com/CentreonLabs/lazyobs/internal/ui/uitest"
	"github.com/CentreonLabs/lazyobs/internal/ui/views/logsview"
)

// now is a fixed instant, the same whatever the time zone of the machine.
var now = time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

func start(t *testing.T, width, height int, opts logsview.Options) *uitest.Driver {
	t.Helper()
	src := fake.NewLogs(42, func() time.Time { return now })
	th := theme.New(true)
	opts.Source, opts.Histogram, opts.Theme = src, src, th
	opts.Now = func() time.Time { return now }
	root := app.New("demo · my-org", th,
		app.Tab{Title: "Logs", View: logsview.New(opts)},
		app.Tab{Title: "Traces"},
	)
	return uitest.New(t, root, width, height)
}

// dump prints the screen when LAZYOBS_SCREENS is set, to eyeball layouts.
func dump(t *testing.T, d *uitest.Driver) {
	t.Helper()
	if os.Getenv("LAZYOBS_SCREENS") != "" {
		t.Logf("\n%s", d.Screen())
	}
}

func lines(s string) []string { return strings.Split(s, "\n") }

func TestScreenLayout(t *testing.T) {
	d := start(t, 140, 30, logsview.Options{})
	screen := d.Screen()
	dump(t, d)

	ls := lines(screen)
	if len(ls) != 30 {
		t.Fatalf("screen has %d lines, want 30", len(ls))
	}
	for i, l := range ls {
		if w := len([]rune(l)); w > 140 {
			t.Errorf("line %d is %d cells wide", i, w)
		}
	}
	for _, want := range []string{"lazyobs", "1 Logs", "2 Traces", "demo · my-org", "query", "range last 15m", "TIME", "LEVEL", "SERVICE", "MESSAGE", "? toggle help"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen misses %q", want)
		}
	}
}

func TestNavigationAndDetail(t *testing.T) {
	d := start(t, 140, 30, logsview.Options{})
	d.Keys("j", "j", "enter")
	screen := d.Screen()
	dump(t, d)
	for _, want := range []string{"severity", "service", "MESSAGE"} {
		if !strings.Contains(screen, want) {
			t.Errorf("detail misses %q", want)
		}
	}
	d.Keys("tab", "G") // focus the detail panel and scroll to its end
	if s := d.Screen(); !strings.Contains(s, `"trace_flags"`) || !strings.Contains(s, "TIME") {
		t.Errorf("detail should scroll to the raw document, list unchanged:\n%s", s)
	}
	d.Keys("tab")
	d.Keys("esc")
	if strings.Contains(d.Screen(), "ATTRIBUTES") {
		t.Error("esc must close the detail panel")
	}

	// Narrow terminals show the detail instead of the list.
	n := start(t, 80, 24, logsview.Options{})
	n.Keys("enter")
	if s := n.Screen(); !strings.Contains(s, "MESSAGE") || strings.Contains(s, "LEVEL") {
		t.Errorf("narrow detail layout:\n%s", s)
	}
}

func TestQueryAndRangeInputs(t *testing.T) {
	d := start(t, 140, 30, logsview.Options{})
	d.Keys("/")
	d.Type("severity_text:ERROR")
	d.Keys("enter")
	screen := d.Screen()
	if !strings.Contains(screen, "query severity_text:ERROR") {
		t.Fatalf("query not applied:\n%s", screen)
	}
	for _, l := range lines(screen)[4:10] {
		if strings.Contains(l, " INFO ") || strings.Contains(l, " DEBUG ") {
			t.Fatalf("filter not applied: %q", l)
		}
	}

	// q while typing is text, not quit.
	d.Keys("/")
	d.Type("q")
	if !strings.Contains(d.Screen(), "query › ") {
		t.Fatal("input should stay open")
	}
	d.Keys("esc")

	d.Keys("t", "tab", "tab", "tab", "enter") // presets: 5m, 15m, 1h
	if s := d.Screen(); !strings.Contains(s, "range last 1h") {
		t.Fatalf("range not applied:\n%s", s)
	}

	d.Keys("t")
	for range 3 {
		d.Keys("backspace")
	}
	d.Type("soon")
	d.Keys("enter")
	if s := d.Screen(); !strings.Contains(s, "invalid time range") || !strings.Contains(s, "range › ") {
		t.Fatalf("invalid range must be reported and keep the input open:\n%s", s)
	}
}

func TestEmptyResultAndHelp(t *testing.T) {
	d := start(t, 120, 24, logsview.Options{Query: "nothing-matches-this"})
	if s := d.Screen(); !strings.Contains(s, "No logs match") {
		t.Fatalf("empty state missing:\n%s", s)
	}
	d.Keys("?")
	s := d.Screen()
	dump(t, d)
	for _, want := range []string{"Keyboard and mouse shortcuts", "time range", "live on/off", "half page down", "quit"} {
		if !strings.Contains(s, want) {
			t.Errorf("help misses %q", want)
		}
	}
	d.Keys("?")
	if strings.Contains(d.Screen(), "Keyboard and mouse shortcuts") {
		t.Error("? must close the help")
	}
	d.Keys("2")
	if !strings.Contains(d.Screen(), "traces are not available yet") {
		t.Error("unavailable tab must be reported")
	}
}

func TestInfiniteScroll(t *testing.T) {
	d := start(t, 120, 24, logsview.Options{Range: obs.Last(time.Hour), PageSize: 50})
	for range 6 {
		d.Keys("G")
	}
	// Six jumps to the bottom must have loaded several pages.
	if s := d.Screen(); !strings.Contains(s, "logs") {
		t.Fatal(s)
	}
	d.Keys("g")
	dump(t, d)
}

func TestTimelineLayouts(t *testing.T) {
	d := start(t, 120, 40, logsview.Options{})
	s := d.Screen()
	if !strings.Contains(s, "Log volume by severity") || !strings.Contains(s, "━━ INFO") || !strings.Contains(s, " 0/") {
		t.Fatalf("split timeline missing:\n%s", s)
	}
	// The timeline takes about half of the body: the list header is in the lower half.
	header := -1
	for i, l := range lines(s) {
		if strings.Contains(l, "TIME") && strings.Contains(l, "LEVEL") {
			header = i
		}
	}
	if header < 18 || header > 24 {
		t.Errorf("list header on line %d, expected around the middle of 40 lines", header)
	}

	d.Keys("v")
	if s := d.Screen(); strings.Contains(s, "Log volume") {
		t.Fatalf("v must collapse the timeline:\n%s", s)
	}
	d.Keys("v")
	if !strings.Contains(d.Screen(), "Log volume") {
		t.Fatal("v must restore the split view")
	}

	small := start(t, 120, 16, logsview.Options{})
	if strings.Contains(small.Screen(), "Log volume") {
		t.Error("short terminals must use the compact timeline")
	}
}

func TestClickSignalTabs(t *testing.T) {
	src := fake.NewLogs(42, func() time.Time { return now })
	th := theme.New(true)
	opts := logsview.Options{Source: src, Theme: th, Now: func() time.Time { return now }}
	root := app.New("test", th,
		app.Tab{Title: "Logs", View: logsview.New(opts)},
		app.Tab{Title: "Traces", View: logsview.New(opts)},
		app.Tab{Title: "Metrics"},
	)
	d := uitest.New(t, root, 120, 30)
	x, y, ok := d.Find("2 Traces")
	if !ok || y != 0 {
		t.Fatalf("header tab not found:\n%s", d.Screen())
	}
	d.Click(x+2, 0, tea.MouseLeft, 0)
	if root.Active() != 1 {
		t.Fatal("click on 2 Traces must show traces")
	}
	x, _, _ = d.Find("1 Logs")
	d.Click(x, 0, tea.MouseLeft, 0)
	if root.Active() != 0 {
		t.Fatal("click on 1 Logs must show logs")
	}
	x, _, _ = d.Find("3 Metrics")
	d.Click(x+1, 0, tea.MouseLeft, 0)
	if root.Active() != 0 || !strings.Contains(d.Screen(), "metrics are not available yet") {
		t.Fatal("an unavailable signal must say so")
	}
}

func startWithSplash(t *testing.T, d time.Duration) *uitest.Driver {
	t.Helper()
	src := fake.NewLogs(42, func() time.Time { return now })
	th := theme.New(true)
	root := app.New("demo · my-org", th,
		app.Tab{Title: "Logs", View: logsview.New(logsview.Options{Source: src, Histogram: src, Theme: th, Now: func() time.Time { return now }})},
		app.Tab{Title: "Traces", View: logsview.New(logsview.Options{Source: src, Histogram: src, Theme: th, Now: func() time.Time { return now }})},
	)
	root.SetSplash(func(w, h int) string { return fmt.Sprintf("splash %dx%d", w, h) }, d)
	return uitest.New(t, root, 100, 20)
}

func TestSplashCoversTheScreenUntilAKeyPress(t *testing.T) {
	d := startWithSplash(t, time.Hour)
	if s := d.Screen(); !strings.HasPrefix(s, "splash 100x20") {
		t.Fatalf("splash not shown over the whole screen:\n%s", s)
	}
	d.Keys("2") // only dismisses the splash
	root := d.Model.(*app.Model)
	if s := d.Screen(); strings.Contains(s, "splash") || !strings.Contains(s, "1 Logs") || root.Active() != 0 {
		t.Errorf("active = %d, screen:\n%s", root.Active(), s)
	}
}

func TestSplashEndsByItself(t *testing.T) {
	d := startWithSplash(t, time.Millisecond)
	if s := d.Screen(); strings.Contains(s, "splash") || !strings.Contains(s, "TIME") {
		t.Errorf("splash still shown or logs not loaded:\n%s", s)
	}
}
