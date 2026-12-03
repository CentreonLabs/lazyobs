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

func TestInvadersTimeline(t *testing.T) {
	if n := aliveAt(0); n != bugCols*bugRows {
		t.Errorf("start: %d bugs", n)
	}
	last := hitAt(len(shotOrder) - 1)
	if last+burstLength > Duration-300*time.Millisecond {
		t.Errorf("the last bug falls at %v: too late for %v", last, Duration)
	}
	prev := aliveAt(0)
	for at := time.Duration(0); at <= Duration; at += 10 * time.Millisecond {
		n := aliveAt(at)
		if n > prev {
			t.Fatalf("bugs came back at %v", at)
		}
		prev = n
	}
	if prev != 0 {
		t.Errorf("%d bugs left at the end", prev)
	}
	if got := cannonAt(Duration); got != sceneW/2 {
		t.Errorf("the cannon ends at %d, not in the middle", got)
	}
	// The cannon is under each bug when it fires.
	for k := range shotOrder {
		if got := cannonAt(fireAt(k)); got != aimAt(k) {
			t.Errorf("shot %d: cannon at %d, aim %d", k, got, aimAt(k))
		}
	}
}

func TestInvadersFrames(t *testing.T) {
	th := theme.New(true)
	for _, tc := range []struct {
		at   time.Duration
		want string
	}{
		{0, "10 bugs left"},
		{fireAt(3) + bulletFlight/2, "7 bugs left"},
		{hitAt(8) + time.Millisecond, "1 bug left"},
		{Duration, "all clear ✓"},
	} {
		out := Invaders(th, 100, 30, "v1.2.3", "press ? anywhere", tc.at)
		plain := ansi.Strip(out)
		lines := strings.Split(plain, "\n")
		if len(lines) != 30 {
			t.Errorf("%v: %d lines", tc.at, len(lines))
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w != 100 {
				t.Errorf("%v: line %d is %d cells wide", tc.at, i, w)
			}
		}
		for _, want := range []string{tc.want, "lazyobs v1.2.3", "tip: press ? anywhere", "▀"} {
			if !strings.Contains(plain, want) {
				t.Errorf("%v: misses %q:\n%s", tc.at, want, plain)
			}
		}
	}
	// Too small for the scene: the still logo.
	if out := ansi.Strip(Invaders(th, 60, 30, "v1", "", 0)); strings.Contains(out, "bugs left") || !strings.Contains(out, "lazyobs v1") {
		t.Errorf("small terminal:\n%s", out)
	}
}

// TestInvadersPreview writes a few frames as SVG when SPLASH_FRAMES is set.
func TestInvadersPreview(t *testing.T) {
	dir := os.Getenv("SPLASH_FRAMES")
	if dir == "" {
		t.Skip("SPLASH_FRAMES is not set")
	}
	th := theme.New(true)
	for _, at := range []time.Duration{0, 1200 * time.Millisecond, fireAt(6) + bulletFlight/2, hitAt(8) + 50*time.Millisecond, Duration} {
		svg := uitest.SVG(Invaders(th, 80, 26, "v0.3.0", Tips[0], at), 80, 26, "lazyobs — "+at.String())
		if err := os.WriteFile(dir+"/frame-"+at.String()+".svg", []byte(svg), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
