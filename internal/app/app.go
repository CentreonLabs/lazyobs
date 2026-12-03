// Package app is the root Bubble Tea model: it lays out the header, the
// active signal view and the status bar, routes messages and owns global
// keys. Signals register as SignalView implementations.
package app

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CentreonLabs/lazyobs/internal/ui/draw"
	"github.com/CentreonLabs/lazyobs/internal/ui/keys"
	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
)

// SignalView is one signal's screen (logs, traces, metrics...).
type SignalView interface {
	// Name is shown in the header tabs.
	Name() string
	Init() tea.Cmd
	Update(msg tea.Msg) (SignalView, tea.Cmd)
	// View renders the body of the screen within the given size.
	View(width, height int) string
	// Help lists the view's key bindings, grouped in columns.
	Help() [][]key.Binding
	// ShortHelp lists the few bindings shown in the status bar, which may
	// depend on the view's state.
	ShortHelp() []key.Binding
	// Capturing reports whether a text input has focus: global keys are then
	// passed to the view instead of being interpreted.
	Capturing() bool
	// Status is shown on the right of the status bar.
	Status() string
}

// Badger is implemented by views that show a short summary next to their
// header tab, such as the number of failing alerts.
type Badger interface {
	Badge() string
}

// Views also receive tea.MouseClickMsg, tea.MouseWheelMsg, tea.MouseMotionMsg
// (pointer moves, with or without a button held) and tea.MouseReleaseMsg, with coordinates relative
// to their body (0,0 is the top-left cell of the body).

// Modal is a window over the interface, such as a picker or a form: while
// it is open, it gets the key presses, clicks and pastes; other messages go
// both to it and to the views.
type Modal interface {
	// Update handles a message; returning a nil Modal closes the window.
	Update(msg tea.Msg) (Modal, tea.Cmd)
	// Box draws the window; the root centers it over the interface.
	Box(width, height int) string
}

// OpenModalMsg opens a window over the interface.
type OpenModalMsg struct{ Modal Modal }

// OpenModal returns a command opening m over the interface.
func OpenModal(m Modal) tea.Cmd { return func() tea.Msg { return OpenModalMsg{m} } }

// ExitMsg ends the program; Result tells the caller what to do next.
type ExitMsg struct{ Result any }

// Exit returns a command ending the program with result.
func Exit(result any) tea.Cmd { return func() tea.Msg { return ExitMsg{result} } }

// UpdateAvailableMsg says that a newer release of lazyobs is out.
type UpdateAvailableMsg struct{ Version, Current, Hint string }

// Tab is an entry of the header. A nil View marks a signal not available yet.
type Tab struct {
	Title string
	View  SignalView
}

// Level qualifies a notification.
type Level int

// Notification levels.
const (
	LevelInfo Level = iota
	LevelWarn
	LevelError
)

// NotifyMsg shows a message in the status bar.
type NotifyMsg struct {
	Level Level
	Text  string
}

// Notify returns a command displaying a message in the status bar.
func Notify(level Level, format string, args ...any) tea.Cmd {
	return func() tea.Msg { return NotifyMsg{Level: level, Text: fmt.Sprintf(format, args...)} }
}

// RouteMsg switches to the signal named Signal (its tab title) and delivers
// Msg to its view, e.g. to open a trace from a log.
type RouteMsg struct {
	Signal string
	Msg    tea.Msg
}

// Route returns a command routing msg to a signal.
func Route(signal string, msg tea.Msg) tea.Cmd {
	return func() tea.Msg { return RouteMsg{Signal: signal, Msg: msg} }
}

// ResizeMsg gives views the size available for their body.
type ResizeMsg struct{ Width, Height int }

// chromeHeight is the number of lines used by the header and the status bar.
const chromeHeight = 2

type clearNotifyMsg struct{ id int }

const notifyDuration = 6 * time.Second

