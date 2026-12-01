//go:build darwin && cgo

package keychain

// The macOS keychain, as keyring 4.2 uses it (apple-native-keyring-store 1.0.2's keychain store, through
// security-framework 3.7): a generic password in the user's default keychain, service and account as given, the
// password the key's UTF-8 bytes, added with no access object. The calls are the same ones, through Security.framework
// directly: never /usr/bin/security (then the program macOS asks about would be security, and "Always Allow" would let
// anything that runs it read the key).

/*
#cgo CFLAGS: -Wno-deprecated-declarations
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <stdlib.h>
#include <Security/Security.h>

static OSStatus kc_default(SecKeychainRef *kc) {
	return SecKeychainCopyDomainDefault(kSecPreferencesDomainUser, kc);
}

// kc_find finds the item; with want_data it also reads the password, which is what asks the keychain's permission.
static OSStatus kc_find(SecKeychainRef kc, const char *svc, UInt32 svc_len, const char *acct, UInt32 acct_len,
		int want_data, UInt32 *len, void **data, SecKeychainItemRef *item) {
	CFArrayRef list = CFArrayCreate(NULL, (const void **)&kc, 1, &kCFTypeArrayCallBacks);
	OSStatus s = SecKeychainFindGenericPassword(list, svc_len, svc, acct_len, acct,
		want_data ? len : NULL, want_data ? data : NULL, item);
	CFRelease(list);
	return s;
}

static OSStatus kc_add(SecKeychainRef kc, const char *svc, UInt32 svc_len, const char *acct, UInt32 acct_len,
		const void *data, UInt32 len) {
	return SecKeychainAddGenericPassword(kc, svc_len, svc, acct_len, acct, len, data, NULL);
}

static OSStatus kc_modify(SecKeychainItemRef item, const void *data, UInt32 len) {
	return SecKeychainItemModifyAttributesAndData(item, NULL, len, data);
}

static void kc_free(void *data) { SecKeychainItemFreeContent(NULL, data); }
static void kc_release(CFTypeRef ref) { if (ref) CFRelease(ref); }
static OSStatus kc_interaction(Boolean allowed) { return SecKeychainSetUserInteractionAllowed(allowed); }
*/
import "C"

import (
	"fmt"
	"unsafe"
)

const (
	errSecItemNotFound          = -25300
	errSecInteractionNotAllowed = -25308
	errSecAuthFailed            = -25293
	errSecUserCanceled          = -128
)

func describe(status C.OSStatus) error {
	switch status {
	case -61, -25244, -25291, -25292, -25294, -25295:
		return unavailable(fmt.Sprintf("no access to the keychain (%d)", status))
	case errSecInteractionNotAllowed:
		return unavailable("the keychain would have asked, and asking is off")
	case errSecUserCanceled, errSecAuthFailed:
		return unavailable(fmt.Sprintf("the keychain refused (%d)", status))
	}
	return unavailable(fmt.Sprintf("the keychain failed (%d)", status))
}

func cstr(s string) (*C.char, C.UInt32, func()) {
	p := C.CString(s)
	return p, C.UInt32(len(s)), func() { C.free(unsafe.Pointer(p)) }
}

func defaultKeychain() (C.SecKeychainRef, error) {
	var kc C.SecKeychainRef
	if s := C.kc_default(&kc); s != 0 {
		return 0, describe(s)
	}
	return kc, nil
}

func osGet(service string) (string, bool, error) {
	kc, err := defaultKeychain()
	if err != nil {
		return "", false, err
	}
	defer C.kc_release(C.CFTypeRef(kc))
	svc, svcLen, f1 := cstr(service)
	defer f1()
	acct, acctLen, f2 := cstr(Account)
	defer f2()
	var n C.UInt32
	var data unsafe.Pointer
	var item C.SecKeychainItemRef
	s := C.kc_find(kc, svc, svcLen, acct, acctLen, 1, &n, &data, &item)
	if s == errSecItemNotFound {
		return "", false, nil
	}
	if s != 0 {
		return "", false, describe(s)
	}
	defer C.kc_release(C.CFTypeRef(item))
	defer C.kc_free(data)
	return string(C.GoBytes(data, C.int(n))), true, nil
}

func osSet(service, key string) error {
	kc, err := defaultKeychain()
	if err != nil {
		return err
	}
	defer C.kc_release(C.CFTypeRef(kc))
	svc, svcLen, f1 := cstr(service)
	defer f1()
	acct, acctLen, f2 := cstr(Account)
	defer f2()
	val := C.CBytes([]byte(key))
	defer C.free(val)
	var item C.SecKeychainItemRef
	s := C.kc_find(kc, svc, svcLen, acct, acctLen, 0, nil, nil, &item)
	switch s {
	case 0:
		defer C.kc_release(C.CFTypeRef(item))
		if s := C.kc_modify(item, val, C.UInt32(len(key))); s != 0 {
			return describe(s)
		}
		return nil
	case errSecItemNotFound:
		if s := C.kc_add(kc, svc, svcLen, acct, acctLen, val, C.UInt32(len(key))); s != 0 {
			return describe(s)
		}
		return nil
	}
	return describe(s)
}

func osDelete(service string) error {
	kc, err := defaultKeychain()
	if err != nil {
		return err
	}
	defer C.kc_release(C.CFTypeRef(kc))
	svc, svcLen, f1 := cstr(service)
	defer f1()
	acct, acctLen, f2 := cstr(Account)
	defer f2()
	var item C.SecKeychainItemRef
	s := C.kc_find(kc, svc, svcLen, acct, acctLen, 0, nil, nil, &item)
	if s == errSecItemNotFound {
		return nil
	}
	if s != 0 {
		return describe(s)
	}
	defer C.kc_release(C.CFTypeRef(item))
	if s := C.SecKeychainItemDelete(item); s != 0 {
		return describe(s)
	}
	return nil
}

// SetInteractionAllowed switches the keychain's questions to the person on or off for this process. Off, a read that
// would ask is refused instead (the S7 check uses it to tell "would ask" from "hangs"); the app leaves it on, so the
// first launch of a new shell asks once.
func SetInteractionAllowed(allowed bool) error {
	b := C.Boolean(0)
	if allowed {
		b = 1
	}
	if s := C.kc_interaction(b); s != 0 {
		return describe(s)
	}
	return nil
}
