package keychain

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/CentreonLabs/lazyobs/internal/secret"
)

const token = "abc.DEF_123-xyz="

type call struct {
	stdin string
	args  []string
}

// fake records the calls and plays a keychain holding what was stored.
type fake struct {
	calls  []call
	stored string
	fail   error
}

func (f *fake) run(_ context.Context, stdin, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, call{stdin, append([]string{name}, args...)})
	if f.fail != nil {
		return nil, f.fail
	}
	switch {
	case name == "security" && len(args) == 1 && args[0] == "-i":
		if i := strings.Index(stdin, `-w "`); i >= 0 {
			f.stored = strings.TrimSuffix(strings.TrimSpace(stdin[i+4:]), `"`)
		}
	case name == "security":
		return []byte(f.stored + "\n"), nil
	}
	return nil, nil
}

func noTool(string) (string, error)  { return "", errors.New("not found") }
func hasTool(string) (string, error) { return "/usr/bin/tool", nil }

func TestMacOSKeychain(t *testing.T) {
	f := &fake{}
	k := Keychain{GOOS: "darwin", Run: f.run, LookPath: noTool}
	saved, err := k.Save(context.Background(), "prod", secret.New(token))
	if err != nil {
		t.Fatal(err)
	}
	if saved.TokenCommand != "security find-generic-password -s lazyobs -a prod -w" || saved.TokenFile != "" {
		t.Errorf("saved = %+v", saved)
	}
	for _, c := range f.calls {
		if strings.Contains(strings.Join(c.args, " "), token) {
			t.Errorf("the token is on a command line: %v", c.args)
		}
	}
	if !strings.Contains(f.calls[0].stdin, `-s lazyobs -a prod`) || f.stored != token {
		t.Errorf("stdin = %q, stored %q", f.calls[0].stdin, f.stored)
	}
	// A save that silently failed is detected by reading back.
	f2 := &fake{}
	k2 := Keychain{GOOS: "darwin", Run: func(ctx context.Context, stdin, name string, args ...string) ([]byte, error) {
		if len(args) == 1 {
			return nil, nil // security -i "succeeds" without storing
		}
		return f2.run(ctx, stdin, name, args...)
	}, LookPath: noTool}
	if _, err := k2.Save(context.Background(), "prod", secret.New(token)); err == nil {
		t.Error("an unsaved token must be reported")
	}
}

func TestSecretService(t *testing.T) {
	f := &fake{}
	k := Keychain{GOOS: "linux", Run: f.run, LookPath: hasTool}
	saved, err := k.Save(context.Background(), "staging", secret.New(token))
	if err != nil {
		t.Fatal(err)
	}
	if saved.TokenCommand != "secret-tool lookup service lazyobs account staging" {
		t.Errorf("saved = %+v", saved)
	}
	if c := f.calls[0]; c.stdin != token || strings.Contains(strings.Join(c.args, " "), token) {
		t.Errorf("call = %+v", c)
	}
}

func TestFileFallback(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tokens")
	k := Keychain{GOOS: "linux", Run: (&fake{}).run, LookPath: noTool, Dir: dir}
	saved, err := k.Save(context.Background(), "prod", secret.New(token))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(saved.TokenFile)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" { // no Unix modes there
		if info.Mode().Perm() != 0o600 {
			t.Errorf("token file mode %v", info.Mode().Perm())
		}
		if dirInfo, _ := os.Stat(dir); dirInfo.Mode().Perm() != 0o700 {
			t.Errorf("token dir mode %v", dirInfo.Mode().Perm())
		}
	}
	if b, _ := os.ReadFile(saved.TokenFile); strings.TrimSpace(string(b)) != token {
		t.Error("token file content")
	}
}

func TestRejectsUnsafeInput(t *testing.T) {
	k := Keychain{GOOS: "darwin", Run: (&fake{}).run, LookPath: noTool}
	for _, tc := range []struct{ account, token string }{
		{"prod; rm -rf ~", token},
		{"", token},
		{"prod", `ab" -U -s x`},
		{"prod", "with space"},
	} {
		if _, err := k.Save(context.Background(), tc.account, secret.New(tc.token)); err == nil {
			t.Errorf("%q / %q accepted", tc.account, tc.token)
		}
	}
}