// Model is the root model.
type Model struct {
	tabs    []Tab
	active  int
	context string // "context · org" shown in the header
	theme   *theme.Theme
	keys    keys.Global
	help    help.Model

	width, height int
	showHelp      bool

	notice   NotifyMsg
	noticeID int

	signalHits [][2]int  // header columns [from, to) of each signal tab
	startup    []tea.Cmd // notifications queued before the program starts

	modal       Modal                                                 // window over the interface, if any
	settings    func() Modal                                          // opened by ,
	contextMenu func() Modal                                          // opened by o or a click on the context
	contextHit  [2]int                                                // header columns [from, to) of the context
	newRelease  string                                                // newer release, shown in the header
	result      any                                                   // set by ExitMsg
	logo        string                                                // drawn before the name in the header
	tabTitle    string                                                // last sent to the terminal
	splash      func(width, height int, elapsed time.Duration) string // startup screen, nil once dismissed
	splashTime  time.Duration
	splashFrame time.Duration // redraw period of an animated splash, 0 when still
	splashAt    time.Duration // elapsed time drawn

	// Errors are shown in full in a popup until a key press. An error that
	// comes back by itself (live mode, refreshes) after its popup was closed
	// only goes to the status bar, until the user does something again.
	popup     []string
	dismissed map[string]bool
}

type (
	splashDoneMsg  struct{}
	splashFrameMsg struct{}
)

// New returns the root model. The first tab with a view is active.
func New(context string, th *theme.Theme, tabs ...Tab) *Model {
	m := &Model{tabs: tabs, context: context, theme: th, keys: keys.DefaultGlobal(), help: help.New(), dismissed: map[string]bool{}}
	m.help.Styles = help.DefaultStyles(th.Dark)
	for i, t := range tabs {
		if t.View != nil {
			m.active = i
			break
		}
	}
	return m
}

// Notify shows a message in the status bar once the program starts.
func (m *Model) Notify(level Level, format string, args ...any) {
	m.startup = append(m.startup, Notify(level, format, args...))
}

// SetContextMenu makes o, and a click on the context in the header, open
// the window open returns (e.g. to switch organizations).
func (m *Model) SetContextMenu(open func() Modal) { m.contextMenu = open }

// Start runs cmd when the program starts, e.g. a check in the background.
func (m *Model) Start(cmd tea.Cmd) { m.startup = append(m.startup, cmd) }

// SetSettings makes , open the window open returns.
func (m *Model) SetSettings(open func() Modal) { m.settings = open }

// Result is what ExitMsg ended the program with, nil otherwise.
func (m *Model) Result() any { return m.result }

// SetLogo draws logo (a few cells, e.g. glyphs of a symbol font) before
// the name in the header.
func (m *Model) SetLogo(logo string) { m.logo = logo }

// SetSplash shows a startup screen drawn by render over the whole terminal
// for d, or until a key press or a click. Views load meanwhile. A positive
// frame animates it: render is called again every frame with the time
// elapsed since the start.
func (m *Model) SetSplash(render func(width, height int, elapsed time.Duration) string, d, frame time.Duration) {
	m.splash, m.splashTime, m.splashFrame = render, d, frame
}

