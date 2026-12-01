package keychain

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/crueber/scriobh/desktop/shell/datadir"
)

type fake struct {
	held     *string
	getFails bool
	setFails bool
	forgets  bool
	sets     int
}

func holding(k string) *fake { return &fake{held: &k} }

func (f *fake) Get() (string, bool, error) {
	if f.getFails {
		return "", false, unavailable("denied")
	}
	if f.held == nil {
		return "", false, nil
	}
	return *f.held, true, nil
}

func (f *fake) Set(key string) error {
	f.sets++
	if f.setFails {
		return unavailable("denied")
	}
	if !f.forgets {
		f.held = &key
	}
	return nil
}

func (f *fake) value() string {
	if f.held == nil {
		return "<none>"
	}
	return *f.held
}

const (
	k1 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	k2 = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
)

func never(t *testing.T) func() (string, bool) {
	return func() (string, bool) {
		t.Fatal("a key must not be generated here")
		return "", false
	}
}

func gen2() (string, bool) { return k2, true }

func TestAFirstRunMakesAKeyStoresItAndPassesIt(t *testing.T) {
	s := &fake{}
	r := Resolve(s, datadir.Fresh, gen2)
	if r.Key != k2 || !r.Created || r.Notice != None || s.value() != k2 {
		t.Fatalf("%+v %s", r, s.value())
	}
	// The second launch uses the same key and makes nothing.
	again := Resolve(s, datadir.DataWithoutKeyFile, never(t))
	if again.Key != k2 || again.Created || s.sets != 1 {
		t.Fatalf("%+v %d", again, s.sets)
	}
}

func TestAStoredKeyIsUsedWhenThereIsNoKeyFile(t *testing.T) {
	for _, state := range []datadir.State{datadir.Fresh, datadir.DataWithoutKeyFile} {
		s := holding(k1)
		r := Resolve(s, state, never(t))
		if r.Key != k1 || r.Notice != None || s.sets != 0 {
			t.Errorf("%v: %+v %d", state, r, s.sets)
		}
	}
}

// Both a keychain key and a secret.key exist (a restored backup that carried its key file, or a desktop install that
// was also run without the shell). The file wins, the person is told, nothing is written and nothing is deleted.
func TestAKeyFileBeatsTheKeychainAndThePersonIsTold(t *testing.T) {
	s := holding(k1)
	r := Resolve(s, datadir.HasKeyFile, never(t))
	if r.Key != "" {
		t.Error("the keychain's key must not be passed over the key file")
	}
	if r.Notice != KeyFileOverKeychain || r.Notice.StopsLaunch() || s.sets != 0 {
		t.Errorf("%+v %d", r, s.sets)
	}
	if s.value() != k1 {
		t.Error("the keychain is left as it was")
	}
}

func TestAnExistingKeyFileStaysTheKeyAndNothingIsWritten(t *testing.T) {
	s := &fake{}
	r := Resolve(s, datadir.HasKeyFile, never(t))
	if r.Key != "" || r.Notice != None || s.sets != 0 || s.held != nil {
		t.Errorf("%+v %d", r, s.sets)
	}
}

func TestDataWithoutAnyKeyIsNotGivenANewKeychainKeySilently(t *testing.T) {
	s := &fake{}
	r := Resolve(s, datadir.DataWithoutKeyFile, never(t))
	if r.Key != "" || r.Notice != KeyMissing || s.sets != 0 {
		t.Errorf("%+v %d", r, s.sets)
	}
}

// Review. A keychain that fails on an install whose data is already sealed with the keychain's key is not a first
// run: with no key and no key file the server makes a new secret.key (seen with the real server), the saved
// credentials cannot be read this session, webhooks are switched off for good, and the next launch (keychain open
// again) uses the old key and ignores the new file. The caller has to be able to tell this from "no keychain on this
// system", so the person can retry instead of being given a second key.
func TestAFailingKeychainOnExistingDataIsNotTheSameAnswerAsNoKeychain(t *testing.T) {
	broken := holding(k1)
	broken.getFails = true
	existing := Resolve(broken, datadir.DataWithoutKeyFile, never(t))
	firstRun := Resolve(broken, datadir.Fresh, never(t))
	if existing.Notice == firstRun.Notice {
		t.Error("a locked or refused keychain on existing data must not look like a first run's fallback to a key file")
	}
}

// Review. A key in the keychain must not win over a secret.key that is also there, silently. Whichever is right, the
// person must be told that there are two.
func TestAKeychainKeyAndAKeyFileTogetherAreNotSilent(t *testing.T) {
	if r := Resolve(holding(k1), datadir.HasKeyFile, never(t)); r.Notice == None {
		t.Error("two different keys may now exist and nothing was said")
	}
}

