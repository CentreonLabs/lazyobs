// Package keychain keeps API tokens in the system keychain: the macOS
// Keychain or the Secret Service on Linux (secret-tool), read back by a
// token-command, or the Windows Credential Manager, read back by lazyobs
// itself (token-keychain). Without a keychain, tokens go to files only their
// owner can read, in clear.
//
// Tokens never appear on a command line, where other users could see them
// with ps: they are given to the keychain tools on their standard input.
package keychain

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/CentreonLabs/lazyobs/internal/secret"
)

// Service names the keychain items of lazyobs.
const Service = "lazyobs"

// Saved tells the configuration how to read a token back: one of the two
// is set.
type Saved struct {
	TokenCommand  string // the token is in the keychain, read by this command
	TokenKeychain string // the token is in the Windows Credential Manager, under this name
	TokenFile     string // the token is in this file (mode 0600)
	Where         string // for the user: "macOS Keychain", ...
}

// CredentialStore is the Windows Credential Manager; tests replace it.
type CredentialStore interface {
	Write(target, user string, secret []byte) error
	Read(target string) ([]byte, error)
	Delete(target string) error
}

type winCred struct{}

func (winCred) Write(target, user string, secret []byte) error {
	return writeCredential(target, user, secret)
}
func (winCred) Read(target string) ([]byte, error) { return readCredential(target) }
func (winCred) Delete(target string) error         { return deleteCredential(target) }

// ErrNotFound means no token is saved under that name.
var ErrNotFound = errors.New("no token saved under that name")

// credentialTarget names the Credential Manager entry of an account.
func credentialTarget(account string) string { return Service + ":" + account }

// ReadCredential returns the token saved in the Windows Credential Manager
// under account (a token-keychain of the configuration).
func ReadCredential(account string) (secret.String, error) {
	return readCredentialFrom(winCred{}, account)
}

func readCredentialFrom(store CredentialStore, account string) (secret.String, error) {
	b, err := store.Read(credentialTarget(account))
	if err != nil {
		return secret.String{}, fmt.Errorf("Windows Credential Manager, %s: %w", account, err) //nolint:staticcheck // a proper name
	}
	return secret.New(strings.TrimSpace(string(b))), nil
}

// Keychain stores tokens. Run, LookPath and Dir are injected for tests.
type Keychain struct {
	GOOS string
	// Run runs a program with stdin and returns its standard output.
	Run      func(ctx context.Context, stdin string, name string, args ...string) ([]byte, error)
	LookPath func(name string) (string, error)
	// Dir holds the token files when there is no keychain.
	Dir string
	// Credentials is the Windows Credential Manager.
	Credentials CredentialStore
}

// System is the keychain of this machine; token files go to dir.
func System(goos, dir string) Keychain {
	return Keychain{GOOS: goos, Run: run, LookPath: exec.LookPath, Dir: dir, Credentials: winCred{}}
}

func run(ctx context.Context, stdin, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // security or secret-tool, with checked arguments
	cmd.Stdin = strings.NewReader(stdin)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		// stderr only: stdout may hold a token.
		return nil, fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(errOut.String()))
	}
	return out.Bytes(), nil
}

var (
	// Account names end up in a shell command (the token-command): keep
	// them plain.
	accountRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	// Tokens are quoted for security -i, which has no escape for every
	// character: keep to what API tokens use.
	tokenRe = regexp.MustCompile(`^[A-Za-z0-9._~+/=:-]+$`)
)

const maxTokenLen = 4096

// ErrInvalidToken is returned for tokens with unexpected characters.
var ErrInvalidToken = errors.New("the token has unexpected characters (spaces, quotes...)")

// Save stores the token of account and tells how to read it back.
func (k Keychain) Save(ctx context.Context, account string, token secret.String) (Saved, error) {
	if !accountRe.MatchString(account) {
		return Saved{}, fmt.Errorf("invalid name %q: use letters, digits, '.', '_' and '-'", account)
	}
	if len(token.Reveal()) > maxTokenLen || !tokenRe.MatchString(token.Reveal()) {
		return Saved{}, ErrInvalidToken
	}
	switch {
	case k.GOOS == "darwin":
		return k.saveMacOS(ctx, account, token)
	case k.GOOS == "windows":
		return k.saveWindows(account, token)
	case k.GOOS == "linux" && k.has("secret-tool"):
		return k.saveSecretService(ctx, account, token)
	}
	return k.saveFile(account, token)
}