func (m *Model) nextSplashFrame() tea.Cmd {
	return tea.Tick(m.splashFrame, func(time.Time) tea.Msg { return splashFrameMsg{} })
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd {
	cmds := append([]tea.Cmd{tea.RequestBackgroundColor}, m.startup...)
	if m.splash != nil {
		cmds = append(cmds, tea.Tick(m.splashTime, func(time.Time) tea.Msg { return splashDoneMsg{} }))
		if m.splashFrame > 0 {
			cmds = append(cmds, m.nextSplashFrame())
		}
	}
	for _, t := range m.tabs {
		if t.View != nil {
			cmds = append(cmds, t.View.Init())
		}
	}
	return tea.Batch(cmds...)
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	model, cmd := m.update(msg)
	// The window title is part of the view; the tab title (the "icon name",
	// what Apple's Terminal and iTerm2 show in tabs) is sent when it changes.
	if title := m.windowTitle(); title != m.tabTitle {
		m.tabTitle = title
		cmd = tea.Batch(cmd, tea.Raw(ansi.SetIconName(title)))
	}
	return model, cmd
}

// ClearTabTitle is the sequence that gives the tab title back to the shell,
// to write once the program is over.
func ClearTabTitle() string { return ansi.SetIconName("") }

func (m *Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if cmd, handled := m.updateSplash(msg); handled {
		return m, cmd
	}
	if cmd, handled := m.updatePopup(msg); handled {
		return m, cmd
	}
	switch msg.(type) {
	case tea.KeyPressMsg, tea.MouseClickMsg:
		clear(m.dismissed) // errors following an action of the user show again
	}
	switch msg := msg.(type) {
	case OpenModalMsg:
		m.modal = msg.Modal
		return m, nil
	case ExitMsg:
		m.result = msg.Result
		return m, tea.Quit
	case UpdateAvailableMsg:
		m.newRelease = msg.Version
		return m, Notify(LevelInfo, "lazyobs %s is out (you have %s): %s", msg.Version, msg.Current, msg.Hint)
	}
	if m.modal != nil {
		cmd, handled := m.updateModal(msg)
		if handled {
			return m, cmd
		}
		// The window's answer to a message the views get too (an async
		// result) must not be lost.
		model, rest := m.updateViews(msg)
		return model, tea.Batch(cmd, rest)
	}
	return m.updateViews(msg)
}

// updateViews handles the messages of the interface itself.
func (m *Model) updateViews(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.help.SetWidth(msg.Width)
		return m, m.broadcast(ResizeMsg{Width: msg.Width, Height: max(msg.Height-chromeHeight, 1)})

	case tea.BackgroundColorMsg:
		*m.theme = *theme.New(msg.IsDark()) // views share the pointer
		m.help.Styles = help.DefaultStyles(m.theme.Dark)
		return m, nil

	case RouteMsg:
		for i, t := range m.tabs {
			if t.View != nil && strings.EqualFold(t.Title, msg.Signal) {
				m.active, m.showHelp = i, false
				return m, m.updateActive(msg.Msg)
			}
		}
		return m, Notify(LevelWarn, "%s are not available", strings.ToLower(msg.Signal))

	case NotifyMsg:
		if msg.Level == LevelError {
			m.addPopup(msg.Text)
		}
		m.noticeID++
		m.notice = msg
		id := m.noticeID
		return m, tea.Tick(notifyDuration, func(time.Time) tea.Msg { return clearNotifyMsg{id} })

	case clearNotifyMsg:
		if msg.id == m.noticeID {
			m.notice = NotifyMsg{}
		}
		return m, nil

	case tea.MouseClickMsg:
		if mouse := msg.Mouse(); mouse.Y == 0 && mouse.Button == tea.MouseLeft {
			return m, m.clickHeader(mouse.X)
		}
		if mouse, ok := m.bodyMouse(msg.Mouse()); ok {
			return m, m.updateActive(tea.MouseClickMsg(mouse))
		}
		return m, nil

	case tea.MouseWheelMsg:
		if mouse, ok := m.bodyMouse(msg.Mouse()); ok {
			return m, m.updateActive(tea.MouseWheelMsg(mouse))
		}
		return m, nil

	// Drags may end anywhere, even outside the body: always forward them.
	case tea.MouseMotionMsg:
		if mouse := msg.Mouse(); !m.showHelp {
			mouse.Y--
			return m, m.updateActive(tea.MouseMotionMsg(mouse))
		}
		return m, nil

	case tea.MouseReleaseMsg:
		if mouse := msg.Mouse(); !m.showHelp {
			mouse.Y--
			return m, m.updateActive(tea.MouseReleaseMsg(mouse))
		}
		return m, nil

	case tea.KeyPressMsg:
		if cmd, handled := m.handleGlobalKey(msg); handled {
			return m, cmd
		}
		if m.showHelp {
			return m, nil
		}
		return m, m.updateActive(msg)
	}

	// Other messages (async results, ticks) go to every view: a background
	// tab may still have requests in flight.
	return m, m.broadcast(msg)
}

