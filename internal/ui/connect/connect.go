// Package connect is the form that connects lazyobs to an organization: its
// code and an API token, checked against the platform before they are
// saved. It runs alone at the first start and over the interface to add an
// organization.
package connect

import (
	"context"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/CentreonLabs/lazyobs/internal/secret"
	"github.com/CentreonLabs/lazyobs/internal/ui/draw"
	"github.com/CentreonLabs/lazyobs/internal/ui/inputs"
	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
)

// Request is what the user entered.
type Request struct {
	Name  string // of the context, the organization code by default
	URL   string // of the API, the default one when empty
	Org   string
	Token secret.String
}

// Options configures the form.
type Options struct {
	Theme      *theme.Theme
	DefaultURL string
	// Exists tells whether a context name is taken.
	Exists func(name string) bool
	// Connect checks the request against the platform and saves it; it
	// returns where the token went (e.g. "macOS Keychain").
	Connect func(ctx context.Context, r Request) (where string, err error)
	// Cancellable forms close with esc; OfferDemo adds ctrl+d for the demo.
	Cancellable, OfferDemo bool
	// TokenStore says where the token goes ("the macOS Keychain", "a file
	// only you can read..."), so that the form tells the truth.
	TokenStore string
	// Prefill fills the form, e.g. to replace the token of an organization
	// (its token is ignored): the token field then has the focus.
	Prefill *Request
}

// DoneMsg is sent once the organization is checked and saved.
type DoneMsg struct {
	Name, Org, Where string
}

// CancelMsg is sent when the user closes the form.
type CancelMsg struct{}

// DemoMsg is sent when the user would rather try the demo.
type DemoMsg struct{}

type resultMsg struct {
	form  uint64
	where string
	err   error
}

const (
	fieldOrg = iota
	fieldToken
	fieldName
	fieldURL
	fields
)

const (
	inputWidth     = 44
	connectTimeout = 30 * time.Second
)

