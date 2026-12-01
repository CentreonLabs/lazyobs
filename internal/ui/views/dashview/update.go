package dashview

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/obs"
	"github.com/CentreonLabs/lazyobs/internal/obs/dashboards"
)

func (m *Model) handleListKey(msg tea.KeyPressMsg) tea.Cmd {
	k := m.keys
	switch {
	case key.Matches(msg, k.Open):
		if d := m.Selected(); d.ID != "" {
			return m.open(d.ID)
		}
	case key.Matches(msg, k.Back):
		if m.filter != "" {
			m.filter = ""
			m.applyFilter(m.Selected().ID)
		}
	case key.Matches(msg, k.Filter):
		m.filtering = true
		m.input.SetValue(m.filter)
		m.input.Placeholder = "part of a dashboard name"
		m.input.CursorEnd()
		return m.input.Focus()
	case key.Matches(msg, k.Refresh):
		return m.loadList()
	case key.Matches(msg, k.Up):
		m.cursor--
	case key.Matches(msg, k.Down):
		m.cursor++
	case key.Matches(msg, k.Top):
		m.cursor = 0
	case key.Matches(msg, k.Bottom):
		m.cursor = len(m.items) - 1
	case key.Matches(msg, k.HalfDown, k.PageDown):
		m.cursor += max(m.listRows()/2, 1)
	case key.Matches(msg, k.HalfUp, k.PageUp):
		m.cursor -= max(m.listRows()/2, 1)
	}
	m.scrollToCursor()
	return nil
}

func (m *Model) handleDashboardKey(msg tea.KeyPressMsg) tea.Cmd {
	k := m.keys
	tiles, _ := m.tiles()
	switch {
	case key.Matches(msg, k.Back):
		m.close()
	case key.Matches(msg, k.Open):
		return m.openLogs()
	case key.Matches(msg, k.Next, k.Down):
		m.focus++
	case key.Matches(msg, k.Prev, k.Up):
		m.focus--
	case key.Matches(msg, k.Top):
		m.focus = 0
	case key.Matches(msg, k.Bottom):
		m.focus = len(tiles) - 1
	case key.Matches(msg, k.HalfDown, k.PageDown):
		m.scroll += max(m.bodyHeight()/2, 1)
		m.clampScroll()
		return nil
	case key.Matches(msg, k.HalfUp, k.PageUp):
		m.scroll -= max(m.bodyHeight()/2, 1)
		m.clampScroll()
		return nil
	case key.Matches(msg, k.Range):
		return m.cycleRange()
	case key.Matches(msg, k.Refresh):
		return tea.Batch(m.open(m.dash.ID), m.schedule())
	case key.Matches(msg, k.Copy):
		if q := widgetQuery(m.focusedWidget()); q != "" {
			return app.Copy(q, "query")
		}
	case key.Matches(msg, k.UTC):
		m.utc = !m.utc
	}
	m.focus = min(max(m.focus, 0), max(len(tiles)-1, 0))
	m.scrollToFocus()
	return nil
}

// close goes back to the list.
func (m *Model) close() {
	m.dash, m.openID = nil, ""
	m.dashReq++ // drop a dashboard still loading
	m.dataGen++
	m.tickGen++
	m.data = map[int]widgetData{}
}

func (m *Model) cycleRange() tea.Cmd {
	next := ranges[0]
	for _, r := range ranges {
		if r > m.rng.Last {
			next = r
			break
		}
	}
	m.rng = obs.Last(next)
	return tea.Batch(m.fetchData(), m.schedule())
}

func (m *Model) focusedWidget() dashboards.Widget {
	tiles, _ := m.tiles()
	if m.dash == nil || m.focus < 0 || m.focus >= len(tiles) {
		return dashboards.Widget{}
	}
	return m.dash.Widgets[tiles[m.focus].widget]
}

