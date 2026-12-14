package resourcesview

import (
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/obs/resources"
)

func (m *Model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	k := m.keys
	switch {
	case key.Matches(msg, k.Details):
		m.detailOpen = !m.detailOpen
		m.scrollToCursor()
		return m.fetchDetails()
	case key.Matches(msg, k.Close):
		switch {
		case m.detailOpen:
			m.detailOpen = false
		case m.filter != "":
			m.filter = ""
			m.applyFilters(m.Selected().Key())
		}
		m.scrollToCursor()
	case key.Matches(msg, k.Filter):
		m.filtering = true
		m.input.SetValue(m.filter)
		m.input.Placeholder = "part of a host, service or output"
		m.input.CursorEnd()
		return m.input.Focus()
	case key.Matches(msg, k.Scope):
		m.scope = resources.All - m.scope // problems <-> all
		return tea.Batch(m.load(), m.schedule())
	case key.Matches(msg, k.Unhandled):
		m.unhandledOnly = !m.unhandledOnly
		m.applyFilters(m.Selected().Key())
		return m.fetchDetails()
	case key.Matches(msg, k.Refresh):
		clear(m.details)
		return tea.Batch(m.load(), m.schedule(), m.fetchDetails())
	case key.Matches(msg, k.Copy):
		if r := m.Selected(); r.Name != "" {
			return app.Copy(r.FullName()+": "+strings.TrimSpace(r.Output), "output")
		}
	case key.Matches(msg, k.UTC):
		m.utc = !m.utc
	default:
		return m.moveCursor(msg)
	}
	return nil
}

func (m *Model) updateFilter(msg tea.KeyPressMsg) tea.Cmd {
	k := m.keys
	switch {
	case key.Matches(msg, k.Cancel), key.Matches(msg, k.Submit):
		m.filtering = false
		m.input.Blur()
		return m.fetchDetails()
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	// Filter as you type: the list is local.
	m.filter = strings.TrimSpace(m.input.Value())
	m.applyFilters(m.Selected().Key())
	return cmd
}

func (m *Model) moveCursor(msg tea.KeyPressMsg) tea.Cmd {
	k, rows := m.keys, max(m.listRows(), 1)
	prev := m.cursor
	switch {
	case key.Matches(msg, k.Down):
		m.cursor++
	case key.Matches(msg, k.Up):
		m.cursor--
	case key.Matches(msg, k.Top):
		m.cursor = 0
	case key.Matches(msg, k.Bottom):
		m.cursor = len(m.items) - 1
	case key.Matches(msg, k.HalfDown):
		m.cursor += rows / 2
	case key.Matches(msg, k.HalfUp):
		m.cursor -= rows / 2
	case key.Matches(msg, k.PageDown):
		m.cursor += rows
	case key.Matches(msg, k.PageUp):
		m.cursor -= rows
	default:
		return nil
	}
	m.cursor = min(max(m.cursor, 0), max(len(m.items)-1, 0))
	m.scrollToCursor()
	if m.cursor != prev {
		return m.fetchDetails()
	}
	return nil
}

func (m *Model) scrollToCursor() {
	rows := max(m.listRows(), 1)
	if m.cursor < m.top {
		m.top = m.cursor
	}
	if m.cursor >= m.top+rows {
		m.top = m.cursor - rows + 1
	}
	m.top = min(max(m.top, 0), max(len(m.items)-rows, 0))
}

// Mouse: a click selects a resource, a click on the selected one toggles its
// details; the wheel moves the selection.
func (m *Model) onClick(mouse tea.Mouse) tea.Cmd {
	if mouse.Button != tea.MouseLeft {
		return nil
	}
	l := m.layout()
	row := mouse.Y - l.listTop
	if mouse.X >= l.listW || row < 0 || row >= l.listRows || m.top+row >= len(m.items) {
		return nil
	}
	if i := m.top + row; i == m.cursor {
		m.detailOpen = !m.detailOpen
	} else {
		m.cursor = i
	}
	m.scrollToCursor()
	return m.fetchDetails()
}

func (m *Model) onWheel(mouse tea.Mouse) {
	switch mouse.Button {
	case tea.MouseWheelDown:
		m.cursor = min(m.cursor+1, max(len(m.items)-1, 0))
	case tea.MouseWheelUp:
		m.cursor = max(m.cursor-1, 0)
	default:
		return
	}
	m.scrollToCursor()
}

func itoa(n int) string { return strconv.Itoa(n) }

// since renders how long ago t was, coarsely.
func since(t, now time.Time) string {
	if t.IsZero() {
		return "—"
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return itoa(max(int(d.Seconds()), 0)) + "s"
	case d < time.Hour:
		return itoa(int(d.Minutes())) + "m"
	case d < 48*time.Hour:
		return itoa(int(d.Hours())) + "h"
	}
	return itoa(int(d.Hours()/24)) + "d"
}
