//go:build windows

package keychain

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/CentreonLabs/lazyobs/internal/secret"
)

// The real Windows Credential Manager, run by the Windows job of the CI.
func TestRealCredentialManager(t *testing.T) {
	account := fmt.Sprintf("lazyobs-test-%d", os.Getpid())
	k := System("windows", t.TempDir())
	saved, err := k.Save(context.Background(), account, secret.New(token))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = deleteCredential(credentialTarget(account)) })
	got, err := ReadCredential(account)
	if err != nil || got.Reveal() != token {
		t.Fatalf("read back: %v", err)
	}
	if err := k.Forget(context.Background(), account, saved); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadCredential(account); !errors.Is(err, ErrNotFound) {
		t.Errorf("after forget: %v", err)
	}
	// Deleting what is not there is fine.
	if err := deleteCredential(credentialTarget(account)); err != nil {
		t.Error(err)
	}
}
