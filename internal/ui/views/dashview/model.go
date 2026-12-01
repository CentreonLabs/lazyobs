// Package dashview is the dashboards screen: the list of the organization's
// dashboards, and a dashboard's widgets (graphs, log lists, text) laid out
// like on the platform, as far as the terminal width allows.
package dashview

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/obs"
	"github.com/CentreonLabs/lazyobs/internal/obs/dashboards"
	"github.com/CentreonLabs/lazyobs/internal/obs/logs"
	"github.com/CentreonLabs/lazyobs/internal/ui/inputs"
	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
)

const (
	requestTimeout = 30 * time.Second
	// DefaultRefresh is how often an open dashboard with a relative time
	// range is read again.
	DefaultRefresh = time.Minute
	// maxLogRows bounds the logs read for a log list widget.
	maxLogRows = 100
)

// Options configures the view.
type Options struct {
	Source dashboards.Reader
	// Logs reads the logs of the log list widgets.
	Logs  obs.Searcher[logs.Record]
	Theme *theme.Theme
	// OpenLogs shows the logs matching query over rng (in the logs signal).
	OpenLogs func(query string, rng obs.TimeRange) tea.Cmd
	Refresh  time.Duration // DefaultRefresh when zero
	Now      func() time.Time
	// After schedules msg after d (tea.Tick when nil); tests replace it.
	After func(d time.Duration, msg tea.Msg) tea.Cmd
}

// Model is the dashboards view.
type Model struct {
	id   uint64
	opts Options
	th   *theme.Theme
	keys keyMap

	width, height int

	// The list of dashboards.
	all, items  []dashboards.Summary
	listLoaded  bool
	listLoading bool
	listReq     int
	cursor, top int
	filter      string
	filtering   bool
	input       textinput.Model

	// The open dashboard, if any.
	dash        *dashboards.Dashboard
	dashLoading bool
	dashReq     int
	openID      string // being opened, or to open once the list is read (session)
	rng         obs.TimeRange
	keepRange   bool      // the next dashboard keeps rng (restored session)
	from, to    time.Time // the range of the data shown
	data        map[int]widgetData
	dataGen     int
	readAt      time.Time
	focus       int // index in the tiles, in reading order
	scroll      int // first line shown
	tickGen     int

	utc bool
}

// widgetData is what a widget shows, once read.
type widgetData struct {
	loading bool
	err     error
	series  []obs.Series
	logs    []logs.Record
	total   int64
}

var _ app.SignalView = (*Model)(nil)

var nextViewID atomic.Uint64

// New returns the dashboards view.
func New(opts Options) *Model {
	if opts.Refresh <= 0 {
		opts.Refresh = DefaultRefresh
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.After == nil {
		opts.After = func(d time.Duration, msg tea.Msg) tea.Cmd {
			return tea.Tick(d, func(time.Time) tea.Msg { return msg })
		}
	}
	return &Model{id: nextViewID.Add(1), opts: opts, th: opts.Theme, keys: defaultKeys(), input: inputs.New(), data: map[int]widgetData{}}
}

type owner struct{ view uint64 }

type (
	listMsg struct {
		owner
		id    int
		items []dashboards.Summary
		err   error
	}
	dashMsg struct {
		owner
		id   int
		dash dashboards.Dashboard
		err  error
	}
	widgetMsg struct {
		owner
		gen    int
		widget int
		data   widgetData
	}
	tickMsg struct {
		owner
		gen int
	}
)

// Name implements app.SignalView.
func (m *Model) Name() string { return "Dashboards" }

// Capturing implements app.SignalView.
func (m *Model) Capturing() bool { return m.filtering }

// Init implements app.SignalView.
func (m *Model) Init() tea.Cmd { return m.loadList() }

func (m *Model) loadList() tea.Cmd {
	m.listReq++
	m.listLoading = true
	id, src, view := m.listReq, m.opts.Source, m.id
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		items, err := src.Dashboards(ctx)
		return listMsg{owner: owner{view}, id: id, items: items, err: err}
	}
}

