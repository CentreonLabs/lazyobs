package splash

import (
	"image/color"
	"math"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
)

// The animated logo: the three arcs of the Centreon logo draw themselves
// one after the other, from their top end around to their bottom end, the
// name types itself, a shine sweeps the arcs, then the tagline and a tip
// show. Every frame is a function of the elapsed time.

// AnimationLength is how long the animated logo lasts, the still end
// included.
const AnimationLength = 3500 * time.Millisecond

// Logo geometry, measured on centreon.png: the arcs share their center and
// their opening, from 345° to 60°; they run counterclockwise from 60°.
const (
	arcStart        = 60.0  // degrees, the top end of every arc
	arcSpan         = 285.0 // degrees, to the bottom end
	innerMaxRadius  = 0.44  // of the half side: below is the inner arc
	middleMaxRadius = 0.68  // below is the middle arc, above the outer one
)

// Timeline.
var (
	// Each arc draws in drawArc, the outer one first.
	arcBegins  = [3]time.Duration{0, 250 * time.Millisecond, 500 * time.Millisecond} // outer, middle, inner
	drawArc    = 800 * time.Millisecond
	typeFrom   = 900 * time.Millisecond
	typeEvery  = 70 * time.Millisecond
	shineFrom  = 1500 * time.Millisecond
	shineFor   = 700 * time.Millisecond
	taglineAt  = 1900 * time.Millisecond
	tipAt      = 2300 * time.Millisecond
	blinkEvery = 250 * time.Millisecond
)

const appName = "lazyobs"

// Tips are shown under the logo, one at a time.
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

// arcOf tells the arc of a pixel from its distance to the center (0 at the
// center, 1 at the middle of a side): 0 outer, 1 middle, 2 inner.
func arcOf(r float64) int {
	switch {
	case r < innerMaxRadius:
		return 2
	case r < middleMaxRadius:
		return 1
	}
	return 0
}

// progress is how far along its path a pixel is, from 0 at the top end of
// its arc to 1 at the bottom end.
func progress(x, y, size int) (arc int, along float64) {
	half := float64(size) / 2
	dx, dy := float64(x)+0.5-half, half-(float64(y)+0.5)
	deg := math.Mod(math.Atan2(dy, dx)*180/math.Pi-arcStart+720, 360)
	return arcOf(math.Hypot(dx, dy) / half), min(deg/arcSpan, 1)
}

func clamp01(f float64) float64 { return max(0, min(f, 1)) }

// drawn is how much of an arc shows at time t, from 0 to 1, easing out.
func drawn(arc int, t time.Duration) float64 {
	f := clamp01(float64(t-arcBegins[arc]) / float64(drawArc))
	return 1 - (1-f)*(1-f)
}

// shine is how much a pixel at the given place along its arc is lit at t:
// a soft band sweeping the arcs once.
func shine(along float64, t time.Duration) float64 {
	if t < shineFrom || t > shineFrom+shineFor {
		return 0
	}
	center := -0.2 + 1.4*float64(t-shineFrom)/float64(shineFor)
	d := math.Abs(along - center)
	return clamp01(1 - d/0.15)
}

func lighten(c color.Color, f float64) color.Color {
	r, g, b, _ := c.RGBA()
	mix := func(v uint32) uint8 { return uint8(float64(v>>8) + f*(255-float64(v>>8))) } //nolint:gosec // ≤ 255
	return color.RGBA{mix(r), mix(g), mix(b), 0xff}
}

// animatedLogo draws the logo size columns wide at time t.
func animatedLogo(size int, t time.Duration) ([]string, error) {
	img, err := decodeLogo()
	if err != nil {
		return nil, err
	}
	px := sample(img, size, size+size%2)
	for y, row := range px {
		for x, c := range row {
			if c == nil {
				continue
			}
			arc, along := progress(x, y, size)
			if along > drawn(arc, t) {
				row[x] = nil
				continue
			}
			if s := shine(along, t); s > 0 {
				row[x] = lighten(c, 0.6*s)
			}
		}
	}
	lines := make([]string, 0, len(px)/2)
	for y := 0; y+1 < len(px); y += 2 {
		var b strings.Builder
		for x := range px[y] {
			b.WriteString(cell(px[y][x], px[y+1][x]))
		}
		lines = append(lines, b.String())
	}
	return lines, nil
}

// typed is the part of the name shown at t, followed by a blinking block
// cursor while typing and a little after, or the space before the version.
// It is always as wide as the whole name and that space.
func typed(th *theme.Theme, t time.Duration) string {
	n := 0
	if t >= typeFrom {
		n = min(int((t-typeFrom)/typeEvery)+1, len(appName))
	}
	slot := " "
	if t < taglineAt && (t/blinkEvery)%2 == 0 { // the version takes its place
		slot = th.Title.Render("█")
	}
	return th.Title.Render(appName[:n]) + slot + strings.Repeat(" ", len(appName)-n)
}

// AnimatedLogo renders the frame of the animated logo at time t, centered
// in width×height: the logo, the name with the version, the tagline and a
// tip. The logo shrinks with the terminal and is left out when it does not
// fit.
func AnimatedLogo(th *theme.Theme, width, height int, version, tip string, t time.Duration) string {
	const text = 5 // blank line, name, tagline, blank line, tip
	size := min(maxLogo, width-2, 2*(height-text-1))
	size -= size % 2
	var lines []string
	if size >= minLogo {
		if logo, err := animatedLogo(size, t); err == nil {
			lines = append(lines, logo...)
		}
	}
	// The text keeps its room from the start, so that nothing moves when
	// it shows.
	const taglineText = "Centreon observability in your terminal"
	tipText := ""
	if tip != "" {
		tipText = "tip: " + tip
	}
	name := typed(th, t) + strings.Repeat(" ", len(version))
	tagline, hint := strings.Repeat(" ", len(taglineText)), strings.Repeat(" ", len(tipText))
	if t >= taglineAt {
		name = typed(th, t) + th.Dim.Render(version)
		tagline = th.Dim.Render(taglineText)
	}
	if t >= tipAt {
		hint = th.Dim.Render(tipText)
	}
	lines = append(lines, "", name, tagline, "", hint)
	block := lipgloss.JoinVertical(lipgloss.Center, lines...)
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, block)
}
