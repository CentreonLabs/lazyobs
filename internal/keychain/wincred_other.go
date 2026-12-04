//go:build !windows

package keychain

import "errors"

// The Windows Credential Manager exists only on Windows.

var errNoCredentialManager = errors.New("the Windows Credential Manager exists only on Windows")

func writeCredential(string, string, []byte) error { return errNoCredentialManager }

func readCredential(string) ([]byte, error) { return nil, errNoCredentialManager }

func deleteCredential(string) error { return errNoCredentialManager }
