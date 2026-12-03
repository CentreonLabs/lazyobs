package cli

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	tui "github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/config"
	"github.com/CentreonLabs/lazyobs/internal/keychain"
	"github.com/CentreonLabs/lazyobs/internal/secret"
	"github.com/CentreonLabs/lazyobs/internal/ui/connect"
	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
	"github.com/CentreonLabs/lazyobs/internal/ui/uitest"
)

const testToken = "connect-test-token"

// testApp has no system keychain: tokens go to files.
func testApp(t *testing.T, cfg string) *app {
	t.Helper()
	vars := map[string]string{config.EnvConfig: cfg}
	return &app{
		env: config.Env{Getenv: func(k string) string { return vars[k] }},
		out: &bytes.Buffer{}, err: &bytes.Buffer{},
		interactive: func() bool { return true },
		keychain: func(dir string) keychain.Keychain {
			return keychain.Keychain{GOOS: "plan9", Dir: dir, LookPath: func(string) (string, error) { return "", errors.New("none") }}
		},
	}
}

func TestConnectOrgSavesAContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != testToken || r.URL.Path != "/v1/orgs/acme/logs/search" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"unauthorized"}`))
			return
		}
		_, _ = w.Write([]byte(`{"hits":[],"num_hits":0,"errors":[]}`))
	}))
	defer srv.Close()
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	a := testApp(t, cfg)
	if !a.needsOnboarding() {
		t.Fatal("no configuration: onboarding expected")
	}

	// A wrong token saves nothing.
	_, err := a.connectOrg(context.Background(), connect.Request{Name: "acme", URL: srv.URL, Org: "acme", Token: secret.New("wrong")})
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(cfg); err == nil {
		t.Fatal("nothing should be saved after a failed check")
	}

	where, err := a.connectOrg(context.Background(), connect.Request{Name: "acme", URL: srv.URL, Org: "acme", Token: secret.New(testToken)})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(cfg)
	if strings.Contains(string(b), testToken) || !strings.Contains(string(b), "current-context: acme") || !strings.Contains(string(b), "token-file:") {
		t.Errorf("config:\n%s", b)
	}
	if !strings.HasSuffix(where, filepath.Join("tokens", "acme")) {
		t.Errorf("where = %q", where)
	}
	r, err := config.Resolve(context.Background(), config.Overrides{}, a.env)
	if err != nil || r.Org != "acme" || r.Token.Reveal() != testToken || r.URL != srv.URL {
		t.Fatalf("resolved %+v, %v", r, err)
	}
	if a.needsOnboarding() {
		t.Error("a context exists now")
	}
}

func TestOrgPickerSwitchSavesTheCurrentContext(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfg, []byte("current-context: a\ncontexts:\n  a:\n    org: org-a\n    token-file: /dev/null\n  b:\n    org: org-b\n    token-file: /dev/null\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := testApp(t, cfg)
	picker := a.orgPicker(theme.New(true), "a", false)()
	picker, _ = picker.Update(uitest.Key("j"))
	_, cmd := picker.Update(uitest.Key("enter"))
	if cmd == nil {
		t.Fatal("no command")
	}
	exit, ok := cmd().(tui.ExitMsg)
	if !ok || exit.Result != (switchTo{context: "b"}) {
		t.Fatalf("msg = %#v", exit)
	}
	f, _, err := config.ReadFile(cfg)
	if err != nil || f.CurrentContext != "b" {
		t.Errorf("current-context = %q, %v", f.CurrentContext, err)
	}
}

func TestSettingsRemoveTheLastOrganization(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.yaml")
	tokens := filepath.Join(dir, "tokens")
	if err := os.MkdirAll(tokens, 0o700); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join(dir, "my-own-token") // not saved by lazyobs: kept
	_ = os.WriteFile(mine, []byte("x"), 0o600)
	_ = os.WriteFile(filepath.Join(tokens, "a"), []byte("x"), 0o600)
	if err := os.WriteFile(cfg, []byte("current-context: a\ncontexts:\n  a:\n    org: org-a\n    token-file: "+filepath.Join(tokens, "a")+"\n  b:\n    org: org-b\n    token-file: "+mine+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := testApp(t, cfg)
	remove := func(name string) tui.ExitMsg {
		t.Helper()
		w := a.settingsWindow(context.Background(), theme.New(true), name)()
		for _, k := range []string{"j", "j", "enter", "y"} {
			var cmd tea.Cmd
			w, cmd = w.Update(uitest.Key(k))
			if cmd != nil {
				msg, ok := cmd().(tui.ExitMsg)
				if !ok {
					t.Fatalf("msg = %#v", cmd())
				}
				return msg
			}
		}
		t.Fatal("no exit")
		return tui.ExitMsg{}
	}
	if got := remove("a"); got.Result != (switchTo{context: "b"}) {
		t.Errorf("after a: %#v", got)
	}
	if _, err := os.Stat(filepath.Join(tokens, "a")); !os.IsNotExist(err) {
		t.Error("the token file saved by lazyobs should go")
	}
	if got := remove("b"); got.Result != (switchTo{onboard: true}) {
		t.Errorf("after b: %#v", got)
	}
	if _, err := os.Stat(mine); err != nil {
		t.Error("a token file of the user must stay")
	}
	if !a.needsOnboarding() {
		t.Error("no organization left")
	}
}

func TestNoOnboardingWithoutATerminal(t *testing.T) {
	a := testApp(t, filepath.Join(t.TempDir(), "config.yaml"))
	a.interactive = func() bool { return false }
	if a.needsOnboarding() {
		t.Error("a script must get the error, not a form")
	}
}