func TestErrorsDoNotLeakTheToken(t *testing.T) {
	f := &fake{fail: errors.New("boom")}
	k := Keychain{GOOS: "darwin", Run: f.run, LookPath: noTool}
	_, err := k.Save(context.Background(), "prod", secret.New(token))
	if err == nil || strings.Contains(err.Error(), token) {
		t.Errorf("err = %v", err)
	}
}

func TestForgetOnlyWhatLazyobsSaved(t *testing.T) {
	f := &fake{}
	dir := t.TempDir()
	k := Keychain{GOOS: "darwin", Run: f.run, LookPath: noTool, Dir: dir}
	saved, err := k.Save(context.Background(), "prod", secret.New(token))
	if err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	if err := k.Forget(context.Background(), "prod", saved); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 || strings.Join(f.calls[0].args, " ") != "security delete-generic-password -s lazyobs -a prod" {
		t.Errorf("calls = %+v", f.calls)
	}
	// Somebody else's token command or file: untouched.
	f.calls = nil
	mine := filepath.Join(t.TempDir(), "my-token")
	_ = os.WriteFile(mine, []byte("x"), 0o600)
	for _, s := range []Saved{{TokenCommand: "op read op://vault/token"}, {TokenFile: mine}} {
		if err := k.Forget(context.Background(), "prod", s); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(mine); err != nil || len(f.calls) != 0 {
		t.Errorf("foreign tokens touched: %v %+v", err, f.calls)
	}
	// Its own token files go.
	file := Keychain{GOOS: "plan9", Run: f.run, LookPath: noTool, Dir: dir}
	s, err := file.Save(context.Background(), "staging", secret.New(token))
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Forget(context.Background(), "staging", s); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.TokenFile); !os.IsNotExist(err) {
		t.Errorf("token file still there: %v", err)
	}
}

// fakeCreds is a Credential Manager in memory.
type fakeCreds map[string][]byte

func (f fakeCreds) Write(target, _ string, s []byte) error {
	f[target] = append([]byte(nil), s...)
	return nil
}

func (f fakeCreds) Read(target string) ([]byte, error) {
	b, ok := f[target]
	if !ok {
		return nil, ErrNotFound
	}
	return b, nil
}
func (f fakeCreds) Delete(target string) error { delete(f, target); return nil }

func TestWindowsCredentialManager(t *testing.T) {
	creds := fakeCreds{}
	k := Keychain{GOOS: "windows", Run: (&fake{}).run, LookPath: noTool, Credentials: creds}
	if where, ok := k.Destination(); where != "Windows Credential Manager" || !ok {
		t.Errorf("destination = %q %v", where, ok)
	}
	saved, err := k.Save(context.Background(), "prod", secret.New(token))
	if err != nil {
		t.Fatal(err)
	}
	if saved.TokenKeychain != "prod" || saved.TokenCommand != "" || saved.TokenFile != "" || string(creds["lazyobs:prod"]) != token {
		t.Fatalf("saved = %+v, creds = %v", saved, creds)
	}
	got, err := readCredentialFrom(creds, "prod")
	if err != nil || got.Reveal() != token {
		t.Fatalf("read = %v", err)
	}
	if err := k.Forget(context.Background(), "prod", saved); err != nil || len(creds) != 0 {
		t.Fatalf("forget: %v, %v", err, creds)
	}
	if _, err := readCredentialFrom(creds, "prod"); !errors.Is(err, ErrNotFound) || strings.Contains(err.Error(), token) {
		t.Errorf("read after forget: %v", err)
	}
}

func TestDestination(t *testing.T) {
	for _, tc := range []struct {
		goos   string
		look   func(string) (string, error)
		where  string
		secure bool
	}{
		{"darwin", noTool, "macOS Keychain", true},
		{"linux", hasTool, "Secret Service", true},
		{"linux", noTool, "a file only you can read", false},
		{"freebsd", hasTool, "a file only you can read", false},
	} {
		where, secure := Keychain{GOOS: tc.goos, LookPath: tc.look}.Destination()
		if where != tc.where || secure != tc.secure {
			t.Errorf("%s: %q %v", tc.goos, where, secure)
		}
	}
}
