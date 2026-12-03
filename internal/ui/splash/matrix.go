package splash

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
)

// The log rain: columns of log fragments fall like in a famous film, the
// Centreon logo decodes itself in the middle, cell by cell, then the name,
// the tagline and a tip; the rain dims to leave the logo. Every frame is a
// function of the elapsed time.
//
// The whole screen changes at every frame: cells are written with raw
// color sequences, Lip Gloss would be too slow for thousands of them.

// RainLength is how long the log rain lasts, the still end included.
const RainLength = 3500 * time.Millisecond

// Timeline.
const (
	logoFrom   = 900 * time.Millisecond  // the logo cells start decoding
	logoSpread = 900 * time.Millisecond  // over this long
	nameFrom   = 1600 * time.Millisecond // then the name, the tagline, the tip
	lineSpread = 500 * time.Millisecond
	letterLag  = 25 * time.Millisecond
	dimFrom    = 2400 * time.Millisecond // the rain dims...
	dimTo      = 3300 * time.Millisecond
	dimLevel   = 0.18                  // ...to this brightness
	glyphEvery = 90 * time.Millisecond // undecoded letters flicker
	maxJitter  = 150 * time.Millisecond
)

// rainText is what falls: fragments of logs.
const rainText = "ERROR payment declined order=48213 WARN retry upstream timeout after 1468ms 503 " +
	"GET /cart/checkout 200 INFO trace_id=4bf92f3577b34da6 span_id=00f067aa0ba902b7 " +
	"service_name:checkout severity_text:FATAL out of memory 404 POST /v1/orders auth " +
	"token refreshed inventory reserved sku=A1-778 notifier sent latency_ms=87 DEBUG cache miss "

// The palette of the rain, from the trail's end to the head.
var (
	rainDark  = color.RGBA{0x05, 0x3d, 0x2a, 0xff}
	rainLight = color.RGBA{0x34, 0xd3, 0x99, 0xff}
	rainHead  = color.RGBA{0xd1, 0xfa, 0xe5, 0xff}
)

// mix64 is splitmix64: a cheap, well spread hash for per-column choices.
func mix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func hashN(n int, a, b uint64) int {
	return int(mix64(a*0x100000001b3+b) % uint64(n)) //nolint:gosec // n > 0
}

// drop is the rain of a column: its head row at t and its trail length.
func drop(col, height int, t time.Duration) (head float64, trail int) {
	c := uint64(col)                                           //nolint:gosec // col ≥ 0
	speed := 12 + float64(hashN(24, c, 1))                     // rows per second
	trail = 8 + hashN(14, c, 2)                                // rows
	cycle := float64(height + trail + hashN(height/2+1, c, 3)) // rows between two drops
	// Drops are already falling when the screen opens.
	head = float64(hashN(2*height+trail, c, 4)-height) + speed*t.Seconds()
	for head > float64(height+trail) {
		head -= cycle
	}
	return head, trail
}

// rainGlyph is the letter of a cell; the head changes as it falls.
func rainGlyph(col, row int, t time.Duration) byte {
	shift := 0
	if hashN(5, uint64(col), uint64(row)) == 0 { //nolint:gosec // ≥ 0
		shift = int(t / glyphEvery) // some letters flicker
	}
	i := (hashN(len(rainText), uint64(col), 7) + row + shift) % len(rainText) //nolint:gosec // ≥ 0
	if rainText[i] == ' ' {
		return '.'
	}
	return rainText[i]
}

func blend(a, b color.Color, f float64) color.RGBA {
	f = clamp01(f)
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	mix := func(x, y uint32) uint8 {
		return uint8(float64(x>>8)*(1-f) + float64(y>>8)*f) //nolint:gosec // ≤ 255
	}
	return color.RGBA{mix(ar, br), mix(ag, bg), mix(ab, bb), 0xff}
}

// brightness of the rain at t: full, then dimming to leave the logo.
func brightness(t time.Duration) float64 {
	if t <= dimFrom {
		return 1
	}
	f := clamp01(float64(t-dimFrom) / float64(dimTo-dimFrom))
	return 1 - f*(1-dimLevel)
}

// rainCell is the rain at a cell, if any.
func rainCell(col, row, height int, t time.Duration) (byte, color.Color, bool) {
	head, trail := drop(col, height, t)
	d := head - float64(row)
	if d < 0 || d >= float64(trail) {
		return 0, nil, false
	}
	var c color.Color
	if d < 1 {
		c = rainHead
	} else {
		c = blend(rainDark, rainLight, 1-d/float64(trail))
	}
	return rainGlyph(col, row, t), blend(color.Black, c, brightness(t)), true
}

// mcell is a cell of the frame.
type mcell struct {
	ch     string
	fg, bg color.Color
	bold   bool
}

// writer emits cells with raw SGR sequences, only when the style changes.
type writer struct {
	b    strings.Builder
	last mcell
	set  bool
}

func sgr(c color.Color, base int) string {
	if c == nil {
		return fmt.Sprintf("%d", base+9) // default color
	}
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("%d;2;%d;%d;%d", base+8, r>>8, g>>8, b>>8)
}

