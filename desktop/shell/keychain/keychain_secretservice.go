//go:build linux || freebsd || openbsd || netbsd || dragonfly

package keychain

// The Secret Service over D-Bus, as keyring 4.2 uses it (zbus-secret-service-keyring-store 1.0.1 on secret-service
// 5.2): items are searched across all collections by the attributes service and username, exactly one must match, a
// locked match is unlocked first; a new item goes into the collection the alias "default" names (unlocked first), with
// those two attributes, the label "keyring:<account>@<service>" and the content type application/octet-stream. The
// session is the Diffie-Hellman one (dhsession.go), as keyring's.

import (
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/godbus/dbus/v5"
)

const (
	ssName       = "org.freedesktop.secrets"
	ssPath       = dbus.ObjectPath("/org/freedesktop/secrets")
	ssService    = "org.freedesktop.Secret.Service"
	ssCollection = "org.freedesktop.Secret.Collection"
	ssItem       = "org.freedesktop.Secret.Item"
	ssPrompt     = "org.freedesktop.Secret.Prompt"
	contentType  = "application/octet-stream"
	// promptWait bounds how long an unlock question may stay unanswered.
	promptWait = 2 * time.Minute
)

// secret is the Secret Service's (oayays) structure.
type secret struct {
	Session     dbus.ObjectPath
	Parameters  []byte
	Value       []byte
	ContentType string
}

type ssConn struct {
	conn    *dbus.Conn
	session dbus.ObjectPath
	key     []byte
}

func connect() (*ssConn, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, unavailable("no session bus")
	}
	keys, err := newDHKeys()
	if err != nil {
		conn.Close()
		return nil, unavailable("no random numbers")
	}
	var out dbus.Variant
	var session dbus.ObjectPath
	if err := conn.Object(ssName, ssPath).Call(ssService+".OpenSession", 0, dhAlgorithm, dbus.MakeVariant(keys.public)).Store(&out, &session); err != nil {
		conn.Close()
		return nil, unavailable("no Secret Service")
	}
	serverPublic, ok := out.Value().([]byte)
	if !ok {
		conn.Close()
		return nil, unavailable("the Secret Service did not answer the key exchange")
	}
	key, err := keys.aesKey(serverPublic)
	if err != nil {
		conn.Close()
		return nil, unavailable("the Secret Service's key exchange failed")
	}
	return &ssConn{conn: conn, session: session, key: key}, nil
}

func (c *ssConn) close() {
	_ = c.conn.Object(ssName, c.session).Call("org.freedesktop.Secret.Session.Close", 0).Err
	c.conn.Close()
}

// prompt runs a prompt the service asked for, and waits for its answer.
func (c *ssConn) prompt(p dbus.ObjectPath) (dbus.Variant, error) {
	if p == "/" || p == "" {
		return dbus.Variant{}, nil
	}
	signals := make(chan *dbus.Signal, 4)
	c.conn.Signal(signals)
	defer c.conn.RemoveSignal(signals)
	if err := c.conn.AddMatchSignal(dbus.WithMatchObjectPath(p), dbus.WithMatchInterface(ssPrompt), dbus.WithMatchMember("Completed")); err != nil {
		return dbus.Variant{}, unavailable("the Secret Service's question could not be followed")
	}
	if err := c.conn.Object(ssName, p).Call(ssPrompt+".Prompt", 0, "").Err; err != nil {
		return dbus.Variant{}, unavailable("the Secret Service's question failed")
	}
	timeout := time.After(promptWait)
	for {
		select {
		case s := <-signals:
			if s.Path != p || s.Name != ssPrompt+".Completed" || len(s.Body) < 2 {
				continue
			}
			if dismissed, _ := s.Body[0].(bool); dismissed {
				return dbus.Variant{}, unavailable("the Secret Service's question was dismissed")
			}
			v, _ := s.Body[1].(dbus.Variant)
			return v, nil
		case <-timeout:
			return dbus.Variant{}, unavailable("the Secret Service's question was not answered")
		}
	}
}

func (c *ssConn) unlock(paths []dbus.ObjectPath) error {
	var unlocked []dbus.ObjectPath
	var p dbus.ObjectPath
	if err := c.conn.Object(ssName, ssPath).Call(ssService+".Unlock", 0, paths).Store(&unlocked, &p); err != nil {
		return unavailable("the Secret Service would not unlock")
	}
	_, err := c.prompt(p)
	return err
}

