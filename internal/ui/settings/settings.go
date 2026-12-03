// Package settings is the settings window: the current organization (API
// URL, token, removal) and the preferences of lazyobs (startup animation,
// logo). Every change is saved at once. It opens over the interface
// (app.Modal).
package settings

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/ui/connect"
	"github.com/CentreonLabs/lazyobs/internal/ui/draw"
	"github.com/CentreonLabs/lazyobs/internal/ui/inputs"
	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
)

// Org is the open organization, as saved in the configuration.
type Org struct {
	Name, Org, URL string
	TokenWhere     string // e.g. "macOS Keychain"
}

// Choice is a setting with a few values, changed in place.
type Choice struct {
	Key, Label string
	Values     []string // the first one is the default
	Value      string
	Help       string
}

// Options configures the window.
type Options struct {
	Theme *theme.Theme
	// Org is the open organization; nil for the demo or an organization
	// given by environment variables.
	Org        *Org
	DefaultURL string
	Choices    []Choice
	// SetChoice saves a choice.
	SetChoice func(key, value string) error
	// SetURL saves the API URL of the organization and reopens it.
	SetURL func(url string) tea.Cmd
	// TokenForm returns the form replacing the token; once done, Reopen
	// opens the organization again with it, telling where it is.
	TokenForm func() *connect.Model
	Reopen    func(where string) tea.Cmd
	// Remove forgets the organization (after a confirmation).
	Remove func() tea.Cmd
}

const (
	itemURL = iota
	itemToken
	itemRemove
	orgItems
)

// Model is the window.
type Model struct {
	opts    Options
	cursor  int
	editing bool
	input   textinput.Model
	confirm bool // asking whether to remove the organization
	form    *connect.Model
	status  string
	failed  bool
}

var _ app.Modal = (*Model)(nil)

// New returns the settings window.
func New(opts Options) *Model {
	in := inputs.New()
	in.SetWidth(46)
	m := &Model{opts: opts, input: in}
	if opts.Org == nil {
		m.cursor = orgItems
	}
	return m
}

func (m *Model) items() int { return orgItems + len(m.opts.Choices) }

func (m *Model) usable(i int) bool { return i >= orgItems || m.opts.Org != nil }

// Update implements app.Modal.
func (m *Model) Update(msg tea.Msg) (app.Modal, tea.Cmd) {
	if m.form != nil {
		switch msg := msg.(type) {
		case connect.DoneMsg:
			return nil, m.opts.Reopen(msg.Where)
		case connect.CancelMsg:
			m.form = nil
			return m, nil
		}
		return m, m.form.Update(msg)
	}
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		if p, ok := msg.(tea.PasteMsg); ok && m.editing {
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(p)
			return m, cmd
		}
		return m, nil
	}
	switch {
	case m.editing:
		return m.onEditKey(k)
	case m.confirm:
		m.confirm = false
		if k.String() == "y" {
			return nil, m.opts.Remove()
		}
		m.say("kept", false)
		return m, nil
	}
	switch k.String() {
	case "esc", "q", ",":
		return nil, nil
	case "j", "down", "tab":
		m.move(1)
	case "k", "up", "shift+tab":
		m.move(-1)
	case "right", "l":
		m.cycle(1)
	case "left", "h":
		m.cycle(-1)
	case "enter", "space":
		return m.activate()
	}
	return m, nil
}

func (m *Model) move(d int) {
	for range m.items() {
		m.cursor = (m.cursor + d + m.items()) % m.items()
		if m.usable(m.cursor) {
			return
		}
	}
}

func (m *Model) say(s string, failed bool) { m.status, m.failed = s, failed }

func (m *Model) activate() (app.Modal, tea.Cmd) {
	switch m.cursor {
	case itemURL:
		m.editing = true
		m.input.SetValue(m.opts.Org.URL)
		m.input.Placeholder = m.opts.DefaultURL
		m.input.CursorEnd()
		return m, m.input.Focus()
	case itemToken:
		m.form = m.opts.TokenForm()
		return m, m.form.Init()
	case itemRemove:
		m.confirm = true
		return m, nil
	}
	m.cycle(1)
	return m, nil
}

