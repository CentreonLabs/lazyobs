package connect

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
	"github.com/CentreonLabs/lazyobs/internal/ui/uitest"
)

const token = "s3cr3t-T0KEN"

type harness struct {
	m    *Model
	got  []Request
	fail error
	out  []tea.Msg
}

func newHarness(opts Options) *harness {
	h := &harness{}
	opts.Theme = theme.New(true)
	opts.DefaultURL = "https://api.example.com"
	opts.Connect = func(_ context.Context, r Request) (string, error) {
		h.got = append(h.got, r)
		return "macOS Keychain", h.fail
	}
	h.m = New(opts)
	return h
}

// send delivers a message and runs the resulting commands.
func (h *harness) send(msg tea.Msg) {
	cmd := h.m.Update(msg)
	for cmd != nil {
		out := cmd()
		cmd = nil
		switch out := out.(type) {
		case resultMsg:
			cmd = h.m.Update(out)
		case DoneMsg, CancelMsg, DemoMsg:
			h.out = append(h.out, out)
		}
	}
}

func (h *harness) typeText(s string) {
	for _, r := range s {
		h.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func (h *harness) keys(ks ...string) {
	for _, k := range ks {
		h.send(uitest.Key(k))
	}
}

func (h *harness) screen() string { return ansi.Strip(h.m.View(100, 30)) }

func TestConnect(t *testing.T) {
	h := newHarness(Options{})
	h.typeText("my-org")
	h.keys("enter") // to the token
	h.send(tea.PasteMsg{Content: token})
	if s := h.screen(); strings.Contains(s, token) || !strings.Contains(s, "••••") {
		t.Fatalf("the token must be masked:\n%s", s)
	}
	h.keys("enter")
	if len(h.got) != 1 {
		t.Fatalf("connect called %d times", len(h.got))
	}
	r := h.got[0]
	if r.Org != "my-org" || r.Token.Reveal() != token || r.Name != "my-org" || r.URL != "" {
		t.Errorf("request = %+v", r)
	}
	if len(h.out) != 1 || h.out[0] != (DoneMsg{Name: "my-org", Org: "my-org", Where: "macOS Keychain"}) {
		t.Errorf("out = %+v", h.out)
	}
}

func TestConnectErrors(t *testing.T) {
	h := newHarness(Options{Exists: func(n string) bool { return n == "prod" }})
	h.keys("enter", "enter") // nothing typed
	if s := h.screen(); !strings.Contains(s, "organization code is 1 to 50") || len(h.got) != 0 {
		t.Errorf("empty org:\n%s", s)
	}
	h.typeText("prod")
	h.keys("tab")
	h.typeText(token)
	h.keys("enter")
	if s := h.screen(); !strings.Contains(s, "already saved as “prod”") {
		t.Errorf("taken name:\n%s", s)
	}
	h.typeText("prod-2") // the name field has the focus
	h.fail = errors.New("api: 401 Unauthorized (the API token is missing, invalid or expired)")
	h.keys("enter")
	if s := h.screen(); !strings.Contains(s, "401 Unauthorized") || len(h.out) != 0 {
		t.Errorf("failed connection:\n%s", s)
	}
	if h.got[0].Name != "prod-2" {
		t.Errorf("request = %+v", h.got[0])
	}
}

func TestSaysWhereTheTokenGoes(t *testing.T) {
	h := newHarness(Options{TokenStore: "a file only you can read (no system keychain found)"})
	if s := h.screen(); !strings.Contains(s, "The token goes to a file only you can read (no system keychain found),") {
		t.Errorf("message:\n%s", s)
	}
	if s := newHarness(Options{TokenStore: "the Windows Credential Manager"}).screen(); !strings.Contains(s, "goes to the Windows Credential Manager,") {
		t.Errorf("message:\n%s", s)
	}
}

func TestCancelAndDemo(t *testing.T) {
	h := newHarness(Options{})
	h.keys("esc", "ctrl+d")
	if len(h.out) != 0 || strings.Contains(h.screen(), "esc cancel") {
		t.Errorf("first start: no cancel, no demo: %+v", h.out)
	}
	h = newHarness(Options{Cancellable: true, OfferDemo: true})
	if s := h.screen(); !strings.Contains(s, "esc cancel") || !strings.Contains(s, "ctrl+d try the demo") {
		t.Errorf("hints:\n%s", s)
	}
	h.keys("ctrl+d", "esc")
	if len(h.out) != 2 || h.out[0] != (DemoMsg{}) || h.out[1] != (CancelMsg{}) {
		t.Errorf("out = %+v", h.out)
	}
}
