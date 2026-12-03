package cli

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	tui "github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/session"
)

func TestUpdateCheck(t *testing.T) {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	store := session.Store{Path: filepath.Join(t.TempDir(), "state.json")}
	calls := 0
	latest := func(v string, err error) func(context.Context) (string, error) {
		return func(context.Context) (string, error) { calls++; return v, err }
	}
	if cmd := updateCheck(context.Background(), "v0.3.0", false, store, now, latest("v0.4.0", nil)); cmd != nil {
		t.Error("turned off: no check")
	}
	if cmd := updateCheck(context.Background(), "v0.2.0-1-gcc353a6", true, store, now, latest("v0.4.0", nil)); cmd != nil {
		t.Error("development build: no check")
	}
	// Offline: nothing said, nothing remembered.
	if msg := updateCheck(context.Background(), "v0.3.0", true, store, now, latest("", errors.New("offline")))(); msg != nil {
		t.Errorf("offline: %v", msg)
	}
	if at, _ := store.LastUpdateCheck(); !at.IsZero() {
		t.Error("a failed check must not count")
	}
	msg := updateCheck(context.Background(), "v0.3.0", true, store, now, latest("v0.4.0", nil))()
	if got, ok := msg.(tui.UpdateAvailableMsg); !ok || got.Version != "v0.4.0" || got.Current != "v0.3.0" {
		t.Fatalf("msg = %#v", msg)
	}
	// Within a day: from the cache, no request.
	calls = 0
	cmd := updateCheck(context.Background(), "v0.3.0", true, store, now.Add(time.Hour), latest("v9.9.9", nil))
	if cmd == nil || calls != 0 {
		t.Fatalf("cached: cmd %v, %d calls", cmd != nil, calls)
	}
	if got := cmd().(tui.UpdateAvailableMsg); got.Version != "v0.4.0" {
		t.Errorf("cached version %s", got.Version)
	}
	if cmd := updateCheck(context.Background(), "v0.4.0", true, store, now.Add(time.Hour), latest("v9.9.9", nil)); cmd != nil {
		t.Error("up to date (cached): nothing to say")
	}
	// A day later: asked again.
	if msg := updateCheck(context.Background(), "v0.4.0", true, store, now.Add(25*time.Hour), latest("v0.4.0", nil))(); msg != nil || calls != 1 {
		t.Errorf("up to date: %v, %d calls", msg, calls)
	}
}