var (
	orgRe  = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,50}$`)
	nameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

var nextFormID atomic.Uint64

// Model is the form.
type Model struct {
	id     uint64
	opts   Options
	inputs [fields]textinput.Model
	focus  int
	busy   bool
	err    string
}

// New returns the form, focused on the organization code.
func New(opts Options) *Model {
	m := &Model{id: nextFormID.Add(1), opts: opts}
	for i := range m.inputs {
		in := inputs.New()
		in.SetWidth(inputWidth)
		m.inputs[i] = in
	}
	m.inputs[fieldOrg].Placeholder = "my-org"
	m.inputs[fieldOrg].CharLimit = 50
	m.inputs[fieldToken].Placeholder = "paste the API token"
	m.inputs[fieldToken].EchoMode = textinput.EchoPassword
	m.inputs[fieldToken].EchoCharacter = '•'
	m.inputs[fieldName].Placeholder = "the organization code"
	m.inputs[fieldURL].Placeholder = opts.DefaultURL
	m.inputs[fieldOrg].Focus()
	if p := opts.Prefill; p != nil {
		m.inputs[fieldOrg].SetValue(p.Org)
		m.inputs[fieldName].SetValue(p.Name)
		m.inputs[fieldURL].SetValue(p.URL)
		m.move(fieldToken - fieldOrg)
	}
	return m
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd { return textinput.Blink }

// Update handles a message; the form ends with DoneMsg, CancelMsg or DemoMsg.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case resultMsg:
		if msg.form != m.id {
			return nil
		}
		m.busy = false
		if msg.err != nil {
			m.err = msg.err.Error()
			return nil
		}
		r := m.request()
		return func() tea.Msg { return DoneMsg{Name: r.Name, Org: r.Org, Where: msg.where} }
	case tea.KeyPressMsg:
		return m.onKey(msg)
	case tea.PasteMsg:
		in, cmd := m.inputs[m.focus].Update(msg)
		m.inputs[m.focus] = in
		return cmd
	}
	return nil
}

func (m *Model) onKey(msg tea.KeyPressMsg) tea.Cmd {
	if m.busy {
		return nil // checking: wait
	}
	switch msg.String() {
	case "esc":
		if m.opts.Cancellable {
			return func() tea.Msg { return CancelMsg{} }
		}
		return nil
	case "ctrl+d":
		if m.opts.OfferDemo {
			return func() tea.Msg { return DemoMsg{} }
		}
		return nil
	case "tab", "down":
		m.move(1)
		return nil
	case "shift+tab", "up":
		m.move(-1)
		return nil
	case "enter":
		if m.focus == fieldOrg && m.inputs[fieldToken].Value() == "" {
			m.move(1)
			return nil
		}
		return m.submit()
	}
	m.err = ""
	in, cmd := m.inputs[m.focus].Update(msg)
	m.inputs[m.focus] = in
	return cmd
}

func (m *Model) move(d int) {
	m.inputs[m.focus].Blur()
	m.focus = (m.focus + d + fields) % fields
	m.inputs[m.focus].Focus()
}

func (m *Model) request() Request {
	r := Request{
		Org:   strings.TrimSpace(m.inputs[fieldOrg].Value()),
		Token: secret.New(strings.TrimSpace(m.inputs[fieldToken].Value())),
		Name:  strings.TrimSpace(m.inputs[fieldName].Value()),
		URL:   strings.TrimRight(strings.TrimSpace(m.inputs[fieldURL].Value()), "/"),
	}
	if r.Name == "" {
		r.Name = r.Org
	}
	return r
}

// check validates the request locally, and focuses the field at fault.
func (m *Model) check(r Request) string {
	fail := func(field int, msg string) string {
		m.inputs[m.focus].Blur()
		m.focus = field
		m.inputs[field].Focus()
		return msg
	}
	switch {
	case !orgRe.MatchString(r.Org):
		return fail(fieldOrg, "the organization code is 1 to 50 letters, digits, '-' or '_'")
	case r.Token.IsZero():
		return fail(fieldToken, "the API token is missing")
	case !nameRe.MatchString(r.Name):
		return fail(fieldName, "the name is letters, digits, '.', '_' or '-'")
	case r.URL != "" && !strings.HasPrefix(r.URL, "https://"):
		return fail(fieldURL, "the API URL must start with https://")
	case m.opts.Exists != nil && m.opts.Exists(r.Name):
		return fail(fieldName, "an organization is already saved as “"+r.Name+"”: give this one another name")
	}
	return ""
}

func (m *Model) submit() tea.Cmd {
	r := m.request()
	if m.err = m.check(r); m.err != "" {
		return nil
	}
	m.busy = true
	id, connect := m.id, m.opts.Connect
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
		defer cancel()
		where, err := connect(ctx, r)
		return resultMsg{form: id, where: where, err: err}
	}
}

// Busy reports whether the organization is being checked.
func (m *Model) Busy() bool { return m.busy }

// Box renders the form in a box, without placing it.
func (m *Model) Box(maxWidth int) string {
	t := m.opts.Theme
	labels := [fields]string{"Organization", "API token", "Name", "API URL"}
	rows := []string{
		t.Title.Render("Connect to a Centreon organization"),
		"",
		t.Dim.Render("Use an API token of the organization: ask one of its"),
		t.Dim.Render("administrators if you have none."),
		"",
	}
	for i, label := range labels {
		marker := "  "
		style := t.Dim
		if i == m.focus {
			marker, style = t.Key.Render("› "), t.Key
		}
		if i == fieldName {
			rows = append(rows, "", t.Dim.Render("Optional"))
		}
		rows = append(rows, marker+style.Render(draw.Fit(label, 13))+m.inputs[i].View())
	}
	rows = append(rows, "")
	switch {
	case m.busy:
		rows = append(rows, t.Dim.Render("checking the organization…"))
	case m.err != "":
		for _, l := range strings.Split(lipgloss.NewStyle().Width(min(maxWidth-6, 70)).Render(m.err), "\n") {
			rows = append(rows, t.ErrorText.Render(strings.TrimRight(l, " ")))
		}
	default:
		store := m.opts.TokenStore
		if store == "" {
			store = "the system keychain"
		}
		rows = append(rows, t.Dim.Render("The token goes to "+store+", never into the configuration."))
	}
	hints := []string{"enter connect", "tab next field"}
	if m.opts.Cancellable {
		hints = append(hints, "esc cancel")
	}
	if m.opts.OfferDemo {
		hints = append(hints, "ctrl+d try the demo")
	}
	rows = append(rows, "", t.Dim.Render(strings.Join(hints, " · ")))
	return strings.Join(draw.Boxed(rows, lipgloss.NewStyle().Foreground(t.Accent)), "\n")
}

// View renders the form centered in width×height.
func (m *Model) View(width, height int) string {
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, m.Box(width))
}
