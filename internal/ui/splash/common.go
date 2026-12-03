package splash

import (
	"fmt"
	"strings"
	"time"

	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
)

const appName = "lazyobs"

// Tips are shown under the animations, one at a time.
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

func clamp01(f float64) float64 { return max(0, min(f, 1)) }

// Animation is a startup animation: a frame for any elapsed time, filling
// width×height.
type Animation struct {
	Name   string
	Length time.Duration
	Frame  func(th *theme.Theme, width, height int, version, tip string, t time.Duration) string
}

// Animations are the startup animations, in the order they take turns.
var Animations = []Animation{
	{"invaders", Duration, Invaders},
	{"logo", AnimationLength, AnimatedLogo},
	{"matrix", RainLength, LogRain},
}

// Find returns the animation named name.
func Find(name string) (Animation, error) {
	var names []string
	for _, a := range Animations {
		if a.Name == name {
			return a, nil
		}
		names = append(names, a.Name)
	}
	return Animation{}, fmt.Errorf("unknown splash %q: one of %s, rotate or off", name, strings.Join(names, ", "))
}
