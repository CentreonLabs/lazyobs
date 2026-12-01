// Package splash draws the startup screen: the Centreon logo in colored
// half blocks above the name and version of lazyobs.
package splash

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"

	"charm.land/lipgloss/v2"

	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
)

//go:embed centreon.png
var logoPNG []byte

var decodeLogo = sync.OnceValues(func() (image.Image, error) {
	return png.Decode(bytes.NewReader(logoPNG))
})

// Logo sizes, in columns; the logo is square and a cell holds two pixels
// stacked, so it is half as many rows high.
const (
	maxLogo = 32
	minLogo = 12
)

// textLines is the height of the text under the logo, blank line included.
const textLines = 4

// View renders the splash screen centered in width×height. version is shown
// under the name; the logo shrinks with the terminal and is left out when it
// does not fit.
func View(th *theme.Theme, width, height int, version string) string {
	text := []string{
		th.Title.Render("lazyobs") + " " + th.Dim.Render(version),
		th.Dim.Render("Centreon observability in your terminal"),
	}
	size := min(maxLogo, width-2, 2*(height-textLines))
	var lines []string
	if size >= minLogo {
		if logo, err := Logo(size); err == nil {
			lines = logo
			lines = append(lines, "", "")
		}
	}
	lines = append(lines, text...)
	block := lipgloss.JoinVertical(lipgloss.Center, lines...)
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, block)
}

// Logo renders the logo size columns wide and size/2 rows high, with
// transparent pixels left to the terminal background.
func Logo(size int) ([]string, error) {
	img, err := decodeLogo()
	if err != nil {
		return nil, fmt.Errorf("decode the logo: %w", err)
	}
	px := sample(img, size, size+size%2)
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

// cell draws two stacked pixels; nil ones are transparent.
func cell(top, bottom color.Color) string {
	switch {
	case top == nil && bottom == nil:
		return " "
	case bottom == nil:
		return lipgloss.NewStyle().Foreground(top).Render("▀")
	case top == nil:
		return lipgloss.NewStyle().Foreground(bottom).Render("▄")
	default:
		return lipgloss.NewStyle().Foreground(top).Background(bottom).Render("▀")
	}
}

// sample scales img down to w×h by averaging the source pixels of each
// target pixel. Mostly transparent ones are nil.
func sample(img image.Image, w, h int) [][]color.Color {
	b := img.Bounds()
	out := make([][]color.Color, h)
	for y := range h {
		out[y] = make([]color.Color, w)
		y0, y1 := b.Min.Y+y*b.Dy()/h, b.Min.Y+(y+1)*b.Dy()/h
		for x := range w {
			x0, x1 := b.Min.X+x*b.Dx()/w, b.Min.X+(x+1)*b.Dx()/w
			var r, g, bl, a, n uint64
			for sy := y0; sy < max(y1, y0+1); sy++ {
				for sx := x0; sx < max(x1, x0+1); sx++ {
					pr, pg, pb, pa := img.At(sx, sy).RGBA() // alpha-premultiplied
					r, g, bl, a, n = r+uint64(pr), g+uint64(pg), bl+uint64(pb), a+uint64(pa), n+1
				}
			}
			if a < n*0xffff*2/5 {
				continue
			}
			// Un-premultiply: the color of the opaque part of the area.
			out[y][x] = color.RGBA{uint8(r * 0xff / a), uint8(g * 0xff / a), uint8(bl * 0xff / a), 0xff} //nolint:gosec // ≤ 0xff
		}
	}
	return out
}
