//go:build screenshots

package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	tui "github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/config"
	"github.com/CentreonLabs/lazyobs/internal/source/fake"
	"github.com/CentreonLabs/lazyobs/internal/ui/connect"
	"github.com/CentreonLabs/lazyobs/internal/ui/orgs"
	"github.com/CentreonLabs/lazyobs/internal/ui/settings"
	"github.com/CentreonLabs/lazyobs/internal/ui/splash"
	"github.com/CentreonLabs/lazyobs/internal/ui/tabset"
	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
	"github.com/CentreonLabs/lazyobs/internal/ui/uitest"
	"github.com/CentreonLabs/lazyobs/internal/ui/views/alertsview"
	"github.com/CentreonLabs/lazyobs/internal/ui/views/dashview"
	"github.com/CentreonLabs/lazyobs/internal/ui/views/logsview"
	"github.com/CentreonLabs/lazyobs/internal/ui/views/tracesview"
)

// Regenerate the README screenshots (demo data, fixed time) with:
//
//	make screenshots
const (
	shotCols = 160
	shotRows = 44
)

func TestScreenshots(t *testing.T) {
	dir := os.Getenv("LAZYOBS_SCREENSHOTS")
	if dir == "" {
		t.Skip("LAZYOBS_SCREENSHOTS is not set")
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	shots := []struct {
		name, title string
		steps       func(d *uitest.Driver, root *tui.Model)
	}{
		{"logs", "lazyobs — logs, timeline and top values", func(d *uitest.Driver, _ *tui.Model) {
			d.Keys("b", "enter")
			_ = d.Screen() // lay out the chart before hovering it
			hover(d, 50, 10)
		}},
		{"logs-detail", "lazyobs — log details and filters", func(d *uitest.Driver, _ *tui.Model) {
			d.Keys("j", "j", "enter", "tab", "j")
		}},
		{"logs-autocomplete", "lazyobs — query autocompletion", func(d *uitest.Driver, _ *tui.Model) {
			d.Keys("/")
			d.Type("service_name:")
		}},
		{"traces", "lazyobs — traces", func(d *uitest.Driver, _ *tui.Model) {
			d.Keys("2", "s")
		}},
		{"waterfall", "lazyobs — trace waterfall", func(d *uitest.Driver, _ *tui.Model) {
			d.Keys("2", "/")
			d.Type("span_status.code:error")
			d.Keys("enter", "enter", "j", "j", "j", "j", "j") // the failed payment
		}},
		{"service-map", "lazyobs — service map", func(d *uitest.Driver, _ *tui.Model) {
			d.Keys("2", "m", "j")
		}},
		{"alerts", "lazyobs — alert rules", func(d *uitest.Driver, _ *tui.Model) {
			d.Keys("3", "j", "enter")
		}},
		{"dashboards", "lazyobs — dashboards", func(d *uitest.Driver, _ *tui.Model) {
			d.Keys("4", "j", "enter")
		}},
		{"organizations", "lazyobs — organizations", func(d *uitest.Driver, _ *tui.Model) {
			d.Keys("o")
		}},
		{"settings", "lazyobs — settings", func(d *uitest.Driver, _ *tui.Model) {
			d.Keys(",")
		}},
	}
	// Screens without the interface: the first start and the startup
	// animation.
	th := theme.New(true)
	form := connect.New(connect.Options{Theme: th, DefaultURL: config.DefaultURL, OfferDemo: true})
	still := map[string]struct{ title, frame string }{
		"first-start": {"lazyobs — first start", form.View(shotCols, shotRows)},
		"startup":     {"lazyobs — startup", splash.Invaders(th, shotCols, shotRows, "v1.0.0", splash.Tips[0], 1200*time.Millisecond)},
	}
	for name, s := range still {
		path := filepath.Join(dir, name+".svg")
		if err := os.WriteFile(path, []byte(uitest.SVG(s.frame, shotCols, shotRows, s.title)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range shots {
		t.Run(s.name, func(t *testing.T) {
			d, root := screenshotApp(t)
			s.steps(d, root)
			path := filepath.Join(dir, s.name+".svg")
			if err := os.WriteFile(path, []byte(uitest.SVG(d.Model.View().Content, shotCols, shotRows, s.title)), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Logf("wrote %s", path)
		})
	}
}

// screenshotApp builds the whole interface on demo data at a fixed time.
func screenshotApp(t *testing.T) (*uitest.Driver, *tui.Model) {
	t.Helper()
	now := time.Date(2026, 11, 25, 14, 7, 0, 0, time.UTC) // just after an incident
	clock := func() time.Time { return now }
	logSrc, traceSrc := fake.NewLogs(2026, clock), fake.NewTraces(2026, clock)
	th := theme.New(true)
	logOpts, traceOpts := linkSignals(
		logsview.Options{
			Source: logSrc, Histogram: logSrc, Breakdown: logSrc, Fields: logSrc, Translator: fake.Translator{}, Theme: th, Now: clock,
			After: func(_ time.Duration, msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } },
		},
		tracesview.Options{Source: traceSrc, Histogram: traceSrc, Fetcher: traceSrc, Topology: traceSrc, Theme: th, Now: clock},
	)
	root := tui.New("demo data", th,
		tui.Tab{Title: signalLogs, View: tabset.New(signalLogs, th, logsview.New(logOpts))},
		tui.Tab{Title: signalTraces, View: tabset.New(signalTraces, th, tracesview.New(traceOpts))},
		tui.Tab{Title: signalAlerts, View: alertsview.New(alertsview.Options{
			Source: fake.NewAlerts(logSrc, clock), Theme: th, Now: clock, OpenLogs: traceOpts.OpenLogs,
			After: func(time.Duration, tea.Msg) tea.Cmd { return nil },
		})},
		tui.Tab{Title: signalDashboards, View: dashview.New(dashview.Options{
			Source: fake.NewDashboards(logSrc), Logs: logSrc, Theme: th, Now: clock, OpenLogs: traceOpts.OpenLogs,
			After: func(time.Duration, tea.Msg) tea.Cmd { return nil },
		})},
		tui.Tab{Title: "Metrics"},
	)
	// The organization list and the settings, as with two saved
	// organizations; the demo is open.
	root.SetContextMenu(func() tui.Modal {
		return orgs.New(orgs.Options{
			Theme: th, Demo: true,
			Entries: []orgs.Entry{{Name: "prod", Org: "acme"}, {Name: "staging", Org: "acme-staging"}},
		})
	})
	root.SetSettings(func() tui.Modal {
		return settings.New(settings.Options{
			Theme: th, DefaultURL: config.DefaultURL,
			Org: &settings.Org{Name: "prod", Org: "acme", TokenWhere: "macOS Keychain"},
			Choices: []settings.Choice{
				{Key: "splash", Label: "Startup animation", Values: []string{"rotate", "invaders", "logo", "matrix", "off"}, Help: "each in turn, one, or none"},
				{Key: "logo-font", Label: "Logo in the header", Values: []string{"auto", "on", "off"}, Help: "auto: when its font is installed"},
			},
		})
	})
	return uitest.New(t, root, shotCols, shotRows), root
}

func hover(d *uitest.Driver, x, y int) { d.Send(tea.MouseMotionMsg{X: x, Y: y}) }
