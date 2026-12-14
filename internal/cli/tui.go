package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CentreonLabs/lazyobs/internal/api"
	tui "github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/config"
	"github.com/CentreonLabs/lazyobs/internal/obs"
	"github.com/CentreonLabs/lazyobs/internal/obs/alerts"
	"github.com/CentreonLabs/lazyobs/internal/obs/dashboards"
	"github.com/CentreonLabs/lazyobs/internal/obs/logs"
	"github.com/CentreonLabs/lazyobs/internal/obs/traces"
	"github.com/CentreonLabs/lazyobs/internal/session"
	"github.com/CentreonLabs/lazyobs/internal/source/fake"
	"github.com/CentreonLabs/lazyobs/internal/source/remote"
	"github.com/CentreonLabs/lazyobs/internal/ui/splash"
	"github.com/CentreonLabs/lazyobs/internal/ui/tabset"
	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
	"github.com/CentreonLabs/lazyobs/internal/ui/views/alertsview"
	"github.com/CentreonLabs/lazyobs/internal/ui/views/dashview"
	"github.com/CentreonLabs/lazyobs/internal/ui/views/logsview"
	"github.com/CentreonLabs/lazyobs/internal/ui/views/tracesview"
	"github.com/CentreonLabs/lazyobs/internal/version"
)

// tuiOptions are the flags of the root command.
type tuiOptions struct {
	demo      bool
	fresh     bool // ignore the saved session
	noSplash  bool
	splash    string // overrides the splash setting of the configuration
	notice    string // shown in the status bar once started
	demoInfra bool   // the demo of a Centreon Infra Monitoring platform
	reopened  bool   // after a switch of organization
	query     string
	rng       string
}

// splashFrame is the redraw period of the startup animations.
const splashFrame = 50 * time.Millisecond

// logSource is what the logs view needs from a backend.
type logSource interface {
	obs.Searcher[logs.Record]
	obs.Histogrammer
	obs.Breakdowner
}

// traceSource is what the traces view needs from a backend.
type traceSource interface {
	obs.Searcher[traces.Trace]
	obs.Histogrammer
	traces.Fetcher
	traces.TopologyReader
}

// Signal tab titles, also used to route between them.
const (
	signalLogs       = "Logs"
	signalTraces     = "Traces"
	signalAlerts     = "Alerts"
	signalDashboards = "Dashboards"
)

// switchTo is how a session ends when the user picks another organization
// (or the demo): lazyobs opens it right away.
type switchTo struct {
	context string
	demo    bool
	onboard bool   // no organization left: ask for one
	notice  string // shown once reopened
}

func (a *app) runTUI(ctx context.Context, opts tuiOptions) error {
	for {
		if !opts.demo && a.needsOnboarding() {
			switch outcome, err := a.onboard(ctx); {
			case err != nil:
				return err
			case outcome == onboardQuit:
				return nil
			case outcome == onboardDemo:
				opts.demo = true
			}
		}
		next, err := a.runSession(ctx, opts)
		if err != nil || next == nil {
			return err
		}
		// The picked organization is now the current context: drop what
		// the command line pinned, and the animation.
		a.overrides.Context, a.overrides.Org, a.overrides.URL = "", "", ""
		opts = tuiOptions{demo: next.demo, noSplash: true, notice: next.notice, reopened: true}
	}
}

