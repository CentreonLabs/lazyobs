package cli

import (
	"context"
	"net/http"
	"time"

	tea "charm.land/bubbletea/v2"

	tui "github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/config"
	"github.com/CentreonLabs/lazyobs/internal/session"
	"github.com/CentreonLabs/lazyobs/internal/update"
)

// envNoUpdateCheck set to anything stops the check for new releases.
const envNoUpdateCheck = "LAZYOBS_NO_UPDATE_CHECK"

// updateHint tells how to update; lazyobs does not install by itself yet.
const updateHint = "run the install command again (README, Installation)"

// updateCheck returns the command telling whether a release newer than
// current is out, or nil when there is nothing to do: a development build,
// or checks turned off. Releases are looked up at most once per
// update.Every; in between, the latest one seen is used.
func updateCheck(ctx context.Context, current string, enabled bool, store session.Store, now time.Time,
	latest func(context.Context) (string, error),
) tea.Cmd {
	if !enabled || !update.IsRelease(current) {
		return nil
	}
	available := func(v string) tea.Msg {
		if update.Newer(current, v) {
			return tui.UpdateAvailableMsg{Version: v, Current: current, Hint: updateHint}
		}
		return nil
	}
	if at, seen := store.LastUpdateCheck(); now.Sub(at) < update.Every && now.After(at) {
		if available(seen) == nil {
			return nil
		}
		return func() tea.Msg { return available(seen) }
	}
	return func() tea.Msg {
		v, err := latest(ctx)
		if err != nil {
			return nil // offline, behind a proxy...: say nothing, try next time
		}
		_ = store.SetUpdateCheck(now, v)
		return available(v)
	}
}

// updateCheckEnabled reads the update-check setting and its variable.
func (a *app) updateCheckEnabled(cfg *config.File) bool {
	if a.env.Getenv(envNoUpdateCheck) != "" {
		return false
	}
	return cfg == nil || cfg.UpdateCheck == nil || *cfg.UpdateCheck
}

func latestRelease(ctx context.Context) (string, error) {
	return update.Latest(ctx, http.DefaultClient, update.ReleasesURL)
}