func attributes(service string) map[string]string {
	return map[string]string{"service": service, "username": Account}
}

// find is the one item for service, unlocked; "" when there is none.
func (c *ssConn) find(service string) (dbus.ObjectPath, error) {
	var unlocked, locked []dbus.ObjectPath
	if err := c.conn.Object(ssName, ssPath).Call(ssService+".SearchItems", 0, attributes(service)).Store(&unlocked, &locked); err != nil {
		return "", unavailable("the Secret Service search failed")
	}
	if len(locked) > 0 {
		if err := c.unlock(locked); err != nil {
			return "", err
		}
	}
	all := append(unlocked, locked...)
	switch len(all) {
	case 0:
		return "", nil
	case 1:
		return all[0], nil
	}
	return "", unavailable(fmt.Sprintf("%d items match, not one", len(all)))
}

func (c *ssConn) seal(plain []byte) (secret, error) {
	iv, sealed, err := sealSecret(c.key, plain)
	if err != nil {
		return secret{}, unavailable("the secret could not be sealed")
	}
	return secret{Session: c.session, Parameters: iv, Value: sealed, ContentType: contentType}, nil
}

func osGet(service string) (string, bool, error) {
	c, err := connect()
	if err != nil {
		return "", false, err
	}
	defer c.close()
	item, err := c.find(service)
	if err != nil || item == "" {
		return "", false, err
	}
	var s secret
	if err := c.conn.Object(ssName, item).Call(ssItem+".GetSecret", 0, c.session).Store(&s); err != nil {
		return "", false, unavailable("the Secret Service would not give the secret")
	}
	plain, err := openSecret(c.key, s.Parameters, s.Value)
	if err != nil {
		return "", false, unavailable("the secret could not be opened")
	}
	if !utf8.Valid(plain) {
		return "", false, unavailable("the stored value is not UTF-8")
	}
	return string(plain), true, nil
}

func osSet(service, key string) error {
	c, err := connect()
	if err != nil {
		return err
	}
	defer c.close()
	item, err := c.find(service)
	if err != nil {
		return err
	}
	s, err := c.seal([]byte(key))
	if err != nil {
		return err
	}
	if item != "" {
		if err := c.conn.Object(ssName, item).Call(ssItem+".SetSecret", 0, s).Err; err != nil {
			return unavailable("the Secret Service refused the write")
		}
		return nil
	}
	var coll dbus.ObjectPath
	if err := c.conn.Object(ssName, ssPath).Call(ssService+".ReadAlias", 0, "default").Store(&coll); err != nil || coll == "/" {
		return unavailable("the Secret Service has no default collection")
	}
	locked, err := c.conn.Object(ssName, coll).GetProperty(ssCollection + ".Locked")
	if err != nil {
		return unavailable("the default collection could not be read")
	}
	if l, _ := locked.Value().(bool); l {
		if err := c.unlock([]dbus.ObjectPath{coll}); err != nil {
			return err
		}
	}
	props := map[string]dbus.Variant{
		ssItem + ".Label":      dbus.MakeVariant(fmt.Sprintf("keyring:%s@%s", Account, service)),
		ssItem + ".Attributes": dbus.MakeVariant(attributes(service)),
	}
	var created, p dbus.ObjectPath
	if err := c.conn.Object(ssName, coll).Call(ssCollection+".CreateItem", 0, props, s, true).Store(&created, &p); err != nil {
		return unavailable("the Secret Service refused the new item")
	}
	if created == "/" {
		if _, err := c.prompt(p); err != nil {
			return err
		}
	}
	return nil
}

func osDelete(service string) error {
	c, err := connect()
	if err != nil {
		return err
	}
	defer c.close()
	item, err := c.find(service)
	if err != nil || item == "" {
		return err
	}
	var p dbus.ObjectPath
	if err := c.conn.Object(ssName, item).Call(ssItem+".Delete", 0).Store(&p); err != nil {
		return unavailable("the Secret Service refused the delete")
	}
	_, err = c.prompt(p)
	return err
}
