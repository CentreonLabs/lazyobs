//go:build windows

package keychain

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The Windows Credential Manager, through advapi32: generic credentials,
// encrypted by Windows (DPAPI) for the user's session, and listed in
// Control Panel › Credential Manager.

var (
	advapi32        = windows.NewLazySystemDLL("advapi32.dll")
	procCredWriteW  = advapi32.NewProc("CredWriteW")
	procCredReadW   = advapi32.NewProc("CredReadW")
	procCredDeleteW = advapi32.NewProc("CredDeleteW")
	procCredFree    = advapi32.NewProc("CredFree")
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2 // kept across sessions, on this machine only
	errorNotFound           = windows.Errno(1168)
)

// credential is CREDENTIALW.
type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

func writeCredential(target, user string, secret []byte) error {
	t, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	u, err := windows.UTF16PtrFromString(user)
	if err != nil {
		return err
	}
	c := credential{
		Type: credTypeGeneric, TargetName: t, UserName: u, Persist: credPersistLocalMachine,
		CredentialBlobSize: uint32(len(secret)), //nolint:gosec // tokens are short
	}
	if len(secret) > 0 {
		c.CredentialBlob = &secret[0]
	}
	if r, _, err := procCredWriteW.Call(uintptr(unsafe.Pointer(&c)), 0); r == 0 { //nolint:gosec // the Windows API takes pointers
		return fmt.Errorf("CredWrite: %w", err)
	}
	return nil
}

func readCredential(target string) ([]byte, error) {
	t, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return nil, err
	}
	var c *credential
	if r, _, err := procCredReadW.Call(uintptr(unsafe.Pointer(t)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&c))); r == 0 { //nolint:gosec // the Windows API takes pointers
		if errors.Is(err, errorNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("CredRead: %w", err)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(c))) //nolint:errcheck,gosec // the Windows API takes pointers; nothing to do if it fails
	out := make([]byte, c.CredentialBlobSize)
	copy(out, unsafe.Slice(c.CredentialBlob, c.CredentialBlobSize)) //nolint:gosec // the blob the Windows API returned
	return out, nil
}

func deleteCredential(target string) error {
	t, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	if r, _, err := procCredDeleteW.Call(uintptr(unsafe.Pointer(t)), credTypeGeneric, 0); r == 0 && !errors.Is(err, errorNotFound) { //nolint:gosec // the Windows API takes pointers
		return fmt.Errorf("CredDelete: %w", err)
	}
	return nil
}