func (w *writer) put(c mcell) {
	if !w.set || c.fg != w.last.fg || c.bg != w.last.bg || c.bold != w.last.bold {
		w.b.WriteString("\x1b[0;")
		if c.bold {
			w.b.WriteString("1;")
		}
		w.b.WriteString(sgr(c.fg, 30) + ";" + sgr(c.bg, 40) + "m")
		w.last, w.set = c, true
	}
	w.b.WriteString(c.ch)
}

func (w *writer) endLine() {
	w.b.WriteString("\x1b[0m\n")
	w.set = false
}

// decodeAt is when the i-th letter of a line decoding from `from` settles:
// left to right, a little shuffled.
func decodeAt(from time.Duration, i int, salt uint64) time.Duration {
	jitter := time.Duration(hashN(int(maxJitter/time.Millisecond), uint64(i), salt)) * time.Millisecond //nolint:gosec // i ≥ 0
	return from + time.Duration(i)*letterLag + jitter
}

func clamp01(f float64) float64 { return max(0, min(f, 1)) }

const appName = "lazyobs"

// LogRain renders the frame of the log rain at time t, filling
// width×height: the rain, and the logo, name, tagline and tip decoding in
// the middle.
func LogRain(th *theme.Theme, width, height int, version, tip string, t time.Duration) string {
	if width < 1 || height < 1 {
		return ""
	}
	grid := make([][]mcell, height)
	for r := range grid {
		grid[r] = make([]mcell, width)
		for c := range grid[r] {
			grid[r][c] = mcell{ch: " "}
			if ch, col, ok := rainCell(c, r, height, t); ok {
				grid[r][c] = mcell{ch: string(ch), fg: col}
			}
		}
	}

	// The block in the middle: the logo, a blank line, the name, the
	// tagline, a blank line and the tip.
	const textRows = 5
	size := min(maxLogo, width-2, 2*(height-textRows-1))
	size -= size % 2
	var px [][]color.Color
	if size >= minLogo {
		if img, err := decodeLogo(); err == nil {
			px = sample(img, size, size)
		}
	}
	top := (height - len(px)/2 - textRows) / 2
	left := (width - size) / 2

	// The rain parts around the block as the logo decodes, and stays away.
	lines := []struct {
		text  string
		color color.Color
		bold  bool
		from  time.Duration
	}{
		{appName + " " + version, th.Accent, true, nameFrom},
		{"Centreon observability in your terminal", th.Muted, false, nameFrom + lineSpread/2},
		{"", nil, false, 0},
		{tipLine(tip), th.Muted, false, nameFrom + lineSpread},
	}
	blockW := size
	for _, l := range lines {
		blockW = max(blockW, ansi.StringWidth(l.text))
	}
	const margin = 2
	for r := max(top-1, 0); r < min(top+len(px)/2+textRows+1, height); r++ {
		for c := max((width-blockW)/2-margin, 0); c < min((width+blockW)/2+margin, width); c++ {
			at := logoFrom + time.Duration(hashN(int(logoSpread/time.Millisecond), uint64(c), uint64(r)+99))*time.Millisecond //nolint:gosec // ≥ 0
			if t >= at {
				grid[r][c] = mcell{ch: " "}
			}
		}
	}
	for y := 0; y+1 < len(px); y += 2 {
		for x := range size {
			upper, lower := px[y][x], px[y+1][x]
			if upper == nil && lower == nil {
				continue
			}
			r, c := top+y/2, left+x
			at := logoFrom + time.Duration(hashN(int(logoSpread/time.Millisecond), uint64(x), uint64(y)+9))*time.Millisecond //nolint:gosec // ≥ 0
			if t < at {
				// Not decoded yet: a bright letter where the logo will be.
				if t >= logoFrom-logoSpread/3 {
					grid[r][c] = mcell{ch: string(rainGlyph(c, r, t)), fg: blend(color.Black, rainLight, brightness(t)), bold: true}
				}
				continue
			}
			switch {
			case upper != nil && lower != nil:
				grid[r][c] = mcell{ch: "▀", fg: upper, bg: lower}
			case upper != nil:
				grid[r][c] = mcell{ch: "▀", fg: upper}
			default:
				grid[r][c] = mcell{ch: "▄", fg: lower}
			}
		}
	}
	// The text lines decode one after the other.
	textTop := top + len(px)/2 + 1
	for k, l := range lines {
		r := textTop + k
		if r < 0 || r >= height || l.text == "" {
			continue
		}
		start := (width - ansi.StringWidth(l.text)) / 2
		for i, ch := range []rune(l.text) {
			c := start + i
			if c < 0 || c >= width {
				continue
			}
			switch at := decodeAt(l.from, i, uint64(k)+20); { //nolint:gosec // k ≥ 0
			case t >= at:
				grid[r][c] = mcell{ch: string(ch), fg: l.color, bold: l.bold}
			case t >= l.from-200*time.Millisecond && ch != ' ':
				grid[r][c] = mcell{ch: string(rainGlyph(c, r+int(t/glyphEvery), t)), fg: rainLight, bold: true}
			}
		}
	}

	var w writer
	for r, row := range grid {
		for _, c := range row {
			w.put(c)
		}
		if r < len(grid)-1 {
			w.endLine()
		}
	}
	w.b.WriteString("\x1b[0m")
	return w.b.String()
}

func tipLine(tip string) string {
	if tip == "" {
		return ""
	}
	return "tip: " + tip
}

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
