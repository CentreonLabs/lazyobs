package resourcesview

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CentreonLabs/lazyobs/internal/obs/resources"
	"github.com/CentreonLabs/lazyobs/internal/ui/draw"
)

const (
	// labelW is the width of the field names in the details panel.
	labelW = 13
	// minSideWidth is the width from which the details sit beside the list.
	minSideWidth = 110
	statusW      = 11
	triesW       = 7
	sinceW       = 6
	checkW       = 7
	maxMetricW   = 25 // widest metric name in the details
)

type layout struct {
	side            bool
	listW, listH    int
	detailW, detail int
	listTop         int
	listRows        int
}

func (m *Model) layout() layout {
	h := max(m.height-1, 4) // below the bar
	l := layout{listW: m.width, listH: h}
	if m.detailOpen {
		if m.width >= minSideWidth {
			l.side = true
			l.listW = m.width * 55 / 100
			l.detailW, l.detail = m.width-l.listW, h
		} else {
			l.listH = max(h/2, 4)
			l.detailW, l.detail = m.width, h-l.listH
		}
	}
	l.listTop = 1 + 1 + 1 // bar, top border, column header
	l.listRows = max(l.listH-3, 1)
	return l
}

func (m *Model) listRows() int { return m.layout().listRows }

// View implements app.SignalView.
func (m *Model) View(width, height int) string {
	m.width, m.height = width, height
	l := m.layout()
	list := m.panel(m.listTitle(), m.renderList(l.listW-2, l.listH-2), l.listW-2, l.listH-2, true)
	body := list
	if m.detailOpen {
		r := m.Selected()
		details := m.panel(r.FullName(), m.renderDetails(r, l.detailW-2), l.detailW-2, l.detail-2, false)
		if l.side {
			body = lipgloss.JoinHorizontal(lipgloss.Top, list, details)
		} else {
			body = lipgloss.JoinVertical(lipgloss.Left, list, details)
		}
	}
	return m.renderBar() + "\n" + body
}

func (m *Model) panel(title, content string, w, h int, focused bool) string {
	border, titleStyle := lipgloss.NewStyle().Foreground(m.th.Subtle), m.th.PanelTitle
	if focused {
		border, titleStyle = lipgloss.NewStyle().Foreground(m.th.Accent), titleStyle.Foreground(m.th.Accent)
	}
	return draw.Panel(title, content, w, h, border, titleStyle)
}

func (m *Model) listTitle() string {
	title := "Problems"
	if m.scope == resources.All {
		title = "All resources"
	}
	if m.unhandledOnly {
		title += " · unhandled"
	}
	if m.filter != "" {
		title += " · “" + m.filter + "”"
	}
	if len(m.items) != len(m.all) {
		title += fmt.Sprintf(" · %d of %d", len(m.items), len(m.all))
	}
	if m.truncated {
		title += " · first " + itoa(len(m.all))
	}
	return title
}

// renderBar counts the statuses, or shows the filter input.
func (m *Model) renderBar() string {
	t := m.th
	if m.filtering {
		return ansi.Truncate(t.Key.Render("filter › ")+m.input.View(), m.width, "…")
	}
	counts := map[string]int{}
	var handled, soft int
	for _, r := range m.all {
		switch {
		case !r.Problem():
			counts[r.Status]++
		case r.Handled():
			handled++
		default:
			counts[r.Status]++
			if !r.Hard {
				soft++
			}
		}
	}
	var parts []string
	for _, s := range []string{
		resources.StatusDown, resources.StatusUnreachable, resources.StatusCritical, resources.StatusWarning,
		resources.StatusUnknown, resources.StatusPending, resources.StatusUp, resources.StatusOK,
	} {
		if n := counts[s]; n > 0 {
			parts = append(parts, m.statusStyle(s).Render(fmt.Sprintf("● %d %s", n, s)))
		}
	}
	if soft > 0 {
		parts = append(parts, t.WarnText.Render(fmt.Sprintf("~ %d soft", soft)))
	}
	if handled > 0 {
		parts = append(parts, t.Dim.Render(fmt.Sprintf("✓ %d handled", handled)))
	}
	left := t.Key.Render("resources ") + strings.Join(parts, t.Dim.Render("  "))
	switch {
	case !m.loaded:
		left = t.Key.Render("resources ") + t.Dim.Render("reading the platform…")
	case len(parts) == 0:
		left = t.Key.Render("resources ") + lipgloss.NewStyle().Foreground(t.Success).Render("no problem")
	}
	var right string
	switch {
	case m.err != nil:
		right = t.ErrorText.Render("refresh failed")
	case m.loading && m.loaded:
		right = t.Dim.Render("refreshing…")
	case m.loaded:
		right = t.Dim.Render("updated " + m.readAt.In(m.location()).Format("15:04:05"))
		if m.version != "" {
			right = t.Dim.Render("Centreon "+m.version+" · ") + right
		}
	}
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 2 {
		return ansi.Truncate(left, m.width, "…")
	}
	return left + strings.Repeat(" ", gap) + right
}