// runSession runs the interface on one organization (or the demo) until the
// user quits, or picks another one.
func (a *app) runSession(ctx context.Context, opts tuiOptions) (*switchTo, error) {
	rng := logsview.DefaultRange
	if opts.rng != "" {
		var err error
		if rng, err = obs.ParseTimeRange(opts.rng, time.Local); err != nil {
			return nil, err
		}
	}

	var (
		src        logSource
		tsrc       traceSource
		asrc       alerts.Reader
		dsrc       dashboards.Reader
		fields     obs.FieldSuggester
		translator obs.QueryTranslator
		label      string
		sessionKey string // what the saved session belongs to
	)
	if opts.demoInfra {
		return a.runInfraSession(ctx, opts, nil)
	}
	current := ""
	if opts.demo {
		seed := uint64(time.Now().UnixNano()) //nolint:gosec // seed only
		f, ft := fake.NewLogs(seed, nil), fake.NewTraces(seed, nil)
		f.Latency, ft.Latency = 150*time.Millisecond, 150*time.Millisecond
		fa := fake.NewAlerts(fake.NewLogs(seed, nil), nil)
		fa.Latency = 150 * time.Millisecond
		asrc = fa
		fd := fake.NewDashboards(fake.NewLogs(seed, nil))
		fd.Latency = 150 * time.Millisecond
		dsrc = fd
		src, tsrc, fields, translator, label, sessionKey = f, ft, f, fake.Translator{}, "demo data", "demo"
	} else {
		r, err := a.resolve(ctx)
		if err != nil {
			return nil, err
		}
		if r.Kind == config.KindInfra {
			return a.runInfraSession(ctx, opts, r)
		}
		client, err := api.New(r.URL, r.Org, r.Token)
		if err != nil {
			return nil, err
		}
		src, tsrc, asrc = remote.NewLogs(client, nil), remote.NewTraces(client, nil), remote.NewAlerts(client)
		dsrc = remote.NewDashboards(client)
		translator = remote.NewTranslator(client, nil)
		fields = remote.NewFields(client)
		label, current = r.Org, r.Context
		sessionKey = "org:" + r.Org + "@" + r.URL
		if r.Context != "" {
			label = fmt.Sprintf("%s · %s", r.Context, r.Org)
			sessionKey = "context:" + r.Context
		}
	}

	th := theme.New(true) // refined once the terminal reports its background
	logOpts, traceOpts := linkSignals(
		logsview.Options{Source: src, Histogram: src, Breakdown: src, Fields: fields, Translator: translator, Theme: th},
		tracesview.Options{Source: tsrc, Histogram: tsrc, Fetcher: tsrc, Topology: tsrc, Theme: th},
	)
	alertOpts := alertsview.Options{Source: asrc, Theme: th, OpenLogs: traceOpts.OpenLogs}
	dashOpts := dashview.Options{Source: dsrc, Logs: src, Theme: th, OpenLogs: traceOpts.OpenLogs}
	store := session.Store{Path: session.DefaultPath(a.env.Getenv)}
	tracesKey, alertsKey, dashKey := sessionKey+"#traces", sessionKey+"#alerts", sessionKey+"#dashboards"

	// Reopen the last session unless the command line asks for a new search.
	var (
		logTabs, traceTabs     []tabset.Child
		alertsView             = alertsview.New(alertOpts)
		dashView               = dashview.New(dashOpts)
		logActive, traceActive int
		signal                 int
		notice                 string
		noticeLevel            = tui.LevelInfo
	)
	if !opts.fresh && opts.query == "" && opts.rng == "" {
		saved, ok, err := store.Load(sessionKey)
		switch {
		case err != nil:
			notice, noticeLevel = fmt.Sprintf("could not restore the last session: %v", err), tui.LevelWarn
		case ok:
			logTabs, logActive = restoreTabs(saved, func(s logsview.State) tabset.Child { return logsview.Restore(logOpts, s) })
			signal = saved.Signal
			if savedTraces, ok, _ := store.Load(tracesKey); ok {
				traceTabs, traceActive = restoreTabs(savedTraces, func(s tracesview.State) tabset.Child { return tracesview.Restore(traceOpts, s) })
			}
			if savedAlerts, ok, _ := store.Load(alertsKey); ok && len(savedAlerts.Tabs) > 0 {
				var st alertsview.State
				if json.Unmarshal(savedAlerts.Tabs[0], &st) == nil {
					alertsView = alertsview.Restore(alertOpts, st)
				}
			}
			if savedDash, ok, _ := store.Load(dashKey); ok && len(savedDash.Tabs) > 0 {
				var st dashview.State
				if json.Unmarshal(savedDash.Tabs[0], &st) == nil {
					dashView = dashview.Restore(dashOpts, st)
				}
			}
			if n := len(logTabs) + len(traceTabs); n > 0 {
				notice = fmt.Sprintf("restored %d tab%s from the last session · start with --fresh to begin anew", n, plural(n))
			}
		}
	}
	if len(logTabs) == 0 {
		logOpts.Query, logOpts.Range = opts.query, rng
		logTabs = []tabset.Child{logsview.New(logOpts)}
	}
	if len(traceTabs) == 0 {
		traceTabs = []tabset.Child{tracesview.New(traceOpts)}
	}

	logsSet := tabset.NewWithTabs(signalLogs, th, logTabs, logActive)
	tracesSet := tabset.NewWithTabs(signalTraces, th, traceTabs, traceActive)
	root := tui.New(label, th,
		tui.Tab{Title: signalLogs, View: logsSet},
		tui.Tab{Title: signalTraces, View: tracesSet},
		tui.Tab{Title: signalAlerts, View: alertsView},
		tui.Tab{Title: signalDashboards, View: dashView},
		tui.Tab{Title: "Metrics"},
	)
	root.SetActive(signal)
	if notice != "" {
		root.Notify(noticeLevel, "%s", notice)
	}
	runErr := a.runRoot(ctx, root, th, opts, store, current)

	// Save even after an interrupt: the state is in memory either way.
	logState := snapshotTabs(logsSet, (*logsview.Model).Snapshot)
	logState.Signal = root.Active()
	for _, err := range []error{
		store.Save(sessionKey, logState),
		store.Save(tracesKey, snapshotTabs(tracesSet, (*tracesview.Model).Snapshot)),
		saveView(store, alertsKey, alertsView.Snapshot()),
		saveView(store, dashKey, dashView.Snapshot()),
	} {
		if err != nil {
			fmt.Fprintln(a.err, "warning: could not save the session:", err)
			break
		}
	}
	return endSession(root, runErr)
}

