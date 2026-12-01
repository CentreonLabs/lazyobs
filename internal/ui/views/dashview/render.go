package dashview

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CentreonLabs/lazyobs/internal/obs"
	"github.com/CentreonLabs/lazyobs/internal/obs/dashboards"
	"github.com/CentreonLabs/lazyobs/internal/obs/logs"
	"github.com/CentreonLabs/lazyobs/internal/ui/chart"
	"github.com/CentreonLabs/lazyobs/internal/ui/draw"
)

// Column widths of the list.
const (
	nameW   = 32
	folderW = 16
	periodW = 7
)

// View implements app.SignalView.
func (m *Model) View(width, height int) string {
	m.width, m.height = width, height
	if m.dash != nil {
		return m.renderBar() + "\n" + m.renderDashboard()
	}
	return m.renderBar() + "\n" + m.renderList()
}

func (m *Model) renderBar() string {
	t := m.th
	if m.filtering {
		return ansi.Truncate(t.Key.Render("filter › ")+m.input.View(), m.width, "…")
	}
	var left, right string
	if d := m.dash; d != nil {
		path := t.Dim.Render("Dashboards › ")
		if s := m.summary(d.ID); s.Folder != "" {
			path += t.Dim.Render(s.Folder + " › ")
		}
		left = path + t.PanelTitle.Render(d.Name)
		if d.Description != "" {
			left += t.Dim.Render(" — " + d.Description)
		}
		right = t.Key.Render("last "+rangeLabel(m.rng.Last)) + t.Dim.Render(" · read at "+m.readAt.In(m.location()).Format("15:04:05"))
	} else {
		left = t.Dim.Render(fmt.Sprintf("%d dashboards", len(m.all)))
		if m.filter != "" {
			left += t.Dim.Render(" · filter ") + t.Key.Render(m.filter) + t.Dim.Render(" (esc to clear)")
		}
	}
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return ansi.Truncate(left, m.width, "…")
	}
	return left + strings.Repeat(" ", gap) + right
}

// summary returns the listing entry of a dashboard (for its folder).
func (m *Model) summary(id string) dashboards.Summary {
	for _, s := range m.all {
		if s.ID == id {
			return s
		}
	}
	return dashboards.Summary{}
}

func (m *Model) panel(title, content string, w, h int, focused bool) string {
	border, titleStyle := lipgloss.NewStyle().Foreground(m.th.Subtle), m.th.PanelTitle
	if focused {
		border, titleStyle = lipgloss.NewStyle().Foreground(m.th.Accent), titleStyle.Foreground(m.th.Accent)
	}
	return draw.Panel(title, content, max(w-2, 0), max(h-2, 0), border, titleStyle)
}

func (m *Model) renderList() string {
	t := m.th
	w, h := m.width, m.bodyHeight()
	inner := max(w-2, 1)
	descW := max(inner-nameW-folderW-periodW-3, 0)
	row := func(name, folder, period, desc string) string {
		return draw.Fit(name, nameW) + " " + draw.Fit(folder, folderW) + " " + draw.Fit(period, periodW) + " " + draw.Fit(desc, descW)
	}
	lines := []string{t.Header.Render(row("NAME", "FOLDER", "RANGE", "DESCRIPTION"))}
	switch {
	case !m.listLoaded:
		lines = append(lines, t.Dim.Render("loading…"))
	case len(m.items) == 0 && m.filter != "":
		lines = append(lines, t.Dim.Render("no dashboard matches “"+m.filter+"”"))
	case len(m.items) == 0:
		lines = append(lines, t.Dim.Render("no dashboard in this organization"))
	}
	for i := m.top; i < len(m.items) && i < m.top+m.listRows(); i++ {
		d := m.items[i]
		r := row(d.Name, d.Folder, rangeLabel(defaultRange(d.Period)), d.Description)
		if i == m.cursor {
			r = t.Selected.Render(draw.Fit(r, inner))
		}
		lines = append(lines, r)
	}
	title := "Dashboards"
	if len(m.items) != len(m.all) {
		title += fmt.Sprintf(" · %d of %d", len(m.items), len(m.all))
	}
	return m.panel(title, strings.Join(lines, "\n"), w, h, true)
}

func (m *Model) renderDashboard() string {
	h := m.bodyHeight()
	tiles, total := m.tiles()
	if len(tiles) == 0 {
		msg := "loading…"
		if !m.dashLoading {
			msg = "this dashboard has no widgets"
		}
		return lipgloss.Place(m.width, h, lipgloss.Center, lipgloss.Center, m.th.Dim.Render(msg))
	}
	// Draw the tiles on a canvas as high as the dashboard, then show the
	// scrolled window of it.
	canvas := make([]string, total)
	for i := range canvas {
		canvas[i] = strings.Repeat(" ", m.width)
	}
	for i, ti := range tiles {
		if ti.y+ti.h <= m.scroll || ti.y >= m.scroll+h {
			continue // off screen
		}
		box := strings.Split(m.renderTile(ti, i == m.focus), "\n")
		draw.Overlay(canvas, box, ti.x, ti.y)
	}
	end := min(m.scroll+h, total)
	out := canvas[min(m.scroll, end):end]
	if total > h { // more below or above: say where we are
		last := len(out) - 1
		hint := m.th.Dim.Render(fmt.Sprintf(" %d%% ", 100*end/total))
		out[last] = ansi.Truncate(out[last], max(m.width-lipgloss.Width(hint), 0), "") + hint
	}
	return strings.Join(out, "\n")
}

