package cli

import (
	"github.com/CentreonLabs/lazyobs/internal/config"
	"github.com/CentreonLabs/lazyobs/internal/session"
	"github.com/CentreonLabs/lazyobs/internal/ui/splash"
)

// Splash settings besides the names of the animations.
const (
	splashRotate = "rotate"
	splashOff    = "off"
)

// chooseSplash picks the startup animation for a setting (rotate when
// empty, off, or a name) given the one played last: in rotation, the next
// one. ok is false when there is none to play.
func chooseSplash(setting, last string) (anim splash.Animation, ok bool, err error) {
	switch setting {
	case splashOff:
		return splash.Animation{}, false, nil
	case "", splashRotate:
		next := 0
		for i, a := range splash.Animations {
			if a.Name == last {
				next = (i + 1) % len(splash.Animations)
			}
		}
		return splash.Animations[next], true, nil
	}
	anim, err = splash.Find(setting)
	return anim, err == nil, err
}

// pickSplash applies the command line (--no-splash, --splash) and the
// configuration, and records the animation played so that the next start
// plays the following one.
func (a *app) pickSplash(opts tuiOptions, store session.Store) (splash.Animation, bool, error) {
	if opts.noSplash {
		return splash.Animation{}, false, nil
	}
	setting := opts.splash
	if setting == "" {
		if f, _, err := config.ReadFile(a.configPath()); err == nil {
			setting = f.Splash
		}
	}
	anim, ok, err := chooseSplash(setting, store.LastSplash())
	if ok {
		_ = store.SetLastSplash(anim.Name) // only the rotation suffers if it fails
	}
	return anim, ok, err
}