// runRoot runs the interface of a session: what every kind of platform
// shares (logo, update check, organization list, settings, startup
// animation, notices), then the program itself.
func (a *app) runRoot(ctx context.Context, root *tui.Model, th *theme.Theme, opts tuiOptions, store session.Store, current string) error {
	cfg, _, err := config.ReadFile(a.configPath())
	if err != nil {
		cfg = nil
	}
	if cfg != nil && hostLogoFont(a.env.Getenv, cfg.LogoFont) {
		root.SetLogo(logoGlyphs)
	}
	if !opts.reopened { // once per run
		if cmd := updateCheck(ctx, version.Version, a.updateCheckEnabled(cfg), store, time.Now(), latestRelease); cmd != nil {
			root.Start(cmd)
		}
	}
	root.SetContextMenu(a.orgPicker(th, current, opts.demo))
	root.SetSettings(a.settingsWindow(ctx, th, current))
	if anim, ok, err := a.pickSplash(opts, store); err != nil {
		return err
	} else if ok {
		tip := splash.Tips[rand.IntN(len(splash.Tips))] //nolint:gosec // not for security
		root.SetSplash(func(w, h int, at time.Duration) string {
			return anim.Frame(th, w, h, version.Version, tip, at)
		}, anim.Length, splashFrame)
	}
	if opts.notice != "" {
		root.Notify(tui.LevelInfo, "%s", opts.notice)
	}
	_, err = tea.NewProgram(root, tea.WithContext(ctx)).Run()
	fmt.Fprint(os.Stdout, tui.ClearTabTitle()) // Bubble Tea clears the window title only
	return err
}

// endSession tells what follows a session: an error, another organization,
// or nothing (quit).
func endSession(root *tui.Model, runErr error) (*switchTo, error) {
	if runErr != nil && !errors.Is(runErr, tea.ErrProgramKilled) && !errors.Is(runErr, tea.ErrInterrupted) {
		return nil, runErr
	}
	if next, ok := root.Result().(switchTo); ok {
		return &next, nil
	}
	return nil, nil
}

// linkSignals lets each view open the other signal: a log's trace in a new
// traces tab, a trace's logs in a new logs tab.
func linkSignals(l logsview.Options, t tracesview.Options) (logsview.Options, tracesview.Options) {
	l.OpenTrace = func(traceID string, at time.Time) tea.Cmd {
		return tui.Route(signalTraces, tabset.NewTabMsg{Build: func(cur tabset.Child) tabset.Child {
			return cur.(*tracesview.Model).TraceTab(traceID, at)
		}})
	}
	t.OpenLogs = func(query string, rng obs.TimeRange) tea.Cmd {
		return tui.Route(signalLogs, tabset.NewTabMsg{Build: func(cur tabset.Child) tabset.Child {
			return cur.(*logsview.Model).NewSearch(query, rng)
		}})
	}
	return l, t
}

// restoreTabs rebuilds the saved tabs of a signal, skipping any that cannot be read.
func restoreTabs[S any](saved session.Session, build func(S) tabset.Child) (tabs []tabset.Child, active int) {
	active = saved.Active
	for i, raw := range saved.Tabs {
		var s S
		if err := json.Unmarshal(raw, &s); err != nil {
			if i < saved.Active {
				active--
			}
			continue
		}
		tabs = append(tabs, build(s))
	}
	return tabs, active
}

// snapshotTabs saves the tabs of a signal whose views are of type V.
func snapshotTabs[V tabset.Child, S any](t *tabset.Model, snapshot func(V) S) session.Session {
	s := session.Session{Active: t.Active()}
	for _, tab := range t.Tabs() {
		if v, ok := tab.(V); ok {
			if b, err := json.Marshal(snapshot(v)); err == nil {
				s.Tabs = append(s.Tabs, b)
			}
		}
	}
	return s
}

// saveView saves the state of a signal shown without tabs, as a single tab.
func saveView[S any](store session.Store, key string, state S) error {
	b, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return store.Save(key, session.Session{Tabs: []json.RawMessage{b}})
}

func plural(n int) string {
	if n > 1 {
		return "s"
	}
	return ""
}
