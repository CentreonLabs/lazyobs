package splash

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
	"github.com/CentreonLabs/lazyobs/internal/ui/uitest"
)

// pixels counts the drawn half blocks of a frame.
func pixels(s string) int {
	return strings.Count(s, "▀") + strings.Count(s, "▄")
}

func TestArcsDrawThemselves(t *testing.T) {
	th := theme.New(true)
	frame := func(at time.Duration) string { return ansi.Strip(AnimatedLogo(th, 100, 30, "v1.2.3", "press ?", at)) }
	if n := pixels(frame(0)); n != 0 {
		t.Errorf("%d pixels before anything is drawn", n)
	}
	prev := 0
	for at := time.Duration(0); at <= AnimationLength; at += 50 * time.Millisecond {
		n := pixels(frame(at))
		if n < prev {
			t.Fatalf("the logo shrank at %v: %d → %d", at, prev, n)
		}
		prev = n
	}
	full, err := Logo(maxLogo)
	if err != nil {
		t.Fatal(err)
	}
	if want := pixels(ansi.Strip(strings.Join(full, "\n"))); prev != want {
		t.Errorf("the drawn logo has %d pixels, the logo %d", prev, want)
	}
	// Along each arc, the top end comes first.
	if _, a := progress(20, 2, 32); a > 0.2 {
		t.Errorf("the top end is %.2f along", a)
	}
}

func TestNameTagline(t *testing.T) {
	th := theme.New(true)
	frame := func(at time.Duration) string { return ansi.Strip(AnimatedLogo(th, 100, 30, "v1.2.3", "press ?", at)) }
	if s := frame(typeFrom + 2*typeEvery); !strings.Contains(s, "laz") || strings.Contains(s, "lazy") || strings.Contains(s, "v1.2.3") {
		t.Errorf("typing:\n%s", s)
	}
	s := frame(AnimationLength)
	for _, want := range []string{"lazyobs v1.2.3", "Centreon observability in your terminal", "tip: press ?"} {
		if !strings.Contains(s, want) {
			t.Errorf("end misses %q:\n%s", want, s)
		}
	}
	lines := strings.Split(s, "\n")
	if len(lines) != 30 {
		t.Errorf("%d lines", len(lines))
	}
	if s := frame(taglineAt); strings.Contains(s, "█") {
		t.Errorf("the cursor should give way to the version:\n%s", s)
	}
	// The name does not move when the version shows.
	col := func(s string) int {
		for _, l := range strings.Split(s, "\n") {
			if i := strings.Index(l, "lazyobs"); i >= 0 {
				return i
			}
		}
		return -1
	}
	if a, b := col(frame(taglineAt-time.Millisecond)), col(frame(taglineAt)); a != b {
		t.Errorf("the name moved from %d to %d", a, b)
	}
	// Small terminals: no logo, the text still.
	if s := ansi.Strip(AnimatedLogo(th, 40, 8, "v1", "", AnimationLength)); pixels(s) != 0 || !strings.Contains(s, "lazyobs v1") {
		t.Errorf("small:\n%s", s)
	}
}

// TestAnimatedLogoPreview writes a few frames as SVG when SPLASH_FRAMES is set.
func TestAnimatedLogoPreview(t *testing.T) {
	dir := os.Getenv("SPLASH_FRAMES")
	if dir == "" {
		t.Skip("SPLASH_FRAMES is not set")
	}
	th := theme.New(true)
	for _, at := range []time.Duration{300 * time.Millisecond, 700 * time.Millisecond, 1100 * time.Millisecond, 1800 * time.Millisecond, AnimationLength} {
		svg := uitest.SVG(AnimatedLogo(th, 80, 30, "v0.3.0", Tips[0], at), 80, 30, "lazyobs — "+at.String())
		if err := os.WriteFile(dir+"/logo-"+at.String()+".svg", []byte(svg), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
