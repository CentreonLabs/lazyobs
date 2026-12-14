// Package resourcesview is the screen of a Centreon Infra Monitoring
// platform: hosts and services worst first, refreshed periodically, and the
// details of one.
package resourcesview

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/obs/resources"
	"github.com/CentreonLabs/lazyobs/internal/ui/inputs"
	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
)

const (
	requestTimeout = 30 * time.Second
	// DefaultRefresh is how often the resources are read again; the
	// platform checks them every few minutes.
	DefaultRefresh = 30 * time.Second
)

// Options configures the view.
type Options struct {
	Source  resources.Reader
	Theme   *theme.Theme
	Refresh time.Duration // DefaultRefresh when zero
	Now     func() time.Time
	// After schedules msg after d (tea.Tick when nil); tests replace it.
	After func(d time.Duration, msg tea.Msg) tea.Cmd
}

// Model is the resources view.
type Model struct {
	id   uint64
	opts Options
	th   *theme.Theme
	keys keyMap

	width, height int

	scope     resources.Scope
	all       []resources.Resource // as read, worst first
	items     []resources.Resource // after the filters
	truncated bool
	version   string
	loaded    bool
	loading   bool
	err       error
	readAt    time.Time
	reqID     int
	tickGen   int

	cursor, top int

	filter        string
	unhandledOnly bool
	filtering     bool
	input         textinput.Model

	detailOpen bool
	details    map[string]detailEntry // by resource key
	// restoreKey is the resource to select once read (session).
	restoreKey string

	utc bool
}

type detailEntry struct {
	details resources.Details
	err     error
	loading bool
}

var _ app.SignalView = (*Model)(nil)

var nextViewID atomic.Uint64

// New returns the resources view, on the problems.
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
	return &Model{
		id: nextViewID.Add(1), opts: opts, th: opts.Theme, keys: defaultKeys(), input: inputs.New(),
		details: map[string]detailEntry{},
	}
}

type owner struct{ view uint64 }

type (
	overviewMsg struct {
		owner
		id       int
		overview resources.Overview
		err      error
	}
	detailsMsg struct {
		owner
		key     string
		details resources.Details
		err     error
	}
	tickMsg struct {
		owner
		gen int
	}
)

// Name implements app.SignalView.
func (m *Model) Name() string { return "Resources" }

// Capturing implements app.SignalView.
func (m *Model) Capturing() bool { return m.filtering }

// Init implements app.SignalView.
func (m *Model) Init() tea.Cmd { return tea.Batch(m.load(), m.schedule()) }

func (m *Model) load() tea.Cmd {
	m.reqID++
	m.loading = true
	id, src, view, scope := m.reqID, m.opts.Source, m.id, m.scope
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		ov, err := src.Resources(ctx, scope)
		return overviewMsg{owner: owner{view}, id: id, overview: ov, err: err}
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
	case overviewMsg:
		if msg.view == m.id && msg.id == m.reqID {
			return m, m.onOverview(msg)
		}
	case detailsMsg:
		if msg.view == m.id {
			return m, m.onDetails(msg)
		}
	case tickMsg:
		if msg.view == m.id && msg.gen == m.tickGen {
			// Details change with the checks: read them again too.
			clear(m.details)
			return m, tea.Batch(m.load(), m.schedule())
		}
	case tea.MouseClickMsg:
		return m, m.onClick(msg.Mouse())
	case tea.MouseWheelMsg:
		m.onWheel(msg.Mouse())
		return m, m.fetchDetails()
	case tea.KeyPressMsg:
		if m.filtering {
			return m, m.updateFilter(msg)
		}
		return m, m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) onOverview(msg overviewMsg) tea.Cmd {
	m.loading = false
	if msg.err != nil {
		m.err = msg.err
		return app.Notify(app.LevelError, "could not read the resources: %v", msg.err)
	}
	selected := m.Selected().Key()
	if m.restoreKey != "" {
		selected, m.restoreKey = m.restoreKey, ""
	}
	m.err, m.loaded, m.readAt = nil, true, m.opts.Now()
	m.all, m.truncated, m.version = msg.overview.Resources, msg.overview.Truncated, msg.overview.Version
	m.applyFilters(selected)
	return m.fetchDetails()
}

// applyFilters rebuilds the shown list, keeping the selected resource.
func (m *Model) applyFilters(selected string) {
	needle := strings.ToLower(strings.TrimSpace(m.filter))
	m.items = m.items[:0]
	for _, r := range m.all {
		if m.unhandledOnly && (!r.Problem() || r.Handled()) {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(r.FullName()+" "+r.Output), needle) {
			continue
		}
		m.items = append(m.items, r)
	}
	m.cursor = min(m.cursor, max(len(m.items)-1, 0))
	for i, r := range m.items {
		if r.Key() == selected {
			m.cursor = i
			break
		}
	}
	m.scrollToCursor()
}

// Selected returns the selected resource, or a zero one when the list is empty.
func (m *Model) Selected() resources.Resource {
	if m.cursor < 0 || m.cursor >= len(m.items) {
		return resources.Resource{}
	}
	return m.items[m.cursor]
}

// fetchDetails loads the details of the selected resource when shown.
func (m *Model) fetchDetails() tea.Cmd {
	r := m.Selected()
	if !m.detailOpen || r.Name == "" {
		return nil
	}
	k := r.Key()
	if _, ok := m.details[k]; ok {
		return nil
	}
	m.details[k] = detailEntry{loading: true}
	src, view := m.opts.Source, m.id
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		d, err := src.Details(ctx, r)
		return detailsMsg{owner: owner{view}, key: k, details: d, err: err}
	}
}

func (m *Model) onDetails(msg detailsMsg) tea.Cmd {
	m.details[msg.key] = detailEntry{details: msg.details, err: msg.err}
	if msg.err != nil {
		delete(m.details, msg.key) // retry on the next refresh
		return app.Notify(app.LevelError, "could not read the resource: %v", msg.err)
	}
	return nil
}

// Status implements app.SignalView.
func (m *Model) Status() string {
	if m.loading && !m.loaded {
		return m.th.Dim.Render("loading…")
	}
	return ""
}

// Badge implements app.Badger: the unhandled problems, by severity.
func (m *Model) Badge() string {
	var bad, warn int
	for _, r := range m.all {
		if !r.Problem() || r.Handled() {
			continue
		}
		if r.Severity <= 1 {
			bad++
		} else {
			warn++
		}
	}
	var parts []string
	if bad > 0 {
		parts = append(parts, m.th.ErrorText.Bold(true).Render("●"+itoa(bad)))
	}
	if warn > 0 {
		parts = append(parts, m.th.WarnText.Render("●"+itoa(warn)))
	}
	return strings.Join(parts, " ")
}

// Help implements app.SignalView.
func (m *Model) Help() [][]key.Binding { return m.keys.help() }

// ShortHelp implements app.SignalView.
func (m *Model) ShortHelp() []key.Binding {
	k := m.keys
	if m.filtering {
		return []key.Binding{k.Submit, k.Cancel}
	}
	details := short(k.Details, "details")
	if m.detailOpen {
		details = short(k.Close, "hide details")
	}
	scope := short(k.Scope, "all resources")
	if m.scope == resources.All {
		scope = short(k.Scope, "problems only")
	}
	unhandled := short(k.Unhandled, "unhandled only")
	if m.unhandledOnly {
		unhandled = short(k.Unhandled, "handled too")
	}
	return []key.Binding{short(k.Down, "resource"), details, k.Filter, scope, unhandled}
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
