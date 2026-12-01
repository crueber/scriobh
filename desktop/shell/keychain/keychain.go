// Package keychain holds the instance secret key's rules and the operating system's keychain.
//
// The key seals the AI and Git credentials. In the desktop app it lives in the keychain (macOS Keychain, Windows
// Credential Manager, the Secret Service on Linux) and is handed to the server in its environment at launch. The
// rules here exist so that a key is never replaced by one that cannot open what the old one sealed. The server makes
// its own secret.key whenever it is given no key and finds no file, so "pass no key" is only ever answered when that
// is safe:
//
//   - a key in the keychain is used, unless the data folder also has a secret.key: then the file wins, and the person
//     is told once that there are two;
//   - a data folder that has a key file keeps using the file (no keychain key is made);
//   - a keychain that cannot be read, or holds something that is not a key, while the data folder has a database and
//     no key file, stops the launch: starting would make a second key and strand what the first sealed;
//   - a data folder that cannot be looked at stops the launch;
//   - a keychain that cannot be read is never written to;
//   - a new key is made only on a first run, and only used if it reads back.
//
// The stores write exactly what the Rust shell's keyring 4.2 wrote (see the backends), so an install keeps its key
// across the change of shell. A port of desktop/src-tauri/src/keychain.rs.
package keychain

import (
	"crypto/rand"
	"encoding/hex"
	"errors"

	"github.com/crueber/scriobh/desktop/shell/datadir"
)

const (
	// KeyHexLen is the hex characters in a key the shell makes (32 random bytes).
	KeyHexLen = 64
	// MinKeyLen is the shortest key the server accepts.
	MinKeyLen = 32
	// Account is the account name of the one entry.
	Account = "instance-secret-key"
	// Service is the service name in a release build.
	Service = "Scriobh"
)

// Unavailable is a keychain that is not on this system, is locked, or refused access. Its text names the failure,
// never the secret; it is kept for the notes of a test run and is not shown or logged by the app.
type Unavailable struct{ Reason string }

func (e *Unavailable) Error() string { return "keychain: " + e.Reason }

func unavailable(reason string) error { return &Unavailable{Reason: reason} }

// IsUnavailable reports whether err is a keychain that could not be used.
func IsUnavailable(err error) bool {
	var u *Unavailable
	return errors.As(err, &u)
}

// KeyStore is one secret in one place. The real one is the OS keychain; tests use a map.
type KeyStore interface {
	// Get gives the key; found false with no error means the keychain works and holds no key for the app.
	Get() (key string, found bool, err error)
	Set(key string) error
}

// Notice is something the person should be told, once.
type Notice int

const (
	// None: nothing to say.
	None Notice = iota
	// KeychainUnavailable: the keychain could not be used; the key file in the data folder is used instead.
	KeychainUnavailable
	// KeyMissing: there is data but no key anywhere: saved credentials will have to be entered again.
	KeyMissing
	// KeyFileOverKeychain: the keychain holds a key and the data folder has a secret.key too. The file is used.
	KeyFileOverKeychain
	// KeychainBlocksStart: the launch is stopped: the keychain cannot be read (or holds something that is not a key)
	// and the data folder has data but no key file, so the server would make a second key.
	KeychainBlocksStart
	// DataFolderUnreadable: the launch is stopped: the data folder could not be looked at.
	DataFolderUnreadable
)

func (n Notice) String() string {
	return [...]string{"None", "KeychainUnavailable", "KeyMissing", "KeyFileOverKeychain", "KeychainBlocksStart", "DataFolderUnreadable"}[n]
}

// StopsLaunch is true when the server must not be started at all.
func (n Notice) StopsLaunch() bool { return n == KeychainBlocksStart || n == DataFolderUnreadable }

// MarkerName is the "said once" marker file of a notice (app.rs tell_once), or "" for one that stops the launch: those
// are shown every time, in the error question.
func (n Notice) MarkerName() string {
	switch n {
	case KeychainUnavailable:
		return "notice-keychain-unavailable"
	case KeyMissing:
		return "notice-key-missing"
	case KeyFileOverKeychain:
		return "notice-key-file-over-keychain"
	}
	return ""
}

// Resolved is which key the server gets.
type Resolved struct {
	// Key is the key to pass as SCRIOBH_SECRET_KEY, or "" to let the server use its key file. Always "" when the
	// notice stops the launch.
	Key    string
	Notice Notice
	// Created is true when this call made the key and stored it.
	Created bool
}

// Stop is no key and no launch: the notice says why.
func Stop(n Notice) Resolved { return Resolved{Notice: n} }

func usable(key string) bool {
	if len(key) < MinKeyLen {
		return false
	}
	for i := 0; i < len(key); i++ {
		if key[i] <= 0x20 || key[i] >= 0x7F {
			return false
		}
	}
	return true
}

// Resolve decides which key the server gets. generate is called at most once, and only on a first run.
func Resolve(store KeyStore, state datadir.State, generate func() (string, bool)) Resolved {
	if state == datadir.Unreadable {
		// Nothing is read from the keychain and nothing is made: the folder's contents are not known.
		return Resolved{Notice: DataFolderUnreadable}
	}
	// What the keychain cannot give is not a reason to start a server that makes its own key over existing data.
	cannotUse := func() Resolved {
		if state == datadir.DataWithoutKeyFile {
			return Resolved{Notice: KeychainBlocksStart}
		}
		return Resolved{Notice: KeychainUnavailable}
	}
	key, found, err := store.Get()
	switch {
	case err != nil:
		return cannotUse()
	case found && !usable(key):
		// Something is stored under our name that is not a key. Leave it alone and do not use it.
		return cannotUse()
	case found && state == datadir.HasKeyFile:
		// Both exist: the file is what the server would use on its own, and what a browser-mode install had, so it
		// wins, and the person is told. The keychain is not touched.
		return Resolved{Notice: KeyFileOverKeychain}
	case found:
		return Resolved{Key: key}
	}
	switch state {
	case datadir.HasKeyFile:
		return Resolved{}
	case datadir.DataWithoutKeyFile:
		return Resolved{Notice: KeyMissing}
	}
	// A first run.
	fresh, ok := generate()
	if !ok || !usable(fresh) {
		return Resolved{Notice: KeychainUnavailable}
	}
	if store.Set(fresh) != nil {
		return Resolved{Notice: KeychainUnavailable}
	}
	// Only trust a keychain that gives back what it was given: a store that accepts and forgets would give the
	// server a different key at every launch.
	back, found, err := store.Get()
	if err != nil || !found || back != fresh {
		return Resolved{Notice: KeychainUnavailable}
	}
	return Resolved{Key: fresh, Created: true}
}

// GenerateKey is 32 bytes from the operating system, as 64 hex characters.
func GenerateKey() (string, bool) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", false
	}
	return hex.EncodeToString(raw), true
}

// OS is the operating system's keychain, under one service name and the account Account, in the format keyring 4.2
// used on this platform.
type OS struct{ service string }

// New is the keychain entry for service (Service in a release build).
func New(service string) *OS { return &OS{service: service} }

// Get reads the key.
func (k *OS) Get() (string, bool, error) { return osGet(k.service) }

// Set writes the key, replacing what is there.
func (k *OS) Set(key string) error { return osSet(k.service, key) }

// Delete removes the entry. Used by the keychain tests only; an entry that is not there is not an error.
func (k *OS) Delete() error { return osDelete(k.service) }