// open reads a dashboard and then its widgets' data.
func (m *Model) open(id string) tea.Cmd {
	m.dashReq++
	m.dashLoading, m.openID = true, id
	req, src, view := m.dashReq, m.opts.Source, m.id
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		d, err := src.Dashboard(ctx, id)
		return dashMsg{owner: owner{view}, id: req, dash: d, err: err}
	}
}

// schedule plans the next refresh; a new generation cancels older ticks.
func (m *Model) schedule() tea.Cmd {
	m.tickGen++
	return m.opts.After(m.opts.Refresh, tickMsg{owner: owner{m.id}, gen: m.tickGen})
}

// Update implements app.SignalView.
func (m *Model) Update(msg tea.Msg) (app.SignalView, tea.Cmd) {
	switch msg := msg.(type) {
	case app.ResizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.scrollToCursor()
		m.scrollToFocus()
	case listMsg:
		if msg.view == m.id && msg.id == m.listReq {
			return m, m.onList(msg)
		}
	case dashMsg:
		if msg.view == m.id && msg.id == m.dashReq {
			return m, m.onDashboard(msg)
		}
	case widgetMsg:
		if msg.view == m.id && msg.gen == m.dataGen {
			m.data[msg.widget] = msg.data
		}
	case tickMsg:
		if msg.view == m.id && msg.gen == m.tickGen && m.dash != nil && m.rng.IsRelative() {
			return m, tea.Batch(m.fetchData(), m.schedule())
		}
	case tea.MouseClickMsg:
		return m, m.onClick(msg.Mouse())
	case tea.MouseWheelMsg:
		m.onWheel(msg.Mouse())
	case tea.KeyPressMsg:
		if m.filtering {
			return m, m.updateFilter(msg)
		}
		if m.dash != nil {
			return m, m.handleDashboardKey(msg)
		}
		return m, m.handleListKey(msg)
	}
	return m, nil
}

func (m *Model) onList(msg listMsg) tea.Cmd {
	m.listLoading = false
	if msg.err != nil {
		return app.Notify(app.LevelError, "could not read the dashboards: %v", msg.err)
	}
	selected := m.Selected().ID
	m.all, m.listLoaded = msg.items, true
	m.applyFilter(selected)
	if m.openID != "" && m.dash == nil && !m.dashLoading { // restored session
		for i, d := range m.items {
			if d.ID == m.openID {
				m.cursor = i
				m.scrollToCursor()
				return m.open(d.ID)
			}
		}
		m.openID = ""
	}
	return nil
}

func (m *Model) onDashboard(msg dashMsg) tea.Cmd {
	m.dashLoading = false
	if msg.err != nil {
		m.openID = ""
		return app.Notify(app.LevelError, "could not read the dashboard: %v", msg.err)
	}
	d := msg.dash
	reopened := m.dash != nil && m.dash.ID == d.ID
	m.dash = &d
	if !reopened {
		m.focus, m.scroll = 0, 0
		if !m.keepRange {
			m.rng = obs.Last(defaultRange(d.Period))
		}
	}
	m.keepRange = false
	return tea.Batch(m.fetchData(), m.schedule())
}

// fetchData reads the data of every widget over the current range.
func (m *Model) fetchData() tea.Cmd {
	if m.dash == nil {
		return nil
	}
	m.dataGen++
	m.readAt = m.opts.Now()
	m.from, m.to = m.rng.Resolve(m.readAt)
	gen, view, from, to := m.dataGen, m.id, m.from, m.to
	var cmds []tea.Cmd
	for i, w := range m.dash.Widgets {
		var fetch func(ctx context.Context) widgetData
		switch w.Type {
		case dashboards.TypeGraph:
			fetch = m.graphFetcher(w, from, to)
		case dashboards.TypeLogs:
			fetch = m.logsFetcher(w, from, to)
		default:
			continue
		}
		old := m.data[i]
		old.loading = true
		m.data[i] = old // keep showing the previous data while loading
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
			defer cancel()
			return widgetMsg{owner: owner{view}, gen: gen, widget: i, data: fetch(ctx)}
		})
	}
	return tea.Batch(cmds...)
}

