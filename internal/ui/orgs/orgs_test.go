package orgs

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
	m        app.Modal
	switched []string
	demo     int
}

func newHarness(current string, demo bool) *harness {
	h := &harness{}
	th := theme.New(true)
	h.m = New(Options{
		Theme:   th,
		Entries: []Entry{{Name: "prod", Org: "acme"}, {Name: "staging", Org: "acme-stg", URL: "https://api.example.com"}},
		Current: current, Demo: demo,
		NewForm: func() *connect.Model {
			return connect.New(connect.Options{
				Theme: th, Cancellable: true,
				Connect: func(context.Context, connect.Request) (string, error) { return "keychain", nil },
			})
		},
		Switch: func(name string) tea.Cmd { h.switched = append(h.switched, name); return nil },
		Added: func(name, _, where string) tea.Cmd {
			h.switched = append(h.switched, name+" ("+where+")")
			return nil
		},
		OpenDemo: func() tea.Cmd { h.demo++; return nil },
	})
	return h
}

// send delivers msg and the messages of the commands it returns.
func (h *harness) send(msg tea.Msg) {
	var cmd tea.Cmd
	h.m, cmd = h.m.Update(msg)
	for cmd != nil && h.m != nil {
		out := cmd()
		if batch, ok := out.(tea.BatchMsg); ok {
			if len(batch) == 0 {
				return
			}
			out = batch[0]()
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

func TestPickerListsAndSwitches(t *testing.T) {
	h := newHarness("prod", false)
	s := h.screen()
	for _, want := range []string{"Organizations", "● prod", "acme", "staging", "https://api.example.com", "+ Add an organization", "Demo data"} {
		if !strings.Contains(s, want) {
			t.Errorf("picker misses %q:\n%s", want, s)
		}
	}
	h.keys("enter") // the open one: just closes
	if h.m != nil || len(h.switched) != 0 {
		t.Fatalf("enter on the current organization should close: %v", h.switched)
	}
	h = newHarness("prod", false)
	h.keys("j", "enter")
	if h.m != nil || len(h.switched) != 1 || h.switched[0] != "staging" {
		t.Errorf("switched = %v", h.switched)
	}
	h = newHarness("prod", false)
	h.keys("k", "enter") // wraps to the demo
	if h.demo != 1 {
		t.Errorf("demo = %d", h.demo)
	}
}

func TestPickerAddsAnOrganization(t *testing.T) {
	h := newHarness("", true)
	if s := h.screen(); !strings.Contains(s, "● Demo data") {
		t.Errorf("the demo is open:\n%s", s)
	}
	h.keys("a")
	if s := h.screen(); !strings.Contains(s, "Connect to a Centreon organization") {
		t.Fatalf("a should open the form:\n%s", s)
	}
	h.keys("esc")
	if s := h.screen(); !strings.Contains(s, "Organizations") {
		t.Fatalf("esc in the form goes back to the list:\n%s", s)
	}
	h.keys("a")
	for _, r := range "newco" {
		h.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	h.keys("tab")
	h.send(tea.PasteMsg{Content: "tok"})
	h.keys("enter")
	if len(h.switched) != 1 || h.switched[0] != "newco (keychain)" || h.m != nil {
		t.Errorf("a saved organization opens: %v", h.switched)
	}
}

func TestPickerClick(t *testing.T) {
	h := newHarness("prod", false)
	box := h.screen()
	lines := strings.Split(box, "\n")
	y := -1
	for i, l := range lines {
		if strings.Contains(l, "staging") {
			y = i
		}
	}
	top := (30 - len(lines)) / 2
	h.send(tea.MouseClickMsg{X: 50, Y: top + y, Button: tea.MouseLeft})
	if len(h.switched) != 1 || h.switched[0] != "staging" {
		t.Errorf("click: %v", h.switched)
	}
}