// The key is in a keychain that cannot be read right now and the data folder has a database but no key file: the
// server would make a second key. The launch is stopped, whatever the reason the keychain failed.
func TestAKeychainThatCannotBeReadStopsTheLaunchWhenDataHasNoKeyFile(t *testing.T) {
	s := holding(k1)
	s.getFails = true
	r := Resolve(s, datadir.DataWithoutKeyFile, never(t))
	if r.Key != "" || r.Notice != KeychainBlocksStart || !r.Notice.StopsLaunch() || s.sets != 0 {
		t.Errorf("%+v %d", r, s.sets)
	}
	if s.value() != k1 {
		t.Error("the stored key is untouched")
	}
}

// A first run, and an install whose key is in a file, can go on without the keychain: the server makes or keeps its
// own file. The keychain is never written.
func TestAKeychainThatCannotBeReadIsNeverWrittenAndOnlyBlocksWhereItMust(t *testing.T) {
	for _, state := range []datadir.State{datadir.Fresh, datadir.HasKeyFile} {
		s := holding(k1)
		s.getFails = true
		r := Resolve(s, state, never(t))
		if r.Key != "" || r.Notice != KeychainUnavailable || r.Notice.StopsLaunch() || s.sets != 0 || s.value() != k1 {
			t.Errorf("%v: %+v %d", state, r, s.sets)
		}
	}
}

type untouchable struct{ t *testing.T }

func (u untouchable) Get() (string, bool, error) {
	u.t.Fatal("the keychain must not be read")
	return "", false, nil
}

func (u untouchable) Set(string) error {
	u.t.Fatal("the keychain must not be written")
	return nil
}

func TestADataFolderThatCouldNotBeLookedAtStopsTheLaunchBeforeTheKeychainIsAsked(t *testing.T) {
	r := Resolve(untouchable{t}, datadir.Unreadable, never(t))
	if r.Key != "" || r.Created || r.Notice != DataFolderUnreadable || !r.Notice.StopsLaunch() {
		t.Errorf("%+v", r)
	}
}

func TestAKeychainThatRefusesTheWriteLeavesTheKeyFileInUse(t *testing.T) {
	s := &fake{setFails: true}
	r := Resolve(s, datadir.Fresh, gen2)
	if r.Key != "" || r.Created || r.Notice != KeychainUnavailable {
		t.Errorf("%+v", r)
	}
}

func TestAKeychainThatForgetsIsNotTrusted(t *testing.T) {
	s := &fake{forgets: true}
	r := Resolve(s, datadir.Fresh, gen2)
	if r.Key != "" {
		t.Error("a key that did not read back must not reach the server")
	}
	if r.Notice != KeychainUnavailable {
		t.Error(r.Notice)
	}
}

func TestAStoredValueThatIsNotAKeyIsNeitherUsedNorReplaced(t *testing.T) {
	for _, junk := range []string{
		"",
		"short",
		"has a space in it and is long enough to pass the length",
		"line\nbreak-0123456789abcdef0123456789abcdef",
	} {
		s := holding(junk)
		r := Resolve(s, datadir.Fresh, never(t))
		if r.Key != "" || r.Notice != KeychainUnavailable || s.value() != junk {
			t.Errorf("%q: %+v", junk, r)
		}
		// With data and no key file the server would make a key over it: that stops the launch instead.
		r = Resolve(s, datadir.DataWithoutKeyFile, never(t))
		if r.Key != "" || r.Notice != KeychainBlocksStart || s.sets != 0 || s.value() != junk {
			t.Errorf("%q: %+v %d", junk, r, s.sets)
		}
	}
}

func TestAFailedOrWeakGeneratorGivesNoKey(t *testing.T) {
	s := &fake{}
	if r := Resolve(s, datadir.Fresh, func() (string, bool) { return "", false }); r.Key != "" || s.sets != 0 {
		t.Errorf("%+v %d", r, s.sets)
	}
	if r := Resolve(s, datadir.Fresh, func() (string, bool) { return "tooshort", true }); r.Key != "" || s.sets != 0 {
		t.Errorf("%+v %d", r, s.sets)
	}
}

func TestGeneratedKeysAre64HexCharactersAndDiffer(t *testing.T) {
	a, ok1 := GenerateKey()
	b, ok2 := GenerateKey()
	if !ok1 || !ok2 || len(a) != KeyHexLen || strings.Trim(a, "0123456789abcdef") != "" || a == b || !usable(a) {
		t.Errorf("%q %q", a, b)
	}
}

