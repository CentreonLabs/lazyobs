package splash

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/CentreonLabs/lazyobs/internal/obs/logs"
	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
)

// The bug invaders: two rows of bugs, colored like log levels, that the
// Centreon logo shoots down one by one. Every frame is a function of the
// elapsed time only, so the animation never drifts and tests can pick any
// moment of it.

// Duration is the length of the animation, the last frame included.
const Duration = 3500 * time.Millisecond

// Scene size, in pixels: a cell is one pixel wide and two high.
const (
	sceneW    = 64
	sceneRows = 19
	sceneH    = 2 * sceneRows
	textRows  = 4
)

// Formation and timeline.
const (
	bugCols, bugRows = 5, 2
	colStep, rowStep = 12, 10
	spriteW, spriteH = 9, 8
	formationTop     = 1
	maxSway          = 3
	swayPeriod       = 1600 * time.Millisecond
	stepDownEvery    = 700 * time.Millisecond
	maxDescent       = 4
	firstShot        = 450 * time.Millisecond
	shotEvery        = 250 * time.Millisecond
	bulletFlight     = 180 * time.Millisecond
	burstLength      = 150 * time.Millisecond
	legsEvery        = 300 * time.Millisecond
	cannonSize       = 12
	homeComing       = 400 * time.Millisecond
)

var (
	// A beetle seen from above: antennae, head, a shell split in two and
	// six legs, which move.
	bugSprites = [2][]string{{
		".#.....#.",
		"..#...#..",
		"...###...",
		"#.##.##.#",
		".###.###.",
		"#.##.##.#",
		".###.###.",
		"..##.##..",
	}, {
		"#.......#",
		".#.....#.",
		"...###...",
		".###.###.",
		"#.##.##.#",
		".###.###.",
		"#.##.##.#",
		"..##.##..",
	}}
	burstSprite = []string{
		"#...#...#",
		".#..#..#.",
		"..#.#.#..",
		"....#....",
		"####.####",
		"....#....",
		"..#.#.#..",
		".#..#..#.",
	}
)

// Tips are shown under the scene, one at a time.
var Tips = []string{
	"press L in the logs for live mode, like tail -f",
	"press T on a log to open its trace",
	"press a and ask in plain words: errors from checkout in the last hour",
	"drag on the chart to zoom on a time span",
	"press b to see the top values of a field",
	"press ? anywhere for every shortcut",
	"press m in the traces for the service map",
	"press 4 for the dashboards of your organization",
	"ctrl+t opens a new tab, < and > switch between them",
}

// bug is an invader of the formation, in the order they are shot.
type bug struct{ row, col int }

// shotOrder: the closest row first, left to right, then the other one back.
var shotOrder = func() []bug {
	var out []bug
	for c := range bugCols {
		out = append(out, bug{1, c})
	}
	for c := bugCols - 1; c >= 0; c-- {
		out = append(out, bug{0, c})
	}
	return out
}()

func fireAt(k int) time.Duration { return firstShot + time.Duration(k)*shotEvery }
func hitAt(k int) time.Duration  { return fireAt(k) + bulletFlight }

// sway and descent move the whole formation.
func sway(t time.Duration) int {
	return int(math.Round(maxSway * math.Sin(2*math.Pi*float64(t)/float64(swayPeriod))))
}

func descent(t time.Duration) int { return min(int(t/stepDownEvery), maxDescent) }

// bugAt is the top-left pixel of a bug at time t.
func bugAt(b bug, t time.Duration) (x, y int) {
	left := (sceneW - (bugCols*colStep - (colStep - spriteW))) / 2
	return left + b.col*colStep + sway(t), formationTop + b.row*rowStep + descent(t)
}

// aimAt is the column the k-th shot goes up: the center of its bug when hit.
func aimAt(k int) int {
	x, _ := bugAt(shotOrder[k], hitAt(k))
	return x + spriteW/2
}