// Destination says where Save would put a token, for the user.
func (k Keychain) Destination() (where string, keychain bool) {
	switch {
	case k.GOOS == "darwin":
		return "macOS Keychain", true
	case k.GOOS == "windows":
		return "Windows Credential Manager", true
	case k.GOOS == "linux" && k.has("secret-tool"):
		return "Secret Service", true
	}
	return "a file only you can read", false
}

func (k Keychain) saveWindows(account string, token secret.String) (Saved, error) {
	if err := k.Credentials.Write(credentialTarget(account), account, []byte(token.Reveal())); err != nil {
		return Saved{}, fmt.Errorf("windows credential manager: %w", err)
	}
	got, err := readCredentialFrom(k.Credentials, account)
	if err != nil || got.Reveal() != token.Reveal() {
		return Saved{}, errors.New("windows credential manager: the token could not be saved")
	}
	return Saved{TokenKeychain: account, Where: "Windows Credential Manager"}, nil
}

func (k Keychain) has(tool string) bool {
	_, err := k.LookPath(tool)
	return err == nil
}

func (k Keychain) saveMacOS(ctx context.Context, account string, token secret.String) (Saved, error) {
	// security -i reads its commands from stdin: the token stays off the
	// command line. -U updates an existing item.
	cmd := fmt.Sprintf("add-generic-password -U -s %s -a %s -l %s -w \"%s\"\n",
		Service, account, `"lazyobs `+account+`"`, token.Reveal())
	if _, err := k.Run(ctx, cmd, "security", "-i"); err != nil {
		return Saved{}, fmt.Errorf("macOS keychain: %w", err)
	}
	read := []string{"find-generic-password", "-s", Service, "-a", account, "-w"}
	// security -i does not fail when its command does: read the token back.
	out, err := k.Run(ctx, "", "security", read...)
	if err != nil || strings.TrimSpace(string(out)) != token.Reveal() {
		return Saved{}, errors.New("macOS keychain: the token could not be saved")
	}
	return Saved{TokenCommand: "security " + strings.Join(read, " "), Where: "macOS Keychain"}, nil
}

func (k Keychain) saveSecretService(ctx context.Context, account string, token secret.String) (Saved, error) {
	if _, err := k.Run(ctx, token.Reveal(), "secret-tool", "store", "--label=lazyobs "+account,
		"service", Service, "account", account); err != nil {
		return Saved{}, fmt.Errorf("secret service: %w", err)
	}
	return Saved{TokenCommand: "secret-tool lookup service " + Service + " account " + account, Where: "Secret Service"}, nil
}

func (k Keychain) saveFile(account string, token secret.String) (Saved, error) {
	if err := os.MkdirAll(k.Dir, 0o700); err != nil {
		return Saved{}, err
	}
	path := filepath.Join(k.Dir, account)
	tmp := path + ".new"
	if err := os.WriteFile(tmp, []byte(token.Reveal()+"\n"), 0o600); err != nil {
		return Saved{}, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return Saved{}, err
	}
	return Saved{TokenFile: path, Where: path}, nil
}

// Forget deletes the token saved for account, when lazyobs saved it there:
// saved is how the configuration reads it. Tokens the user put elsewhere
// (their own file, password manager...) are left alone.
func (k Keychain) Forget(ctx context.Context, account string, saved Saved) error {
	if !accountRe.MatchString(account) {
		return fmt.Errorf("invalid name %q", account)
	}
	mac := "security find-generic-password -s " + Service + " -a " + account + " -w"
	linux := "secret-tool lookup service " + Service + " account " + account
	switch {
	case saved.TokenKeychain == account:
		return k.Credentials.Delete(credentialTarget(account))
	case saved.TokenCommand == mac:
		_, err := k.Run(ctx, "", "security", "delete-generic-password", "-s", Service, "-a", account)
		return err
	case saved.TokenCommand == linux:
		_, err := k.Run(ctx, "", "secret-tool", "clear", "service", Service, "account", account)
		return err
	case saved.TokenFile != "" && k.Dir != "" && filepath.Clean(saved.TokenFile) == filepath.Join(k.Dir, account):
		if err := os.Remove(saved.TokenFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