// updateSplash hides the splash screen at its end or on the first key press
// or click, which does nothing else (but ctrl+c still quits).
func (m *Model) updateSplash(msg tea.Msg) (tea.Cmd, bool) {
	if m.splash == nil {
		return nil, false
	}
	switch msg := msg.(type) {
	case splashDoneMsg:
		m.splash = nil
		return nil, true
	case splashFrameMsg:
		// Frames count the time, so the animation does not skip when slow.
		m.splashAt += m.splashFrame
		if m.splashAt < m.splashTime {
			return m.nextSplashFrame(), true
		}
		return nil, true
	case tea.MouseClickMsg:
		m.splash = nil
		return nil, true
	case tea.KeyPressMsg:
		m.splash = nil
		if key.Matches(msg, m.keys.ForceQ) {
			return tea.Quit, true
		}
		return nil, true
	}
	return nil, false
}

// addPopup shows an error in the popup, unless it is already there or came
// back by itself since its popup was closed.
func (m *Model) addPopup(text string) {
	if m.dismissed[text] {
		return
	}
	for _, e := range m.popup {
		if e == text {
			return
		}
	}
	m.popup = append(m.popup, text)
}

// updatePopup closes the error popup on a key press or a click, which do
// nothing else: y copies the errors first, ctrl+c still quits.
func (m *Model) updatePopup(msg tea.Msg) (tea.Cmd, bool) {
	if len(m.popup) == 0 {
		return nil, false
	}
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, m.keys.ForceQ):
			return tea.Quit, true
		case msg.String() == "y":
			what := "error"
			if len(m.popup) > 1 {
				what = "errors"
			}
			cmd = Copy(strings.Join(m.popup, "\n\n"), what)
		}
	case tea.MouseClickMsg:
	default:
		return nil, false
	}
	for _, e := range m.popup {
		m.dismissed[e] = true
	}
	m.popup = nil
	return cmd, true
}

func (m *Model) broadcast(msg tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	for i := range m.tabs {
		if m.tabs[i].View == nil {
			continue
		}
		v, cmd := m.tabs[i].View.Update(msg)
		m.tabs[i].View = v
		cmds = append(cmds, cmd)
	}
	return tea.Batch(cmds...)
}

func (m *Model) handleGlobalKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if key.Matches(msg, m.keys.ForceQ) {
		return tea.Quit, true
	}
	if v := m.activeView(); v != nil && v.Capturing() {
		return nil, false
	}
	switch {
	case key.Matches(msg, m.keys.Help):
		m.showHelp = !m.showHelp
		return nil, true
	case m.showHelp && msg.String() == "esc":
		m.showHelp = false
		return nil, true
	case key.Matches(msg, m.keys.Quit):
		return tea.Quit, true
	case key.Matches(msg, m.keys.Contexts) && m.contextMenu != nil:
		m.showHelp = false
		m.modal = m.contextMenu()
		return nil, true
	case key.Matches(msg, m.keys.Settings) && m.settings != nil:
		m.showHelp = false
		m.modal = m.settings()
		return nil, true
	case key.Matches(msg, m.keys.Signal1, m.keys.Signal2, m.keys.Signal3, m.keys.Signal4, m.keys.Signal5):
		i := int(msg.String()[0] - '1')
		if i >= len(m.tabs) || m.tabs[i].View == nil {
			return Notify(LevelInfo, "%s are not available yet", strings.ToLower(m.tabNameAt(i))), true
		}
		m.active = i
		return nil, true
	}
	return nil, false
}

// updateModal gives msg to the open window. Input is for it alone (but
// ctrl+c still quits); other messages also go on to the views.
func (m *Model) updateModal(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if key.Matches(msg, m.keys.ForceQ) {
			return tea.Quit, true
		}
	case tea.MouseMotionMsg, tea.MouseReleaseMsg, tea.MouseWheelMsg:
		return nil, true // the window does not follow the pointer
	case tea.MouseClickMsg, tea.PasteMsg:
	default:
		var cmd tea.Cmd
		m.modal, cmd = m.modal.Update(msg)
		return cmd, false
	}
	var cmd tea.Cmd
	m.modal, cmd = m.modal.Update(msg)
	return cmd, true
}

