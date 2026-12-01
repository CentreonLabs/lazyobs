package splash

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
)

func TestLogoSize(t *testing.T) {
	for _, size := range []int{12, 13, 32} {
		lines, err := Logo(size)
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) != (size+1)/2 {
			t.Errorf("size %d: %d lines", size, len(lines))
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w != size {
				t.Errorf("size %d: line %d is %d cells wide", size, i, w)
			}
		}
		// Corners are transparent; the arcs are drawn in true color.
		if plain := ansi.Strip(lines[0]); plain[0] != ' ' || !strings.ContainsAny(plain, "▀▄") {
			t.Errorf("size %d: first line %q", size, plain)
		}
		if !strings.Contains(strings.Join(lines, ""), "38;2;") {
			t.Errorf("size %d: no true color", size)
		}
	}
}

func TestViewFitsTheTerminal(t *testing.T) {
	th := theme.New(true)
	for _, tc := range []struct {
		w, h int
		logo bool
	}{{120, 40, true}, {80, 24, true}, {40, 10, true}, {40, 9, false}, {10, 3, false}} {
		out := ansi.Strip(View(th, tc.w, tc.h, "v1.2.3"))
		lines := strings.Split(out, "\n")
		if len(lines) != tc.h {
			t.Errorf("%dx%d: %d lines", tc.w, tc.h, len(lines))
		}
		if got := strings.ContainsAny(out, "▀▄"); got != tc.logo {
			t.Errorf("%dx%d: logo shown = %v", tc.w, tc.h, got)
		}
		if tc.w >= 40 && !strings.Contains(out, "lazyobs v1.2.3") {
			t.Errorf("%dx%d: name and version missing:\n%s", tc.w, tc.h, out)
		}
	}
}
