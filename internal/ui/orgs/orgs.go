// Package orgs is the organization picker: the organizations saved in the
// configuration, to switch to another one, add one, or try the demo. It
// opens over the interface (app.Modal).
package orgs

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/ui/connect"
	"github.com/CentreonLabs/lazyobs/internal/ui/draw"
	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
)

// Entry is a saved organization (a context of the configuration).
type Entry struct {
	Name, Org, URL string
	Infra          bool // a Centreon Infra Monitoring platform
}

// Options configures the picker.
type Options struct {
	Theme   *theme.Theme
	Entries []Entry
	// Current is the name of the open organization; Demo tells that the demo
	// is open instead.
	Current string
	Demo    bool
	// NewForm returns the form adding an organization.
	NewForm func() *connect.Model
	// Switch opens the organization named name, Added one just added (its
	// token kept in where), OpenDemo the demo.
	Switch   func(name string) tea.Cmd
	Added    func(name, org, where string) tea.Cmd
	OpenDemo func() tea.Cmd
}

// Model is the picker.
type Model struct {
	opts   Options
	cursor int
	form   *connect.Model
	// Where the box was drawn, to map clicks.
	boxX, boxY, firstRow int
}

var _ app.Modal = (*Model)(nil)

// New returns the picker, on the open organization.
func New(opts Options) *Model {
	m := &Model{opts: opts}
	for i, e := range opts.Entries {
		if !opts.Demo && e.Name == opts.Current {
			m.cursor = i
		}
	}
	if opts.Demo {
		m.cursor = m.demoRow()
	}
	return m
}

// Rows: the organizations, then "add", then the demo.
func (m *Model) addRow() int  { return len(m.opts.Entries) }
func (m *Model) demoRow() int { return len(m.opts.Entries) + 1 }
func (m *Model) rows() int    { return len(m.opts.Entries) + 2 }

// Update implements app.Modal.
func (m *Model) Update(msg tea.Msg) (app.Modal, tea.Cmd) {
	if m.form != nil {
		switch msg := msg.(type) {
		case connect.DoneMsg:
			// Saved and made current: open it.
			return nil, m.opts.Added(msg.Name, msg.Org, msg.Where)
		case connect.CancelMsg:
			m.form = nil
			return m, nil
		}
		return m, m.form.Update(msg)
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc", "q", "o":
			return nil, nil
		case "j", "down", "tab":
			m.cursor = (m.cursor + 1) % m.rows()
		case "k", "up", "shift+tab":
			m.cursor = (m.cursor - 1 + m.rows()) % m.rows()
		case "a", "+":
			return m, m.openForm()
		case "enter", "space":
			return m.choose(m.cursor)
		}
	case tea.MouseClickMsg:
		mouse := msg.Mouse()
		row := mouse.Y - m.boxY - m.firstRow
		if mouse.Button == tea.MouseLeft && row >= 0 && row < m.rows() {
			m.cursor = row
			return m.choose(row)
		}
	}
	return m, nil
}

func (m *Model) openForm() tea.Cmd {
	m.form = m.opts.NewForm()
	return m.form.Init()
}

func (m *Model) choose(row int) (app.Modal, tea.Cmd) {
	switch {
	case row == m.addRow():
		return m, m.openForm()
	case row == m.demoRow():
		if m.opts.Demo {
			return nil, nil
		}
		return nil, m.opts.OpenDemo()
	}
	e := m.opts.Entries[row]
	if !m.opts.Demo && e.Name == m.opts.Current {
		return nil, nil // already open
	}
	return nil, m.opts.Switch(e.Name)
}

// Box implements app.Modal.
func (m *Model) Box(width, height int) string {
	if m.form != nil {
		return m.form.Box(width)
	}
	t := m.opts.Theme
	nameW, orgW := 4, 3
	for _, e := range m.opts.Entries {
		nameW, orgW = max(nameW, len(e.Name)), max(orgW, len(e.Org))
	}
	rows := []string{t.Title.Render("Organizations"), ""}
	m.firstRow = 1 + len(rows) // the box border, then the rows
	line := func(i int, mark, text string) string {
		s := mark + " " + text
		if i == m.cursor {
			// Inner colors would cut the highlight short: plain text.
			return t.Selected.Render(ansi.Strip(s))
		}
		return s
	}
	for i, e := range m.opts.Entries {
		mark := " "
		if !m.opts.Demo && e.Name == m.opts.Current {
			mark = t.Key.Render("●")
		}
		org := e.Org
		if e.Infra {
			org = "infra"
		}
		text := draw.Fit(e.Name, nameW) + "  " + t.Dim.Render(draw.Fit(org, orgW))
		if e.URL != "" {
			text += t.Dim.Render("  " + e.URL)
		}
		rows = append(rows, line(i, mark, text))
	}
	rows = append(rows, line(m.addRow(), t.Key.Render("+"), "Add an organization"))
	demoMark := " "
	if m.opts.Demo {
		demoMark = t.Key.Render("●")
	}
	rows = append(rows, line(m.demoRow(), demoMark, "Demo data "+t.Dim.Render("(no account needed)")))
	rows = append(rows, "", t.Dim.Render(strings.Join([]string{"enter open", "a add", "esc close"}, " · ")))
	box := draw.Boxed(rows, lipgloss.NewStyle().Foreground(t.Accent))
	m.boxX = (width - lipgloss.Width(box[0])) / 2
	m.boxY = max((height-len(box))/2, 0)
	return strings.Join(box, "\n")
}