// keychain.rs real_keychain_round_trip: the real keychain of this machine, under a throwaway service name. Not run by
// default, because it writes to the login keychain: SCRIOBH_REAL_KEYCHAIN=1 go test -run RealKeychain ./keychain.
// The service is never the app's.
func TestRealKeychainRoundTrip(t *testing.T) {
	if os.Getenv("SCRIOBH_REAL_KEYCHAIN") != "1" {
		t.Skip("writes to this machine's keychain: set SCRIOBH_REAL_KEYCHAIN=1 to run it")
	}
	service := fmt.Sprintf("Scriobh shell test %d", os.Getpid())
	s := New(service)
	if _, found, err := s.Get(); err != nil || found {
		t.Fatalf("%v %v", found, err)
	}
	r := Resolve(s, datadir.Fresh, GenerateKey)
	if !r.Created {
		t.Fatal(r.Notice)
	}
	defer s.Delete()
	again := Resolve(New(service), datadir.Fresh, never(t))
	if again.Key != r.Key {
		t.Error("the key did not read back")
	}
	if err := s.Delete(); err != nil {
		t.Fatal(err)
	}
	if _, found, err := s.Get(); err != nil || found {
		t.Fatalf("%v %v", found, err)
	}
}

// The notices' marker names, as app.rs tell_once had them, so a notice said by the Tauri shell is not said again.
func TestTheSaidOnceMarkersKeepTheirNames(t *testing.T) {
	for n, want := range map[Notice]string{
		KeychainUnavailable:  "notice-keychain-unavailable",
		KeyMissing:           "notice-key-missing",
		KeyFileOverKeychain:  "notice-key-file-over-keychain",
		KeychainBlocksStart:  "",
		DataFolderUnreadable: "",
		None:                 "",
	} {
		if got := n.MarkerName(); got != want {
			t.Errorf("%v: %q", n, got)
		}
	}
	if !IsUnavailable(unavailable("x")) || IsUnavailable(errors.New("x")) {
		t.Error("IsUnavailable")
	}
}

// The Windows backend's encoding, as keyring 4.2 writes and reads it.
func TestTheWindowsPasswordIsUTF16LittleEndianAndReadStrictly(t *testing.T) {
	if got := encodeUTF16LE("aé€😀"); !bytes.Equal(got, []byte{'a', 0, 0xe9, 0, 0xac, 0x20, 0x3d, 0xd8, 0x00, 0xde}) {
		t.Errorf("% x", got)
	}
	for _, s := range []string{"", k1, "aé€😀"} {
		if back, ok := decodeUTF16LE(encodeUTF16LE(s)); !ok || back != s {
			t.Errorf("%q came back as %q %v", s, back, ok)
		}
	}
	for _, bad := range [][]byte{{'a'}, {0x3d, 0xd8}, {0x00, 0xde, 'a', 0}, {0x3d, 0xd8, 'a', 0}} {
		if s, ok := decodeUTF16LE(bad); ok {
			t.Errorf("% x read as %q", bad, s)
		}
	}
	if target("Scriobh") != "instance-secret-key.Scriobh" {
		t.Error(target("Scriobh"))
	}
}

// The Secret Service session's crypto: both ends of the exchange reach one key, and a secret comes back.
func TestTheSecretServiceSessionAgreesOnAKeyAndRoundTrips(t *testing.T) {
	a, err := newDHKeys()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := newDHKeys()
	ka, err := a.aesKey(b.public)
	if err != nil {
		t.Fatal(err)
	}
	kb, _ := b.aesKey(a.public)
	if !bytes.Equal(ka, kb) || len(ka) != 16 {
		t.Fatalf("% x / % x", ka, kb)
	}
	for _, plain := range [][]byte{nil, []byte(k1), bytes.Repeat([]byte("x"), 16)} {
		iv, sealed, err := sealSecret(ka, plain)
		if err != nil || len(iv) != 16 || len(sealed)%16 != 0 || len(sealed) == 0 {
			t.Fatal(err)
		}
		back, err := openSecret(kb, iv, sealed)
		if err != nil || !bytes.Equal(back, plain) {
			t.Errorf("%q came back as %q %v", plain, back, err)
		}
	}
	if _, err := a.aesKey([]byte{1}); err == nil {
		t.Error("a public key of 1")
	}
	if _, err := openSecret(ka, make([]byte, 16), make([]byte, 16)); err == nil {
		t.Error("garbage opened")
	}
}