func (m *Model) graphFetcher(w dashboards.Widget, from, to time.Time) func(context.Context) widgetData {
	src, step := m.opts.Source, stepFor(to.Sub(from))
	return func(ctx context.Context) widgetData {
		results := make([][]obs.Series, len(w.Queries))
		errs := make([]error, len(w.Queries))
		var wg sync.WaitGroup
		for i, q := range w.Queries {
			wg.Go(func() { results[i], errs[i] = src.Metrics(ctx, q, from, to, step) })
		}
		wg.Wait()
		var d widgetData
		for i := range w.Queries {
			if errs[i] != nil {
				d.err = errs[i]
				continue
			}
			d.series = append(d.series, results[i]...)
		}
		if len(d.series) > 0 {
			d.err = nil // show what could be read
		}
		return d
	}
}

func (m *Model) logsFetcher(w dashboards.Widget, from, to time.Time) func(context.Context) widgetData {
	src := m.opts.Logs
	return func(ctx context.Context) widgetData {
		if src == nil {
			return widgetData{err: errNoLogs}
		}
		page, err := src.Search(ctx, obs.Query{Text: w.LogQuery, Range: obs.Between(from, to), Limit: maxLogRows})
		return widgetData{err: err, logs: page.Items, total: page.Total}
	}
}

var errNoLogs = errors.New("no log source")

// Steps of the graphs: about stepPoints points over the range.
const stepPoints = 120

var steps = []time.Duration{
	10 * time.Second, 30 * time.Second, time.Minute, 5 * time.Minute, 10 * time.Minute, 15 * time.Minute,
	30 * time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour,
}

func stepFor(span time.Duration) time.Duration {
	for _, s := range steps {
		if span/s <= stepPoints {
			return s
		}
	}
	return steps[len(steps)-1]
}

// Time ranges offered by the range key.
var ranges = []time.Duration{
	15 * time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour, 7 * 24 * time.Hour,
}

// rangeLabel names a duration in hours up to two days (24h rather than 1d,
// like the range key offers them).
func rangeLabel(d time.Duration) string {
	if d > 0 && d <= 48*time.Hour && d%time.Hour == 0 {
		return strconv.Itoa(int(d/time.Hour)) + "h"
	}
	return obs.FormatDuration(d)
}

// defaultRange is the period of a dashboard, an hour when it has none.
func defaultRange(p time.Duration) time.Duration {
	if p <= 0 {
		return time.Hour
	}
	return p
}

// applyFilter rebuilds the shown list, keeping the selected dashboard.
func (m *Model) applyFilter(selected string) {
	needle := strings.ToLower(strings.TrimSpace(m.filter))
	m.items = m.items[:0]
	for _, d := range m.all {
		if needle == "" || strings.Contains(strings.ToLower(d.Name+" "+d.Folder+" "+d.Description), needle) {
			m.items = append(m.items, d)
		}
	}
	m.cursor = min(m.cursor, max(len(m.items)-1, 0))
	for i, d := range m.items {
		if d.ID == selected {
			m.cursor = i
			break
		}
	}
	m.scrollToCursor()
}

// Selected returns the selected dashboard of the list.
func (m *Model) Selected() dashboards.Summary {
	if m.cursor < 0 || m.cursor >= len(m.items) {
		return dashboards.Summary{}
	}
	return m.items[m.cursor]
}

// Status implements app.SignalView.
func (m *Model) Status() string {
	if (m.listLoading && !m.listLoaded) || m.dashLoading {
		return m.th.Dim.Render("loading…")
	}
	return ""
}

// Help implements app.SignalView.
func (m *Model) Help() [][]key.Binding { return m.keys.help() }

// ShortHelp implements app.SignalView.
func (m *Model) ShortHelp() []key.Binding {
	k := m.keys
	switch {
	case m.filtering:
		return []key.Binding{k.Submit, k.Cancel}
	case m.dash != nil:
		return []key.Binding{
			short(k.Next, "widget"), short(k.Open, "logs"), short(k.Back, "dashboards"),
			short(k.Range, "range "+rangeLabel(m.rng.Last)), k.Refresh,
		}
	}
	return []key.Binding{short(k.Down, "dashboard"), short(k.Open, "open"), k.Filter}
}

func short(b key.Binding, desc string) key.Binding {
	b.SetHelp(b.Help().Key, desc)
	return b
}

func (m *Model) location() *time.Location {
	if m.utc {
		return time.UTC
	}
	return time.Local
}
