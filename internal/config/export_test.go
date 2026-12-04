package config

import "github.com/CentreonLabs/lazyobs/internal/secret"

// SetReadKeychain replaces how token-keychain is read, until restore.
func SetReadKeychain(f func(account string) (secret.String, error)) (restore func()) {
	old := readKeychain
	readKeychain = f
	return func() { readKeychain = old }
}