// widgetQuery is the log query behind a widget: the first query of a graph.
func widgetQuery(w dashboards.Widget) string {
	switch {
	case w.Type == dashboards.TypeLogs:
		return w.LogQuery
	case len(w.Queries) > 0 && (w.Queries[0].Datasource == "" || w.Queries[0].Datasource == dashboards.DatasourceLogs):
		return w.Queries[0].Query
	}
	return ""
}

// openLogs shows the logs of the focused widget over the dashboard range.
func (m *Model) openLogs() tea.Cmd {
	w := m.focusedWidget()
	q := widgetQuery(w)
	if q == "" || m.opts.OpenLogs == nil {
		return app.Notify(app.LevelInfo, "this widget has no log query")
	}
	return m.opts.OpenLogs(strings.TrimSpace(q), m.rng)
}

func (m *Model) updateFilter(msg tea.KeyPressMsg) tea.Cmd {
	k := m.keys
	switch {
	case key.Matches(msg, k.Cancel):
		m.filtering = false
		m.input.Blur()
		return nil
	case key.Matches(msg, k.Submit):
		m.filtering = false
		m.input.Blur()
		m.filter = strings.TrimSpace(m.input.Value())
		m.applyFilter(m.Selected().ID)
		return nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return cmd
}

// bodyHeight is the height available below the bar.
func (m *Model) bodyHeight() int { return max(m.height-1, 1) }

// listRows is the number of dashboards shown: the panel less its borders
// and column header.
func (m *Model) listRows() int { return max(m.bodyHeight()-3, 1) }

func (m *Model) scrollToCursor() {
	m.cursor = min(max(m.cursor, 0), max(len(m.items)-1, 0))
	rows := m.listRows()
	if m.cursor < m.top {
		m.top = m.cursor
	}
	if m.cursor >= m.top+rows {
		m.top = m.cursor - rows + 1
	}
	m.top = min(max(m.top, 0), max(len(m.items)-rows, 0))
}

// tiles lays out the open dashboard for the current width.
func (m *Model) tiles() ([]tile, int) {
	if m.dash == nil {
		return nil, 0
	}
	return layout(m.dash.Widgets, max(m.width, 1))
}

// scrollToFocus scrolls so that the focused widget shows, top first.
func (m *Model) scrollToFocus() {
	tiles, _ := m.tiles()
	if m.focus < 0 || m.focus >= len(tiles) {
		return
	}
	t, h := tiles[m.focus], m.bodyHeight()
	if t.y+t.h > m.scroll+h {
		m.scroll = t.y + t.h - h
	}
	if t.y < m.scroll {
		m.scroll = t.y
	}
	m.clampScroll()
}

func (m *Model) clampScroll() {
	_, total := m.tiles()
	m.scroll = min(max(m.scroll, 0), max(total-m.bodyHeight(), 0))
}

// Mouse: in the list, a click selects a dashboard and a click on the selected
// one opens it; in a dashboard, a click focuses a widget and the wheel
// scrolls.
func (m *Model) onClick(mouse tea.Mouse) tea.Cmd {
	if mouse.Button != tea.MouseLeft {
		return nil
	}
	if m.dash == nil {
		row := mouse.Y - 3 // bar, top border, column header
		if row < 0 || row >= m.listRows() || m.top+row >= len(m.items) {
			return nil
		}
		if i := m.top + row; i != m.cursor {
			m.cursor = i
			return nil
		}
		return m.open(m.Selected().ID)
	}
	y := mouse.Y - 1 + m.scroll
	tiles, _ := m.tiles()
	for i, t := range tiles {
		if mouse.X >= t.x && mouse.X < t.x+t.w && y >= t.y && y < t.y+t.h {
			m.focus = i
			return nil
		}
	}
	return nil
}

func (m *Model) onWheel(mouse tea.Mouse) {
	delta := 0
	switch mouse.Button {
	case tea.MouseWheelDown:
		delta = 1
	case tea.MouseWheelUp:
		delta = -1
	default:
		return
	}
	if m.dash == nil {
		m.cursor += delta
		m.scrollToCursor()
		return
	}
	m.scroll += 3 * delta
	m.clampScroll()
}
