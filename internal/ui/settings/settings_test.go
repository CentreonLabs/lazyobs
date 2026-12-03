package settings

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/ui/connect"
	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
	"github.com/CentreonLabs/lazyobs/internal/ui/uitest"
)

type harness struct {
	m       app.Modal
	saved   map[string]string
	urls    []string
	reopens int
	removed int
}

func newHarness(org *Org) *harness {
	h := &harness{saved: map[string]string{}}
	th := theme.New(true)
	h.m = New(Options{
		Theme: th, Org: org, DefaultURL: "https://api.example.com",
		Choices: []Choice{
			{Key: "splash", Label: "Startup animation", Values: []string{"rotate", "invaders", "logo", "matrix", "off"}},
			{Key: "logo-font", Label: "Logo in the header", Values: []string{"auto", "on", "off"}, Value: "off"},
		},
		SetChoice: func(k, v string) error { h.saved[k] = v; return nil },
		SetURL:    func(url string) tea.Cmd { h.urls = append(h.urls, url); return nil },
		TokenForm: func() *connect.Model {
			return connect.New(connect.Options{
				Theme: th, Cancellable: true, Prefill: &connect.Request{Name: "prod", Org: "acme"},
				Connect: func(context.Context, connect.Request) (string, error) { return "keychain", nil },
			})
		},
		Reopen: func(where string) tea.Cmd {
			if where == "keychain" {
				h.reopens++
			}
			return nil
		},
		Remove: func() tea.Cmd { h.removed++; return nil },
	})
	return h
}

func (h *harness) send(msg tea.Msg) {
	var cmd tea.Cmd
	h.m, cmd = h.m.Update(msg)
	for cmd != nil && h.m != nil {
		out := cmd()
		if b, ok := out.(tea.BatchMsg); ok {
			if len(b) == 0 {
				return
			}
			out = b[0]()
		}
		if out == nil {
			return
		}
		h.m, cmd = h.m.Update(out)
	}
}

func (h *harness) keys(ks ...string) {
	for _, k := range ks {
		h.send(uitest.Key(k))
	}
}

func (h *harness) screen() string { return ansi.Strip(h.m.Box(100, 30)) }

var prod = &Org{Name: "prod", Org: "acme", TokenWhere: "macOS Keychain"}

func TestChoices(t *testing.T) {
	h := newHarness(nil) // the demo: no organization settings
	s := h.screen()
	if !strings.Contains(s, "no settings of its own") || strings.Contains(s, "API URL") {
		t.Errorf("demo:\n%s", s)
	}
	h.keys("right") // the splash, first item
	if h.saved["splash"] != "invaders" || !strings.Contains(h.screen(), "Startup animation: invaders (saved)") {
		t.Errorf("saved = %v", h.saved)
	}
	h.keys("left") // back to the default: removed from the configuration
	if v, ok := h.saved["splash"]; !ok || v != "" {
		t.Errorf("default = %q %v", v, ok)
	}
	h.keys("j", "enter") // logo: off → auto (wraps), the default
	if h.saved["logo-font"] != "" || !strings.Contains(h.screen(), "‹ auto ›") {
		t.Errorf("logo = %q:\n%s", h.saved["logo-font"], h.screen())
	}
	h.keys("esc")
	if h.m != nil {
		t.Error("esc closes")
	}
}

func TestOrganizationSettings(t *testing.T) {
	h := newHarness(prod)
	s := h.screen()
	for _, want := range []string{"Organization prod", "acme", "https://api.example.com (default)", "in the macOS Keychain"} {
		if !strings.Contains(s, want) {
			t.Errorf("misses %q:\n%s", want, s)
		}
	}
	h.keys("enter") // edit the URL
	for _, r := range "http://x" {
		h.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	h.keys("enter")
	if !strings.Contains(h.screen(), "must start with https://") || len(h.urls) != 0 {
		t.Fatalf("http refused:\n%s", h.screen())
	}
	h.keys("ctrl+u")
	for _, r := range "https://api.other.com/" {
		h.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	h.keys("enter")
	if len(h.urls) != 1 || h.urls[0] != "https://api.other.com" || h.m != nil {
		t.Errorf("urls = %v", h.urls)
	}
}

func TestReplaceTokenAndRemove(t *testing.T) {
	h := newHarness(prod)
	h.keys("j", "enter")
	if s := h.screen(); !strings.Contains(s, "› API token") || !strings.Contains(s, "acme") {
		t.Fatalf("the form is prefilled, on the token:\n%s", s)
	}
	h.send(tea.PasteMsg{Content: "new-token"})
	h.keys("enter")
	if h.reopens != 1 || h.m != nil {
		t.Errorf("reopens = %d", h.reopens)
	}

	h = newHarness(prod)
	h.keys("j", "j", "enter")
	if !strings.Contains(h.screen(), "Remove prod and its token? y to confirm") {
		t.Fatalf("confirmation:\n%s", h.screen())
	}
	h.keys("n")
	if h.removed != 0 || !strings.Contains(h.screen(), "kept") {
		t.Errorf("n keeps it")
	}
	h.keys("enter", "y")
	if h.removed != 1 || h.m != nil {
		t.Errorf("removed = %d", h.removed)
	}
}
