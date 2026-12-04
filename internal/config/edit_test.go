package config_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/CentreonLabs/lazyobs/internal/config"
	"github.com/CentreonLabs/lazyobs/internal/secret"
)

func ptr(s string) *string { return &s }

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestUseContextPreservesFile(t *testing.T) {
	_, path := setup(t)
	if err := config.UseContext(path, "inline"); err != nil {
		t.Fatal(err)
	}
	got := read(t, path)
	for _, want := range []string{"# my lazyobs config", "current-context: inline", "token: inline-token-value", "token-command: pass show staging"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q after edit:\n%s", want, got)
		}
	}
	if err := config.UseContext(path, "nope"); err == nil {
		t.Error("unknown context must fail")
	}
}

func TestSetContextCreatesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.yaml")
	if err := config.SetContext(path, "dev", config.ContextUpdate{Org: ptr("dev-org"), TokenFile: ptr("~/.config/lazyobs/token")}); err != nil {
		t.Fatal(err)
	}
	f, found, err := config.ReadFile(path)
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if f.CurrentContext != "dev" || f.Contexts["dev"].Org != "dev-org" || f.Contexts["dev"].TokenFile != "~/.config/lazyobs/token" {
		t.Fatalf("unexpected %+v", f)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
			t.Errorf("mode = %v, want 0600", info.Mode().Perm())
		}
	}
}

func TestSetContextUpdates(t *testing.T) {
	_, path := setup(t)
	// Switching to a token command drops the inline token; an empty URL removes the key.
	err := config.SetContext(path, "inline", config.ContextUpdate{TokenCommand: ptr("op read x"), URL: ptr("https://u.example.com")})
	if err != nil {
		t.Fatal(err)
	}
	if err := config.SetContext(path, "staging", config.ContextUpdate{URL: ptr("")}); err != nil {
		t.Fatal(err)
	}
	f, _, err := config.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	in := f.Contexts["inline"]
	if !in.Token.IsZero() || in.TokenCommand != "op read x" || in.URL != "https://u.example.com" || in.Org != "inline-org" {
		t.Errorf("inline = %+v", in)
	}
	if f.Contexts["staging"].URL != "" || f.CurrentContext != "prod" {
		t.Errorf("staging url=%q current=%q", f.Contexts["staging"].URL, f.CurrentContext)
	}
	if !strings.Contains(read(t, path), "# my lazyobs config") {
		t.Error("comment lost")
	}
}

func TestSetSettingAndDeleteContext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	for _, name := range []string{"b", "a", "c"} {
		org := "org-" + name
		if err := config.SetContext(path, name, config.ContextUpdate{Org: &org}); err != nil {
			t.Fatal(err)
		}
	}
	if err := config.UseContext(path, "b"); err != nil {
		t.Fatal(err)
	}
	if err := config.SetSetting(path, "splash", "matrix"); err != nil {
		t.Fatal(err)
	}
	if err := config.SetSetting(path, "contexts", "x"); err == nil {
		t.Error("contexts is not a setting")
	}
	cur, err := config.DeleteContext(path, "c") // not the current one
	if err != nil || cur != "b" {
		t.Fatalf("cur = %q, %v", cur, err)
	}
	cur, err = config.DeleteContext(path, "b") // the current one: the first left
	if err != nil || cur != "a" {
		t.Fatalf("cur = %q, %v", cur, err)
	}
	f, _, err := config.ReadFile(path)
	if err != nil || f.Splash != "matrix" || f.CurrentContext != "a" || len(f.Contexts) != 1 {
		t.Fatalf("file = %+v, %v", f, err)
	}
	if cur, err = config.DeleteContext(path, "a"); err != nil || cur != "" {
		t.Fatalf("last one: %q, %v", cur, err)
	}
	if err := config.SetSetting(path, "splash", ""); err != nil {
		t.Fatal(err)
	}
	if f, _, _ := config.ReadFile(path); f.Splash != "" || f.CurrentContext != "" {
		t.Errorf("file = %+v", f)
	}
	if _, err := config.DeleteContext(path, "nope"); err == nil {
		t.Error("unknown context")
	}
}

func TestTokenKeychain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	org, file, kc := "acme", "/tmp/token", "prod"
	if err := config.SetContext(path, "prod", config.ContextUpdate{Org: &org, TokenFile: &file}); err != nil {
		t.Fatal(err)
	}
	if err := config.SetContext(path, "prod", config.ContextUpdate{TokenKeychain: &kc}); err != nil {
		t.Fatal(err)
	}
	f, _, err := config.ReadFile(path)
	if c := f.Contexts["prod"]; err != nil || c.TokenKeychain != "prod" || c.TokenFile != "" {
		t.Fatalf("context = %+v, %v", c, err)
	}
	defer config.SetReadKeychain(func(account string) (secret.String, error) {
		if account != "prod" {
			return secret.String{}, errors.New("not found")
		}
		return secret.New("kc-token"), nil
	})()
	env := config.Env{Getenv: func(k string) string {
		if k == config.EnvConfig {
			return path
		}
		return ""
	}}
	r, err := config.Resolve(context.Background(), config.Overrides{}, env)
	if err != nil || r.Token.Reveal() != "kc-token" || r.TokenSource != "Windows Credential Manager" {
		t.Fatalf("resolved %+v, %v", r, err)
	}
	// Back to a file: the keychain entry goes from the configuration.
	if err := config.SetContext(path, "prod", config.ContextUpdate{TokenFile: &file}); err != nil {
		t.Fatal(err)
	}
	if f, _, _ := config.ReadFile(path); f.Contexts["prod"].TokenKeychain != "" {
		t.Error("one token source at a time")
	}
}