// bodyMouse converts screen coordinates to the view body's (below the
// header). Events outside the body, or while the help is shown, are dropped.
func (m *Model) bodyMouse(mouse tea.Mouse) (tea.Mouse, bool) {
	mouse.Y-- // header line
	if m.showHelp || mouse.Y < 0 || mouse.Y >= m.height-chromeHeight {
		return mouse, false
	}
	return mouse, true
}

// clickHeader shows the signal whose tab is under column x, or opens the
// context menu.
func (m *Model) clickHeader(x int) tea.Cmd {
	if m.contextMenu != nil && x >= m.contextHit[0] && x < m.contextHit[1] {
		m.showHelp = false
		m.modal = m.contextMenu()
		return nil
	}
	for i, h := range m.signalHits {
		if x < h[0] || x >= h[1] {
			continue
		}
		if m.tabs[i].View == nil {
			return Notify(LevelInfo, "%s are not available yet", strings.ToLower(m.tabs[i].Title))
		}
		m.active, m.showHelp = i, false
		return nil
	}
	return nil
}

// Active is the index of the shown signal.
func (m *Model) Active() int { return m.active }

// SetActive shows signal i if it has a view (e.g. when restoring a session).
func (m *Model) SetActive(i int) {
	if i >= 0 && i < len(m.tabs) && m.tabs[i].View != nil {
		m.active = i
	}
}

func (m *Model) tabNameAt(i int) string {
	if i < len(m.tabs) {
		return m.tabs[i].Title
	}
	return "this signal"
}

func (m *Model) activeView() SignalView {
	if m.active < len(m.tabs) {
		return m.tabs[m.active].View
	}
	return nil
}

func (m *Model) updateActive(msg tea.Msg) tea.Cmd {
	v := m.activeView()
	if v == nil {
		return nil
	}
	v, cmd := v.Update(msg)
	m.tabs[m.active].View = v
	return cmd
}

// View implements tea.Model.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	// Clicks, wheel and pointer moves (for hover tooltips) are reported to
	// views; terminals keep shift+drag for native text selection.
	v.MouseMode = tea.MouseModeAllMotion
	v.WindowTitle = m.windowTitle()
	return v
}

// windowTitle names the terminal window (and tab) after the active signal
// and the context, with the logo when there is one.
func (m *Model) windowTitle() string {
	parts := []string{"lazyobs"}
	if m.logo != "" {
		parts[0] = m.logo + " lazyobs"
	}
	if m.active < len(m.tabs) && m.tabs[m.active].View != nil {
		parts = append(parts, m.tabs[m.active].Title)
	}
	if m.context != "" {
		parts = append(parts, m.context)
	}
	return strings.Join(parts, " — ")
}

func (m *Model) render() string {
	if m.width == 0 || m.height == 0 {
		return "" // wait for the first WindowSizeMsg
	}
	if m.splash != nil {
		return m.splash(m.width, m.height, m.splashAt)
	}
	header := m.renderHeader()
	status := m.renderStatus()
	bodyHeight := max(m.height-chromeHeight, 1)

	var body string
	switch v := m.activeView(); {
	case m.showHelp:
		body = m.renderHelp(bodyHeight)
	case v != nil:
		body = v.View(m.width, bodyHeight)
	}
	body = lipgloss.NewStyle().Width(m.width).Height(bodyHeight).MaxHeight(bodyHeight).Render(body)
	screen := lipgloss.JoinVertical(lipgloss.Left, header, body, status)
	if m.modal != nil {
		lines := strings.Split(screen, "\n")
		box := strings.Split(m.modal.Box(m.width, m.height), "\n")
		x := max((m.width-ansi.StringWidth(box[0]))/2, 0)
		y := max((m.height-len(box))/2, 0)
		draw.Overlay(lines, box, x, y)
		screen = strings.Join(lines, "\n")
	}
	if len(m.popup) > 0 {
		lines := strings.Split(screen, "\n")
		box := m.renderPopup()
		x := max((m.width-ansi.StringWidth(box[0]))/2, 0)
		y := max((m.height-len(box))/2, 0)
		draw.Overlay(lines, box, x, y)
		screen = strings.Join(lines, "\n")
	}
	return screen
}