func (m *Model) cycle(d int) {
	i := m.cursor - orgItems
	if i < 0 || i >= len(m.opts.Choices) {
		return
	}
	c := &m.opts.Choices[i]
	pos := 0
	for j, v := range c.Values {
		if v == c.Value {
			pos = j
		}
	}
	next := c.Values[(pos+d+len(c.Values))%len(c.Values)]
	value := next
	if next == c.Values[0] {
		value = "" // the default: removed from the configuration
	}
	if err := m.opts.SetChoice(c.Key, value); err != nil {
		m.say(err.Error(), true)
		return
	}
	c.Value = next
	m.say(c.Label+": "+next+" (saved)", false)
}

func (m *Model) onEditKey(k tea.KeyPressMsg) (app.Modal, tea.Cmd) {
	switch k.String() {
	case "esc":
		m.editing = false
		m.input.Blur()
		return m, nil
	case "enter":
		url := strings.TrimRight(strings.TrimSpace(m.input.Value()), "/")
		if url != "" && !strings.HasPrefix(url, "https://") {
			m.say("the API URL must start with https://", true)
			return m, nil
		}
		m.editing = false
		m.input.Blur()
		if url == m.opts.Org.URL {
			return m, nil
		}
		return nil, m.opts.SetURL(url)
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(k)
	return m, cmd
}

// Box implements app.Modal.
func (m *Model) Box(width, _ int) string {
	if m.form != nil {
		return m.form.Box(width)
	}
	t := m.opts.Theme
	const labelW = 20
	row := func(i int, label, value string) string {
		marker := "  "
		style := lipgloss.NewStyle()
		if i == m.cursor {
			marker, style = t.Key.Render("› "), t.Key
		}
		if !m.usable(i) {
			style = t.Dim
		}
		return marker + style.Render(draw.Fit(label, labelW)) + value
	}
	rows := []string{t.Title.Render("Settings"), ""}
	if o := m.opts.Org; o != nil {
		rows = append(rows, t.PanelTitle.Render("Organization "+o.Name)+t.Dim.Render("  "+o.Org), "")
		url := o.URL
		if url == "" {
			url = m.opts.DefaultURL + t.Dim.Render(" (default)")
		}
		if m.editing {
			url = m.input.View()
		}
		rows = append(rows,
			row(itemURL, "API URL", url),
			row(itemToken, "API token", t.Dim.Render("in the "+o.TokenWhere+" · enter to replace")),
			row(itemRemove, "Remove", t.Dim.Render("forget this organization and its token")),
		)
	} else {
		rows = append(rows, t.Dim.Render("The demo, or an organization set by environment"), t.Dim.Render("variables, has no settings of its own."))
	}
	rows = append(rows, "", t.PanelTitle.Render("lazyobs"), "")
	for i, c := range m.opts.Choices {
		value := c.Value
		if value == "" {
			value = c.Values[0]
		}
		rows = append(rows, row(orgItems+i, c.Label, t.Key.Render("‹ ")+value+t.Key.Render(" ›")+t.Dim.Render("  "+c.Help)))
	}
	rows = append(rows, "")
	switch {
	case m.confirm:
		rows = append(rows, t.WarnText.Render("Remove "+m.opts.Org.Name+" and its token? y to confirm, any other key to keep it"))
	case m.status != "" && m.failed:
		rows = append(rows, t.ErrorText.Render(m.status))
	case m.status != "":
		rows = append(rows, t.Dim.Render(m.status))
	case m.editing:
		rows = append(rows, t.Dim.Render("enter save · esc cancel · empty for the default"))
	default:
		rows = append(rows, t.Dim.Render("enter change · ←/→ choose · esc close"))
	}
	return strings.Join(draw.Boxed(rows, lipgloss.NewStyle().Foreground(t.Accent)), "\n")
}