// cannonAt is the center column of the cannon: it slides to the next bug
// between two shots.
func cannonAt(t time.Duration) int {
	from, start := sceneW/2, time.Duration(0)
	for k := range shotOrder {
		if t < fireAt(k) {
			end := fireAt(k) - 50*time.Millisecond
			if t >= end {
				return aimAt(k)
			}
			f := float64(t-start) / float64(end-start)
			return from + int(math.Round(f*float64(aimAt(k)-from)))
		}
		from, start = aimAt(k), fireAt(k)
	}
	// Back to the middle once every bug is down.
	f := min(float64(t-start)/float64(homeComing), 1)
	return from + int(math.Round(f*float64(sceneW/2-from)))
}

// aliveAt counts the bugs not hit yet.
func aliveAt(t time.Duration) int {
	n := 0
	for k := range shotOrder {
		if t < hitAt(k) {
			n++
		}
	}
	return n
}

type canvas [][]color.Color

func newCanvas() canvas {
	c := make(canvas, sceneH)
	for y := range c {
		c[y] = make([]color.Color, sceneW)
	}
	return c
}

func (c canvas) set(x, y int, col color.Color) {
	if y >= 0 && y < len(c) && x >= 0 && x < len(c[y]) {
		c[y][x] = col
	}
}

func (c canvas) sprite(rows []string, x, y int, col color.Color) {
	for dy, row := range rows {
		for dx, p := range row {
			if p == '#' {
				c.set(x+dx, y+dy, col)
			}
		}
	}
}

func (c canvas) lines() []string {
	out := make([]string, 0, len(c)/2)
	for y := 0; y+1 < len(c); y += 2 {
		var b strings.Builder
		for x := range c[y] {
			b.WriteString(cell(c[y][x], c[y+1][x]))
		}
		out = append(out, b.String())
	}
	return out
}

// bugColor gives each bug the color of a log level: fatal bugs in the back
// row, errors and warnings in front.
func bugColor(th *theme.Theme, b bug) color.Color {
	switch {
	case b.row == 0:
		return th.SeverityColor(logs.SeverityFatal)
	case b.col%2 == 0:
		return th.SeverityColor(logs.SeverityError)
	}
	return th.SeverityColor(logs.SeverityWarn)
}

// scene draws the invaders at time t.
func scene(th *theme.Theme, t time.Duration) []string {
	c := newCanvas()
	legs := bugSprites[int(t/legsEvery)%2]
	for k, b := range shotOrder {
		switch hit := hitAt(k); {
		case t < hit:
			x, y := bugAt(b, t)
			c.sprite(legs, x, y, bugColor(th, b))
			if t >= fireAt(k) { // the bullet on its way up
				top, bottom := sceneH-cannonSize, y+spriteH
				f := float64(t-fireAt(k)) / float64(bulletFlight)
				by := top - int(f*float64(top-bottom))
				c.set(aimAt(k), by, th.Accent)
				c.set(aimAt(k), by+1, th.Accent)
			}
		case t < hit+burstLength:
			x, y := bugAt(b, hit)
			c.sprite(burstSprite, x, y, th.Warning)
		}
	}
	if img, err := decodeLogo(); err == nil {
		left := cannonAt(t) - cannonSize/2
		for y, row := range sample(img, cannonSize, cannonSize) {
			for x, col := range row {
				if col != nil {
					c.set(left+x, sceneH-cannonSize+y, col)
				}
			}
		}
	}
	return c.lines()
}

// Invaders renders the frame of the bug invaders at time t, centered in
// width×height, with the version and a tip below. Terminals too small for
// it get the still logo.
func Invaders(th *theme.Theme, width, height int, version, tip string, t time.Duration) string {
	if width < sceneW+2 || height < sceneRows+textRows+2 {
		return View(th, width, height, version)
	}
	alive := aliveAt(t)
	status := th.ErrorText.Render(fmt.Sprintf("%d bugs left", alive))
	switch alive {
	case 1:
		status = th.ErrorText.Render("1 bug left")
	case 0:
		status = lipgloss.NewStyle().Foreground(th.Success).Bold(true).Render("all clear ✓")
	}
	lines := scene(th, t)
	lines = append(lines, status, "", th.Title.Render("lazyobs")+" "+th.Dim.Render(version))
	if tip != "" {
		lines = append(lines, th.Dim.Render("tip: "+tip))
	}
	block := lipgloss.JoinVertical(lipgloss.Center, lines...)
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, block)
}