// renderPopup draws the pending errors in a box, at most 100 cells wide.
func (m *Model) renderPopup() []string {
	t := m.theme
	width := max(min(m.width-6, 100), 20)
	title := "Error"
	if len(m.popup) > 1 {
		title = fmt.Sprintf("%d errors", len(m.popup))
	}
	rows := []string{t.ErrorText.Bold(true).Render("✗ " + title), ""}
	for i, e := range m.popup {
		if i > 0 {
			rows = append(rows, "")
		}
		wrapped := lipgloss.NewStyle().Width(width).Render(e)
		for _, l := range strings.Split(wrapped, "\n") {
			rows = append(rows, strings.TrimRight(l, " "))
		}
	}
	rows = append(rows, "", t.Key.Render("y")+t.Dim.Render(" copy · any other key to close"))
	if limit := m.height - 2; len(rows) > limit && limit > 3 { // keep the footer
		rows = append(rows[:limit-2], t.Dim.Render("…"), rows[len(rows)-1])
	}
	return draw.Boxed(rows, lipgloss.NewStyle().Foreground(t.Error))
}

func (m *Model) renderHeader() string {
	t := m.theme
	name := " lazyobs "
	if m.logo != "" {
		name = " " + m.logo + " lazyobs "
	}
	parts := []string{t.Title.Render(name)}
	x := lipgloss.Width(parts[0])
	m.signalHits = m.signalHits[:0]
	for i, tab := range m.tabs {
		label := fmt.Sprintf("%d %s", i+1, tab.Title)
		var part string
		switch {
		case tab.View == nil:
			part = t.Disabled.Render(label)
		case i == m.active:
			part = t.ActiveTab.Render(label)
		default:
			part = t.Tab.Render(label)
		}
		if b, ok := tab.View.(Badger); ok {
			if badge := b.Badge(); badge != "" {
				part += badge + " "
			}
		}
		w := lipgloss.Width(part)
		m.signalHits = append(m.signalHits, [2]int{x, x + w})
		x += w
		parts = append(parts, part)
	}
	left := lipgloss.JoinHorizontal(lipgloss.Top, parts...)
	label := m.context
	if m.contextMenu != nil {
		label += " ▾" // it opens a menu
	}
	right := t.Dim.Render(label + " ")
	badge := ""
	if m.newRelease != "" {
		badge = t.Key.Render("↑ "+m.newRelease) + "  "
	}
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(badge) - lipgloss.Width(right)
	if gap < 1 {
		m.contextHit = [2]int{}
		return ansi.Truncate(left, m.width, "…")
	}
	m.contextHit = [2]int{m.width - lipgloss.Width(right), m.width}
	return left + strings.Repeat(" ", gap) + badge + right
}

func (m *Model) renderStatus() string {
	t := m.theme
	var left string
	switch m.notice.Level {
	case LevelError:
		left = t.ErrorText.Render("✗ " + m.notice.Text)
	case LevelWarn:
		left = t.WarnText.Render("! " + m.notice.Text)
	default:
		left = t.StatusBar.Render(m.notice.Text)
	}
	if m.notice.Text == "" {
		left = m.help.ShortHelpView(m.shortHelp())
	}
	var right string
	if v := m.activeView(); v != nil {
		right = v.Status()
	}
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		left = ansi.Truncate(left, max(m.width-lipgloss.Width(right)-1, 0), "…")
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right
}

func (m *Model) shortHelp() []key.Binding {
	var b []key.Binding
	if v := m.activeView(); v != nil {
		b = append(b, v.ShortHelp()...)
	}
	return append(b, m.keys.ShortHelp()...)
}

func (m *Model) renderHelp(height int) string {
	groups := m.keys.FullHelp()
	if v := m.activeView(); v != nil {
		groups = append(v.Help(), groups...)
	}
	h := m.help
	h.ShowAll = true
	content := lipgloss.JoinVertical(lipgloss.Left,
		m.theme.Title.Render("Keyboard and mouse shortcuts"),
		"",
		h.FullHelpView(groups),
		"",
		m.theme.Dim.Render("Press ? or esc to close."),
	)
	return lipgloss.Place(m.width, height, lipgloss.Center, lipgloss.Center, content)
}
