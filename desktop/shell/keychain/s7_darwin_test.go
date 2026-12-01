//go:build darwin && cgo

package keychain

import (
	"os"
	"strings"
	"testing"
)

// TestS7 is the macOS half of S7: the Go store and keyring 4.2 read each other's item, under a throwaway service name
// (never the app's). It does nothing unless SCRIOBH_S7_SERVICE names such a service; TESTS.md has the commands.
//
//	SCRIOBH_S7_ACTION=read   reads the item and checks it holds SCRIOBH_S7_VALUE
//	SCRIOBH_S7_ACTION=write  writes SCRIOBH_S7_VALUE
//	SCRIOBH_S7_ACTION=delete removes the item
//
// SCRIOBH_S7_ASK=0 turns the keychain's questions off for the read, so a read that would ask fails at once instead of
// waiting for someone at the screen.
func TestS7(t *testing.T) {
	service := os.Getenv("SCRIOBH_S7_SERVICE")
	if service == "" {
		t.Skip("S7 is run by hand (TESTS.md)")
	}
	if strings.EqualFold(service, Service) || !strings.HasPrefix(service, "Scriobh S7 ") {
		t.Fatalf("%q is not a throwaway service name", service)
	}
	if os.Getenv("SCRIOBH_S7_ASK") == "0" {
		if err := SetInteractionAllowed(false); err != nil {
			t.Fatal(err)
		}
		defer SetInteractionAllowed(true)
	}
	k, want := New(service), os.Getenv("SCRIOBH_S7_VALUE")
	switch os.Getenv("SCRIOBH_S7_ACTION") {
	case "read":
		got, found, err := k.Get()
		if err != nil || !found {
			t.Fatalf("found %v, %v", found, err)
		}
		if got != want {
			t.Fatalf("read %d bytes that are not the value written", len(got))
		}
		t.Logf("read the value keyring wrote (%d bytes)", len(got))
	case "write":
		if err := k.Set(want); err != nil {
			t.Fatal(err)
		}
	case "delete":
		if err := k.Delete(); err != nil {
			t.Fatal(err)
		}
		if _, found, err := k.Get(); err != nil || found {
			t.Fatalf("still there: %v %v", found, err)
		}
	default:
		t.Fatal("SCRIOBH_S7_ACTION is read, write or delete")
	}
}
