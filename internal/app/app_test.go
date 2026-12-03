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
	if got := d.Model.View().WindowTitle; got != "lazyobs — Logs — demo · my-org" {
		t.Errorf("window title = %q", got)
	}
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
	root.SetSplash(func(w, h int, _ time.Duration) string { return fmt.Sprintf("splash %dx%d", w, h) }, d, 0)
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

func TestAnimatedSplashGetsTheElapsedTime(t *testing.T) {
	src := fake.NewLogs(42, func() time.Time { return now })
	th := theme.New(true)
	root := app.New("demo", th, app.Tab{Title: "Logs", View: logsview.New(logsview.Options{Source: src, Histogram: src, Theme: th, Now: func() time.Time { return now }})})
	root.SetSplash(func(_, _ int, at time.Duration) string { return "frame at " + at.String() }, time.Hour, time.Minute)
	d := uitest.New(t, root, 80, 10) // frames of a minute: the driver gives up on them
	if s := d.Screen(); !strings.HasPrefix(s, "frame at 0s") {
		t.Fatalf("first frame:\n%s", s)
	}
	_, _ = root.Update(app.SplashFrame())
	_, _ = root.Update(app.SplashFrame())
	if s := d.Screen(); !strings.HasPrefix(s, "frame at 2m0s") {
		t.Errorf("after two frames:\n%s", s)
	}
}

func TestSplashEndsByItself(t *testing.T) {
	d := startWithSplash(t, time.Millisecond)
	if s := d.Screen(); strings.Contains(s, "splash") || !strings.Contains(s, "TIME") {
		t.Errorf("splash still shown or logs not loaded:\n%s", s)
	}
}

func TestErrorsShowInFullInAPopup(t *testing.T) {
	d := start(t, 100, 30, logsview.Options{})
	long := `search failed: 502 Bad Gateway: {"message":"failed to parse query \"service_name:(checkout OR\": unexpected end of input at position 27"} — the query may be invalid`
	d.Send(app.NotifyMsg{Level: app.LevelError, Text: long})
	s := d.Screen()
	flat := strings.Join(strings.Fields(s), " ")
	if !strings.Contains(s, "✗ Error") || !strings.Contains(s, "any other key to close") || !strings.Contains(flat, "unexpected end of input at position 27") {
		t.Fatalf("popup should show the whole error:\n%s", s)
	}
	d.Keys("2") // closes the popup, does not switch signal
	root := d.Model.(*app.Model)
	if s := d.Screen(); strings.Contains(s, "any other key") || root.Active() != 0 {
		t.Errorf("active = %d:\n%s", root.Active(), s)
	}
	// The same error coming back by itself (live mode): status bar only.
	d.Send(app.NotifyMsg{Level: app.LevelError, Text: long})
	if s := d.Screen(); strings.Contains(s, "any other key") || !strings.Contains(s, "✗ search failed") {
		t.Errorf("a repeated error should only reach the status bar:\n%s", s)
	}
	// After an action of the user (here running the search again), it shows.
	d.Keys("r")
	d.Send(app.NotifyMsg{Level: app.LevelError, Text: long})
	if s := d.Screen(); !strings.Contains(s, "any other key") {
		t.Errorf("an error following a key press should pop up again:\n%s", s)
	}
	d.Keys("esc")
	// Other errors stack; warnings never pop up.
	d.Send(app.NotifyMsg{Level: app.LevelWarn, Text: "just a warning"})
	d.Send(app.NotifyMsg{Level: app.LevelError, Text: "first"})
	d.Send(app.NotifyMsg{Level: app.LevelError, Text: "second"})
	if s := d.Screen(); !strings.Contains(s, "2 errors") || strings.Contains(s, "│ just a warning") {
		t.Errorf("two errors expected in the popup:\n%s", s)
	}
	dump(t, d)
	d.Click(1, 1, tea.MouseLeft, 0)
	if s := d.Screen(); strings.Contains(s, "any other key") {
		t.Errorf("a click closes the popup:\n%s", s)
	}
}

func TestErrorPopupCopiesTheErrors(t *testing.T) {
	d := start(t, 100, 30, logsview.Options{})
	d.Send(app.NotifyMsg{Level: app.LevelError, Text: "first failure"})
	d.Send(app.NotifyMsg{Level: app.LevelError, Text: "second failure"})
	d.Keys("y")
	if s := d.Screen(); strings.Contains(s, "any other key") || !strings.Contains(s, "errors copied to the clipboard") {
		t.Errorf("y should copy the errors and close the popup:\n%s", s)
	}
}

func TestTabTitleFollowsTheSignal(t *testing.T) {
	src := fake.NewLogs(42, func() time.Time { return now })
	th := theme.New(true)
	root := app.New("demo", th,
		app.Tab{Title: "Logs", View: logsview.New(logsview.Options{Source: src, Histogram: src, Theme: th, Now: func() time.Time { return now }})},
		app.Tab{Title: "Traces", View: logsview.New(logsview.Options{Source: src, Histogram: src, Theme: th, Now: func() time.Time { return now }})},
	)
	var sent []string
	record := func(cmd tea.Cmd) {
		var walk func(tea.Cmd)
		walk = func(c tea.Cmd) {
			if c == nil {
				return
			}
			switch msg := c().(type) {
			case tea.BatchMsg:
				for _, sub := range msg {
					walk(sub)
				}
			case tea.RawMsg:
				sent = append(sent, fmt.Sprint(msg.Msg))
			}
		}
		walk(cmd)
	}
	_, cmd := root.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	record(cmd)
	_, cmd = root.Update(uitest.Key("2"))
	record(cmd)
	_, cmd = root.Update(uitest.Key("j")) // same title: nothing sent
	record(cmd)
	want := []string{"\x1b]1;lazyobs — Logs — demo\a", "\x1b]1;lazyobs — Traces — demo\a"}
	if strings.Join(sent, "|") != strings.Join(want, "|") {
		t.Errorf("tab titles sent = %q", sent)
	}
}