func (m *Model) statusStyle(s string) lipgloss.Style {
	t := m.th
	switch s {
	case resources.StatusDown, resources.StatusUnreachable, resources.StatusCritical:
		return t.ErrorText.Bold(true)
	case resources.StatusWarning:
		return t.WarnText
	case resources.StatusUnknown:
		return lipgloss.NewStyle().Foreground(t.Accent)
	case resources.StatusOK, resources.StatusUp:
		return lipgloss.NewStyle().Foreground(t.Success)
	}
	return t.Dim
}

// tries shows the check count of a problem not confirmed yet ("2/3 soft").
func tries(r resources.Resource) string {
	if !r.Problem() || r.Hard || r.MaxTries == 0 {
		return ""
	}
	return fmt.Sprintf("%d/%d~", r.Try, r.MaxTries)
}

// marks tell what is special about a resource.
func (m *Model) marks(r resources.Resource) string {
	t := m.th
	var parts []string
	if r.Acknowledged {
		parts = append(parts, t.Dim.Render("✓ ack"))
	}
	if r.InDowntime {
		parts = append(parts, t.Dim.Render("◌ downtime"))
	}
	if r.Flapping {
		parts = append(parts, t.WarnText.Render("↯ flapping"))
	}
	return strings.Join(parts, " ")
}

func (m *Model) renderList(width, height int) string {
	t := m.th
	switch {
	case m.err != nil && !m.loaded:
		return t.ErrorText.Render(draw.Wrap("Could not read the resources: "+m.err.Error(), width))
	case !m.loaded:
		return t.Dim.Render("Loading…")
	case len(m.all) == 0 && m.scope == resources.Problems:
		return lipgloss.NewStyle().Foreground(t.Success).Render("No problem on this platform. ") + t.Dim.Render("p shows all resources.")
	case len(m.all) == 0:
		return t.Dim.Render("No resource on this platform yet.")
	case len(m.items) == 0:
		return t.Dim.Render(draw.Wrap("No resource matches the filters. Press esc to clear the filter, u to show handled problems too.", width))
	}
	free := width - statusW - triesW - sinceW - checkW - 8
	// The name matters more than the output, which the details show whole.
	nameW := min(max(free*55/100, min(free, 26)), 48)
	outW := max(free-nameW, 0)
	header := fmt.Sprintf("%-*s  %-*s  %-*s  %*s  %*s  %s", statusW, "STATUS", nameW, "RESOURCE", triesW, "TRIES",
		sinceW, "SINCE", checkW, "CHECKED", "OUTPUT")
	lines := []string{t.Header.Render(draw.Fit(header, width))}
	now := m.opts.Now()
	end := min(m.top+height-1, len(m.items))
	for i := m.top; i < end; i++ {
		r := m.items[i]
		status := fmt.Sprintf("%-*s", statusW, r.Status)
		// The service first: when the column is narrow, its host is what
		// gets cut.
		name := "▪ " + r.Name
		if r.Kind == resources.Service {
			name = r.Name + " · " + r.HostName
		}
		out := strings.Join(strings.Fields(r.Output), " ")
		if mk := m.marks(r); mk != "" {
			out = mk + " " + out
		}
		rest := fmt.Sprintf("  %-*s  %-*s  %*s  %*s  ", nameW, ansi.Truncate(name, nameW, "…"), triesW, tries(r),
			sinceW, since(r.LastChange, now), checkW, ansi.Truncate(r.LastCheck, checkW, ""))
		if i == m.cursor {
			lines = append(lines, t.Selected.Render(draw.Fit(status+rest+ansi.Strip(out), width)))
			continue
		}
		style := m.statusStyle(r.Status)
		if r.Handled() {
			style = t.Dim
		}
		lines = append(lines, style.Render(status)+rest+ansi.Truncate(out, outW, "…"))
	}
	return strings.Join(lines, "\n")
}