func (m *Model) renderTile(ti tile, focused bool) string {
	w := m.dash.Widgets[ti.widget]
	d := m.data[ti.widget]
	iw, ih := max(ti.w-2, 1), max(ti.h-2, 1)
	title := w.Title
	if title == "" {
		title = untitled[w.Type]
		if title == "" {
			title = w.Type
		}
	}
	if d.loading {
		title += " …"
	}
	var content string
	switch {
	case w.Type == dashboards.TypeText:
		content = m.textContent(w, iw)
	case w.Type != dashboards.TypeGraph && w.Type != dashboards.TypeLogs:
		content = m.th.Dim.Render(wrap(fmt.Sprintf("“%s” widgets are not supported in lazyobs yet", w.Type), iw))
	case d.err != nil:
		content = m.th.ErrorText.Render(wrap(d.err.Error(), iw))
	case w.Type == dashboards.TypeGraph:
		content = m.graphContent(w, d, iw, ih)
	default:
		content = m.logsContent(w, d, iw, ih)
	}
	return m.panel(title, content, ti.w, ti.h, focused)
}

// untitled names the widgets without a title.
var untitled = map[string]string{dashboards.TypeGraph: "Graph", dashboards.TypeLogs: "Logs", dashboards.TypeText: "Text"}

func (m *Model) textContent(w dashboards.Widget, width int) string {
	var lines []string
	for i, l := range strings.Split(w.Text, "\n") {
		l = wrap(l, width)
		if i == 0 {
			l = m.th.PanelTitle.Render(l) // the first line is usually a heading
		}
		lines = append(lines, l)
	}
	return strings.Join(lines, "\n")
}

func (m *Model) graphContent(w dashboards.Widget, d widgetData, width, height int) string {
	if len(d.series) == 0 {
		if d.loading {
			return m.th.Dim.Render("loading…")
		}
		return m.th.Dim.Render("no data")
	}
	values := false // counts are drawn as rates, like the logs histogram
	for _, q := range w.Queries {
		values = values || (q.Op != "" && q.Op != dashboards.OpCount)
	}
	series := d.series
	if len(w.Queries) == 1 && w.Queries[0].GroupBy != "" {
		series = groupNames(series, w.Queries[0].GroupBy) // the query name says nothing more
	}
	out, _ := chart.Render(chart.Options{
		Width: width, Height: height, From: m.from, To: m.to, Location: m.location(),
		Series: series, Color: m.seriesColor(series), Values: values, Styles: m.th.Chart,
	})
	return out
}

// groupNames names the series of a single grouped query after their group.
func groupNames(series []obs.Series, groupBy string) []obs.Series {
	out := make([]obs.Series, len(series))
	for i, s := range series {
		if g, ok := s.Labels[groupBy]; ok && g != "" {
			s.Name = g
		}
		out[i] = s
	}
	return out
}

// seriesColor colors log levels like everywhere else, other series from the
// palette.
func (m *Model) seriesColor(series []obs.Series) func(string) color.Color {
	byName := map[string]color.Color{}
	for _, s := range series {
		if lvl, ok := s.Labels["severity_text"]; ok {
			byName[s.Name] = m.th.SeverityColor(logs.ParseSeverity(lvl))
		}
	}
	return func(name string) color.Color {
		if c, ok := byName[name]; ok {
			return c
		}
		return m.th.ColorOf(name)
	}
}

func (m *Model) logsContent(w dashboards.Widget, d widgetData, width, height int) string {
	t := m.th
	if len(d.logs) == 0 {
		if d.loading {
			return t.Dim.Render("loading…")
		}
		return t.Dim.Render(wrap("no log matches "+w.LogQuery, width))
	}
	const timeW, levelW, serviceW = 8, 5, 12
	lines := make([]string, 0, height)
	rows := height
	if d.total > int64(len(d.logs)) || d.total > int64(height) {
		rows-- // keep a line for the count
	}
	for _, r := range d.logs {
		if len(lines) == rows {
			break
		}
		line := t.Dim.Render(r.Timestamp.In(m.location()).Format("15:04:05")) + " " +
			t.Severity(r.Severity).Render(draw.Fit(r.Severity.String(), levelW)) + " "
		rest := max(width-timeW-levelW-2, 0)
		if width >= 60 {
			line += t.Key.Render(draw.Fit(r.Service, serviceW)) + " "
			rest = max(rest-serviceW-1, 0)
		}
		lines = append(lines, line+ansi.Truncate(oneLine(r.Body), rest, "…"))
	}
	if len(lines) < height && d.total > int64(len(lines)) {
		lines = append(lines, t.Dim.Render(fmt.Sprintf("%d of %d logs · enter to see them all", len(lines), d.total)))
	}
	return strings.Join(lines, "\n")
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// wrap breaks s into lines of at most width cells.
func wrap(s string, width int) string {
	return lipgloss.NewStyle().Width(max(width, 1)).Render(s)
}