func TestLogoInTheHeader(t *testing.T) {
	src := fake.NewLogs(42, func() time.Time { return now })
	th := theme.New(true)
	root := app.New("demo · my-org", th,
		app.Tab{Title: "Logs", View: logsview.New(logsview.Options{Source: src, Histogram: src, Theme: th, Now: func() time.Time { return now }})},
		app.Tab{Title: "Traces"},
	)
	root.SetLogo("")
	d := uitest.New(t, root, 100, 20)
	header := lines(d.Screen())[0]
	if !strings.HasPrefix(header, "  lazyobs  1 Logs") || len([]rune(header)) != 100 {
		t.Errorf("header = %q (%d cells)", header, len([]rune(header)))
	}
	if got := d.Model.View().WindowTitle; got != "\uF8E2\uF8E3 lazyobs — Logs — demo · my-org" {
		t.Errorf("window title = %q", got)
	}
	// The tabs moved by the logo's width: clicks still find them.
	x, _, _ := d.Find("2 Traces")
	d.Click(x, 0, tea.MouseLeft, 0)
	if s := d.Screen(); !strings.Contains(s, "traces are not available yet") {
		t.Errorf("click on the moved tab:\n%s", s)
	}
}

// echoModal records what it gets and closes on esc; x exits the program.
type echoModal struct{ got *[]string }

func (e echoModal) Update(msg tea.Msg) (app.Modal, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		*e.got = append(*e.got, k.String())
		switch k.String() {
		case "esc":
			return nil, nil
		case "x":
			return e, app.Exit("switch")
		}
	}
	return e, nil
}

func (e echoModal) Box(int, int) string {
	return "╭──────╮\n│ MENU │\n╰──────╯"
}

func TestContextMenu(t *testing.T) {
	src := fake.NewLogs(42, func() time.Time { return now })
	th := theme.New(true)
	root := app.New("prod · acme", th,
		app.Tab{Title: "Logs", View: logsview.New(logsview.Options{Source: src, Histogram: src, Theme: th, Now: func() time.Time { return now }})},
		app.Tab{Title: "Traces", View: logsview.New(logsview.Options{Source: src, Histogram: src, Theme: th, Now: func() time.Time { return now }})},
	)
	var got []string
	root.SetContextMenu(func() app.Modal { return echoModal{&got} })
	d := uitest.New(t, root, 100, 20)
	if s := d.Screen(); !strings.Contains(lines(s)[0], "prod · acme ▾") {
		t.Fatalf("the context shows it opens a menu:\n%s", s)
	}
	d.Keys("o", "2", "esc") // keys go to the window while it is open
	if root.Active() != 0 || strings.Join(got, ",") != "2,esc" {
		t.Errorf("active = %d, window got %v", root.Active(), got)
	}
	if s := d.Screen(); strings.Contains(s, "MENU") {
		t.Errorf("esc closed the window:\n%s", s)
	}
	x, _, _ := d.Find("prod · acme")
	d.Click(x+2, 0, tea.MouseLeft, 0) // a click on the context opens it too
	if s := d.Screen(); !strings.Contains(s, "│ MENU │") {
		t.Fatalf("click on the context:\n%s", s)
	}
	d.Keys("x")
	if root.Result() != "switch" {
		t.Errorf("result = %v", root.Result())
	}
}

// asyncModal answers a background result with a command, like a form whose
// check is over.
type asyncModal struct{}

type checkedMsg struct{}

func (a asyncModal) Update(msg tea.Msg) (app.Modal, tea.Cmd) {
	if _, ok := msg.(checkedMsg); ok {
		return nil, app.Exit("reopen")
	}
	return a, nil
}

func (asyncModal) Box(int, int) string { return "form" }

func TestModalAnswersToBackgroundResultsAreKept(t *testing.T) {
	src := fake.NewLogs(42, func() time.Time { return now })
	th := theme.New(true)
	root := app.New("demo", th, app.Tab{Title: "Logs", View: logsview.New(logsview.Options{Source: src, Histogram: src, Theme: th, Now: func() time.Time { return now }})})
	d := uitest.New(t, root, 80, 20)
	d.Send(app.OpenModalMsg{Modal: asyncModal{}})
	d.Send(checkedMsg{})
	if root.Result() != "reopen" {
		t.Errorf("the window's command was lost: result = %v", root.Result())
	}
}

func TestUpdateAvailable(t *testing.T) {
	d := start(t, 120, 20, logsview.Options{})
	d.Send(app.UpdateAvailableMsg{Version: "v0.4.0", Current: "v0.3.0", Hint: "run the install command again"})
	s := d.Screen()
	if !strings.Contains(lines(s)[0], "↑ v0.4.0  demo · my-org") {
		t.Errorf("header:\n%s", lines(s)[0])
	}
	if !strings.Contains(s, "lazyobs v0.4.0 is out (you have v0.3.0): run the install command again") {
		t.Errorf("notice:\n%s", s)
	}
}
