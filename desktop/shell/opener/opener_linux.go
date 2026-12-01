//go:build linux

package opener

import (
	"os/exec"

	"github.com/godbus/dbus/v5"
)

// open asks the desktop portal (org.freedesktop.portal.OpenURI) over the session bus, so the address is on no command
// line. Only when no portal answers is xdg-open run, with the address as its argument, which another account can read
// while it runs; the threat model lists that. (Compiled only; never run.)
func open(address string) error {
	if conn, err := dbus.SessionBus(); err == nil {
		obj := conn.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop")
		call := obj.Call("org.freedesktop.portal.OpenURI.OpenURI", 0, "", address, map[string]dbus.Variant{})
		if call.Err == nil {
			return nil
		}
	}
	cmd := exec.Command("xdg-open", address)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