// renderDetails describes a resource: status, output, checks, metrics.
func (m *Model) renderDetails(r resources.Resource, width int) string {
	t := m.th
	if r.Name == "" {
		return t.Dim.Render("No resource selected.")
	}
	w := max(width-1, 10)
	var lines []string
	add := func(s ...string) { lines = append(lines, s...) }
	field := func(name, value string) {
		value = strings.ReplaceAll(value, "\n", "\n"+strings.Repeat(" ", labelW))
		add(t.Key.Render(fmt.Sprintf("%-*s", labelW, name)) + value)
	}
	// text is a long plain value, wrapped after the label.
	text := func(name, value string) { field(name, wordWrap(value, max(w-labelW, 10))) }
	loc, now := m.location(), m.opts.Now()
	when := func(at time.Time) string {
		if at.IsZero() {
			return "—"
		}
		return at.In(loc).Format("01-02 15:04:05")
	}

	status := m.statusStyle(r.Status).Render(r.Status)
	if !r.LastChange.IsZero() {
		status += t.Dim.Render("  since " + when(r.LastChange) + " (" + since(r.LastChange, now) + ")")
	}
	field("status", status)
	if r.Problem() {
		state := "hard: confirmed"
		if !r.Hard {
			state = fmt.Sprintf("soft: check %d of %d, not confirmed yet", r.Try, r.MaxTries)
		}
		field("state", state)
	}
	entry, ok := m.details[r.Key()]
	d := entry.details
	output := r.Output
	if ok && !entry.loading && entry.err == nil {
		output = d.Output
	}
	text("output", strings.TrimSpace(output))
	if mk := m.marks(r); mk != "" {
		field("", mk)
	}
	add("")
	switch {
	case !ok || entry.loading:
		add(t.Dim.Render("Loading the details…"))
		return strings.Join(lines, "\n")
	case entry.err != nil:
		add(t.ErrorText.Render(draw.Wrap(entry.err.Error(), w)))
		return strings.Join(lines, "\n")
	}
	if a := d.Ack; a != nil {
		ack := "by " + a.By + " at " + when(a.At)
		if a.Comment != "" {
			ack += " · " + a.Comment
		}
		text("acknowledged", ack)
	}
	for i, dt := range d.Downtimes {
		name := ""
		if i == 0 {
			name = "downtime"
		}
		v := when(dt.From) + " → " + when(dt.To) + " by " + dt.By
		if dt.Comment != "" {
			v += " · " + dt.Comment
		}
		text(name, v)
	}
	if d.Ack != nil || len(d.Downtimes) > 0 {
		add("")
	}
	if perf := parsePerfData(d.PerformanceData); len(perf) > 0 {
		add(t.Header.Render("METRICS"))
		nameW := labelW
		for _, p := range perf {
			nameW = max(nameW, min(ansi.StringWidth(p.label)+1, maxMetricW))
		}
		for _, p := range perf {
			v := p.value + p.unit
			var th []string
			if p.warn != "" {
				th = append(th, t.WarnText.Render("warning "+p.warn))
			}
			if p.crit != "" {
				th = append(th, t.ErrorText.Render("critical "+p.crit))
			}
			add(t.Key.Render(draw.Fit(ansi.Truncate(p.label, nameW-1, "…"), nameW)) + v + "  " + strings.Join(th, "  "))
		}
		add("")
	}
	field("last check", when(d.LastCheck)+t.Dim.Render(fmt.Sprintf("  in %s, latency %s", d.ExecutionTime.Round(time.Millisecond), d.Latency.Round(time.Millisecond))))
	field("next check", when(d.NextCheck))
	if len(d.Groups) > 0 {
		field("groups", strings.Join(d.Groups, ", "))
	}
	if len(d.Categories) > 0 {
		field("categories", strings.Join(d.Categories, ", "))
	}
	if d.Command != "" {
		add("", t.Header.Render("COMMAND"), t.Dim.Render(wordWrap(d.Command, w)))
	}
	add("", t.Dim.Render("y: copy the output · r: refresh"))
	return strings.Join(lines, "\n")
}

// wordWrap breaks s into lines of at most width cells at spaces only, so
// that command options and paths stay whole; longer words are cut.
func wordWrap(s string, width int) string {
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			for ansi.StringWidth(word) > width { // a word longer than a line
				if line != "" {
					lines, line = append(lines, line), ""
				}
				lines = append(lines, ansi.Truncate(word, width, ""))
				word = ansi.TruncateLeft(word, width, "")
			}
			switch {
			case line == "":
				line = word
			case ansi.StringWidth(line)+1+ansi.StringWidth(word) <= width:
				line += " " + word
			default:
				lines, line = append(lines, line), word
			}
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// perf is a metric of the performance data of a check.
type perf struct{ label, value, unit, warn, crit string }

// perfRe reads 'label'=value[unit];warn;crit;min;max, the label quoted or not.
var perfRe = regexp.MustCompile(`('[^']+'|[^\s=]+)=([-0-9.]+)([^;\s]*)(?:;([^;\s]*))?(?:;([^;\s]*))?\S*`)

func parsePerfData(s string) []perf {
	var out []perf
	for _, m := range perfRe.FindAllStringSubmatch(s, -1) {
		out = append(out, perf{label: strings.Trim(m[1], "'"), value: m[2], unit: m[3], warn: m[4], crit: m[5]})
	}
	return out
}
