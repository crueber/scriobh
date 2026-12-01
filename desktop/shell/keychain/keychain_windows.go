//go:build windows

package keychain

// The Windows Credential Manager, as keyring 4.2 uses it (windows-native-keyring-store 1.1.0 with its default
// delimiters): a generic credential whose target is "<account>.<service>" (instance-secret-key.Scriobh), user name
// the account, persistence Enterprise, and the password as UTF-16LE with no terminator. Rewriting an existing
// credential keeps its user name, alias and comment, as keyring does.

import (
	"errors"

	"github.com/danieljoos/wincred"
)

func osGet(service string) (string, bool, error) {
	c, err := wincred.GetGenericCredential(target(service))
	if errors.Is(err, wincred.ErrElementNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, unavailable("the credential manager failed")
	}
	key, ok := decodeUTF16LE(c.CredentialBlob)
	if !ok {
		return "", false, unavailable("the stored value is not UTF-16")
	}
	return key, true, nil
}

func osSet(service, key string) error {
	c := wincred.NewGenericCredential(target(service))
	c.UserName = Account
	if old, err := wincred.GetGenericCredential(target(service)); err == nil {
		c.UserName, c.TargetAlias, c.Comment = old.UserName, old.TargetAlias, old.Comment
	}
	c.Persist = wincred.PersistEnterprise
	c.CredentialBlob = encodeUTF16LE(key)
	if err := c.Write(); err != nil {
		return unavailable("the credential manager refused the write")
	}
	return nil
}

func osDelete(service string) error {
	c, err := wincred.GetGenericCredential(target(service))
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil
	}
	if err != nil {
		return unavailable("the credential manager failed")
	}
	if err := c.Delete(); err != nil && !errors.Is(err, wincred.ErrElementNotFound) {
		return unavailable("the credential manager refused the delete")
	}
	return nil
}
