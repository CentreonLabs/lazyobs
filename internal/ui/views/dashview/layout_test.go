package dashview

import (
	"testing"

	"github.com/CentreonLabs/lazyobs/internal/obs/dashboards"
)

// The grid of a real dashboard: a text and a graph on the first row, two
// graphs (listed right first) on the second, a full-width log list last.
var grid = []dashboards.Widget{
	{Title: "text", X: 0, Y: 0, W: 11, H: 4},
	{Title: "payment", X: 12, Y: 0, W: 12, H: 4},
	{Title: "oms", X: 12, Y: 4, W: 12, H: 4},
	{Title: "http", X: 0, Y: 4, W: 12, H: 4},
	{Title: "logs", X: 0, Y: 8, W: 24, H: 5},
}

func titles(ws []dashboards.Widget, tiles []tile) (out []string) {
	for _, t := range tiles {
		out = append(out, ws[t.widget].Title)
	}
	return out
}

func TestLayoutFollowsTheGridWhenWide(t *testing.T) {
	tiles, h := layout(grid, 160)
	if got := titles(grid, tiles); got[2] != "http" || got[3] != "oms" {
		t.Errorf("reading order = %v", got)
	}
	want := []tile{
		{0, 0, 0, 76, 12},
		{1, 76, 0, 84, 12},
		{3, 0, 12, 80, 12},
		{2, 80, 12, 80, 12},
		{4, 0, 24, 160, 15},
	}
	for i, w := range want {
		if tiles[i] != w {
			t.Errorf("tile %d = %+v, want %+v", i, tiles[i], w)
		}
	}
	if h != 39 {
		t.Errorf("height = %d", h)
	}
}

func TestLayoutWrapsOnNarrowTerminals(t *testing.T) {
	for _, tc := range []struct {
		width, perLine int
	}{{80, 2}, {79, 1}, {50, 1}, {30, 1}} {
		tiles, _ := layout(grid, tc.width)
		lines := map[int][]tile{}
		for _, ti := range tiles {
			lines[ti.y] = append(lines[ti.y], ti)
		}
		for y, line := range lines {
			total := 0
			for _, ti := range line {
				total += ti.w
				if tc.width >= minWidgetWidth && ti.w < minWidgetWidth {
					t.Errorf("width %d: tile %+v narrower than %d", tc.width, ti, minWidgetWidth)
				}
			}
			if total != tc.width {
				t.Errorf("width %d: line %d spans %d cells", tc.width, y, total)
			}
			if len(line) > tc.perLine {
				t.Errorf("width %d: %d tiles on line %d, want at most %d", tc.width, len(line), y, tc.perLine)
			}
		}
	}
}

func TestLayoutEdgeCases(t *testing.T) {
	if tiles, h := layout(nil, 100); len(tiles) != 0 || h != 0 {
		t.Errorf("empty = %v %d", tiles, h)
	}
	// Bad grid sizes are clamped (a 1-column widget next to a full-width one
	// is too narrow: it wraps); tiny heights get a usable minimum.
	tiles, _ := layout([]dashboards.Widget{{W: 0, H: 1}, {W: 99, H: 0}}, 120)
	if len(tiles) != 2 || tiles[0].h != minWidgetHeight || tiles[0].w != 120 || tiles[1].w != 120 || tiles[1].y != minWidgetHeight {
		t.Errorf("tiles = %+v", tiles)
	}
}
