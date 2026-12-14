package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/CentreonLabs/lazyobs/internal/api/cim"
	tui "github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/config"
	"github.com/CentreonLabs/lazyobs/internal/obs/resources"
	"github.com/CentreonLabs/lazyobs/internal/session"
	"github.com/CentreonLabs/lazyobs/internal/source/fake"
	"github.com/CentreonLabs/lazyobs/internal/source/remote"
	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
	"github.com/CentreonLabs/lazyobs/internal/ui/views/resourcesview"
)

const signalResources = "Resources"

// runInfraSession runs the interface on a Centreon Infra Monitoring
// platform, or on the infra demo when r is nil.
func (a *app) runInfraSession(ctx context.Context, opts tuiOptions, r *config.Resolved) (*switchTo, error) {
	var (
		src               resources.Reader
		label, sessionKey string
		current           string
	)
	if r == nil {
		f := fake.NewResources(nil)
		f.Latency = 150 * time.Millisecond
		src, label, sessionKey = f, "infra demo", "demo-infra"
	} else {
		client, err := cim.New(r.URL, r.Token, cim.Options{CAFile: r.CAFile})
		if err != nil {
			return nil, err
		}
		src, current = remote.NewResources(client), r.Context
		label, sessionKey = platformLabel(r.URL), "infra:"+r.URL
		if r.Context != "" {
			label, sessionKey = r.Context+" · "+label, "context:"+r.Context
		}
	}

	th := theme.New(true)
	store := session.Store{Path: session.DefaultPath(a.env.Getenv)}
	key := sessionKey + "#resources"
	viewOpts := resourcesview.Options{Source: src, Theme: th}
	view := resourcesview.New(viewOpts)
	if !opts.fresh {
		if saved, ok, _ := store.Load(key); ok && len(saved.Tabs) > 0 {
			var st resourcesview.State
			if json.Unmarshal(saved.Tabs[0], &st) == nil {
				view = resourcesview.Restore(viewOpts, st)
			}
		}
	}
	root := tui.New(label, th, tui.Tab{Title: signalResources, View: view})
	runErr := a.runRoot(ctx, root, th, opts, store, current)
	if err := saveView(store, key, view.Snapshot()); err != nil {
		fmt.Fprintln(a.err, "warning: could not save the session:", err)
	}
	return endSession(root, runErr)
}

// platformLabel names a platform by its host.
func platformLabel(webURL string) string {
	if u, err := url.Parse(webURL); err == nil && u.Host != "" {
		return u.Host
	}
	return webURL
}
