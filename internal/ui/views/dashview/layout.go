package dashview

import (
	"sort"

	"github.com/CentreonLabs/lazyobs/internal/obs/dashboards"
)

// Layout of the widgets on the terminal.
const (
	// minWidgetWidth is the narrowest a widget gets: rows of the dashboard
	// grid that would make a widget narrower wrap onto several lines.
	minWidgetWidth = 40
	// linesPerGridRow converts the grid heights to terminal lines.
	linesPerGridRow = 3
	minWidgetHeight = 7
)

// tile is a widget placed on the screen, in cells.
type tile struct {
	widget     int // index in the dashboard's widgets
	x, y, w, h int
}

// layout places the widgets on a screen width cells wide. Widgets keep the
// order and proportions of the dashboard grid: each grid row becomes one
// line of tiles filling the width when they are all wide enough, and wraps
// onto more lines otherwise (one tile per line on a narrow terminal). It
// returns the tiles in reading order and the total height.
func layout(ws []dashboards.Widget, width int) ([]tile, int) {
	order := make([]int, len(ws))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		wa, wb := ws[order[a]], ws[order[b]]
		if wa.Y != wb.Y {
			return wa.Y < wb.Y
		}
		return wa.X < wb.X
	})

	var tiles []tile
	y := 0
	place := func(line []int) {
		if len(line) == 0 {
			return
		}
		h := 0
		for _, i := range line {
			h = max(h, height(ws[i]))
		}
		x := 0
		for k, w := range shares(ws, line, width) {
			tiles = append(tiles, tile{widget: line[k], x: x, y: y, w: w, h: h})
			x += w
		}
		y += h
	}
	for start := 0; start < len(order); {
		end := start
		for end < len(order) && ws[order[end]].Y == ws[order[start]].Y {
			end++
		}
		var line []int
		for _, i := range order[start:end] {
			if len(line) > 0 && minShare(ws, append(line, i), width) < minWidgetWidth {
				place(line)
				line = nil
			}
			line = append(line, i)
		}
		place(line)
		start = end
	}
	return tiles, y
}

func height(w dashboards.Widget) int {
	return max(w.H*linesPerGridRow, minWidgetHeight)
}

func gridWidth(w dashboards.Widget) int {
	return min(max(w.W, 1), dashboards.GridColumns)
}

// shares splits width among the widgets of a line, proportionally to their
// grid widths; the last one takes the rounding remainder.
func shares(ws []dashboards.Widget, line []int, width int) []int {
	total := 0
	for _, i := range line {
		total += gridWidth(ws[i])
	}
	out := make([]int, len(line))
	used := 0
	for k, i := range line {
		if k == len(line)-1 {
			out[k] = width - used
			break
		}
		out[k] = width * gridWidth(ws[i]) / total
		used += out[k]
	}
	return out
}

func minShare(ws []dashboards.Widget, line []int, width int) int {
	m := width
	for _, w := range shares(ws, line, width) {
		m = min(m, w)
	}
	return m
}
