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

func blocks(s string) int { return strings.Count(s, "▀") + strings.Count(s, "▄") }

func TestLogRainFrames(t *testing.T) {
	th := theme.New(true)
	frame := func(at time.Duration) string { return LogRain(th, 100, 30, "v1.2.3", "press ?", at) }
	check := func(at time.Duration, out string) []string {
		t.Helper()
		lines := strings.Split(ansi.Strip(out), "\n")
		if len(lines) != 30 {
			t.Fatalf("%v: %d lines", at, len(lines))
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w != 100 {
				t.Fatalf("%v: line %d is %d cells wide", at, i, w)
			}
		}
		return lines
	}
	// Early: rain only, made of log fragments.
	early := strings.Join(check(500*time.Millisecond, frame(500*time.Millisecond)), "\n")
	if filled := 100*30 - strings.Count(early, " "); blocks(early) != 0 || filled < 100*30/8 {
		t.Errorf("early frame should be rain only:\n%s", early)
	}
	// The logo decodes cell by cell.
	full, _ := Logo(maxLogo)
	want := blocks(ansi.Strip(strings.Join(full, "\n")))
	prev := 0
	for at := logoFrom; at <= logoFrom+logoSpread; at += 100 * time.Millisecond {
		n := blocks(ansi.Strip(frame(at)))
		if n < prev {
			t.Fatalf("the logo lost cells at %v", at)
		}
		prev = n
	}
	end := strings.Join(check(RainLength, frame(RainLength)), "\n")
	if n := blocks(end); n != want {
		t.Errorf("the logo has %d cells at the end, want %d", n, want)
	}
	for _, s := range []string{"lazyobs v1.2.3", "Centreon observability in your terminal", "tip: press ?"} {
		if !strings.Contains(end, s) {
			t.Errorf("end misses %q:\n%s", s, end)
		}
		if strings.Contains(ansi.Strip(frame(nameFrom-300*time.Millisecond)), s) {
			t.Errorf("%q shows before decoding", s)
		}
	}
	// Same time, same frame.
	if a, b := frame(time.Second), frame(time.Second); a != b {
		t.Error("frames must only depend on the time")
	}
	// Tiny terminals do not break it.
	_ = LogRain(th, 10, 3, "v1", "", time.Second)
	_ = LogRain(th, 0, 0, "v1", "", time.Second)
}

func BenchmarkLogRain(b *testing.B) {
	th := theme.New(true)
	for i := 0; b.Loop(); i++ {
		_ = LogRain(th, 200, 60, "v1.2.3", "press ?", time.Duration(i%70)*50*time.Millisecond)
	}
}

// TestLogRainPreview writes a few frames as SVG when SPLASH_FRAMES is set.
func TestLogRainPreview(t *testing.T) {
	dir := os.Getenv("SPLASH_FRAMES")
	if dir == "" {
		t.Skip("SPLASH_FRAMES is not set")
	}
	th := theme.New(true)
	for _, at := range []time.Duration{600 * time.Millisecond, 1300 * time.Millisecond, 2000 * time.Millisecond, RainLength} {
		svg := uitest.SVG(LogRain(th, 90, 30, "v0.3.0", Tips[0], at), 90, 30, "lazyobs — "+at.String())
		if err := os.WriteFile(dir+"/rain-"+at.String()+".svg", []byte(svg), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
