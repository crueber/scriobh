//go:build windows

package desktopsock

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// On Windows file modes mean nothing: what keeps other people out of the socket is its folder's access list. The
// folder of the socket's own is given an explicit, protected list that allows only the person running this process
// and SYSTEM, rather than whatever it would inherit. Compiled only; never run here.

// ownFolder checks that dir is a folder owned by the person; a folder of the socket's own (mine) is then given the
// owner-only access list.
func ownFolder(dir string, mine bool) error {
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return errors.New("not a folder")
	}
	if err := ownedByMe(dir, fi); err != nil {
		return err
	}
	if !mine {
		return nil
	}
	return ownerOnly(dir)
}

func currentUser() (*windows.SID, error) {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return tu.User.Sid.Copy()
}

// tokenOwner is TOKEN_OWNER.
type tokenOwner struct{ Owner *windows.SID }

// defaultOwner is the owner this process gives what it creates (TOKEN_OWNER). It is the person, except for a member of
// the Administrators running elevated: by Windows' default policy what such a process creates is owned by the
// Administrators group, so the server's own folder and socket are. (A GitHub Actions Windows runner runs elevated; the
// first run there refused the server's own folder as "owned by another user".)
func defaultOwner() (*windows.SID, error) {
	t := windows.GetCurrentProcessToken()
	n := uint32(64)
	for {
		b := make([]byte, n)
		err := windows.GetTokenInformation(t, windows.TokenOwner, &b[0], uint32(len(b)), &n)
		if err == nil {
			return (*tokenOwner)(unsafe.Pointer(&b[0])).Owner.Copy()
		}
		if err != windows.ERROR_INSUFFICIENT_BUFFER || n <= uint32(len(b)) {
			return nil, err
		}
	}
}

// ownedByMe: path is owned by the person, or by the owner this process gives what it creates (defaultOwner). The second
// is wider only for an elevated administrator's process, which may do anything on this computer anyway.
func ownedByMe(path string, _ fs.FileInfo) error {
	me, err := currentUser()
	if err != nil {
		return err
	}
	sd, err := windows.GetNamedSecurityInfo(filepath.Clean(path), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	if windows.EqualSid(owner, me) {
		return nil
	}
	if def, err := defaultOwner(); err == nil && windows.EqualSid(owner, def) {
		return nil
	}
	return errors.New("it is owned by another user")
}

// fileDeleteChild is FILE_DELETE_CHILD, which x/sys/windows does not name.
const fileDeleteChild = 0x40

// notWritableByOthers reads path's access list: no entry may allow writing to anyone but the person, SYSTEM and the
// Administrators. (Compiled only; never run.)
func notWritableByOthers(path string, _ fs.FileInfo) error {
	me, err := currentUser()
	if err != nil {
		return err
	}
	system, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return err
	}
	admins, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return err
	}
	sd, err := windows.GetNamedSecurityInfo(filepath.Clean(path), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	if dacl == nil {
		return errors.New("it has no access list, so everyone may write to it")
	}
	const write = windows.GENERIC_ALL | windows.GENERIC_WRITE | windows.WRITE_DAC | windows.WRITE_OWNER | windows.DELETE |
		windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA | windows.FILE_WRITE_EA | windows.FILE_WRITE_ATTRIBUTES | fileDeleteChild
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return err
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || ace.Mask&write == 0 {
			continue
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if !windows.EqualSid(sid, me) && !windows.EqualSid(sid, system) && !windows.EqualSid(sid, admins) {
			return errors.New("its access list lets another user write to it")
		}
	}
	return nil
}

// ownerOnly gives dir a protected access list: full control for the person and for SYSTEM, nothing inherited.
func ownerOnly(dir string) error {
	me, err := currentUser()
	if err != nil {
		return err
	}
	system, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return err
	}
	entry := func(sid *windows.SID) windows.EXPLICIT_ACCESS {
		return windows.EXPLICIT_ACCESS{
			AccessPermissions: windows.GENERIC_ALL, AccessMode: windows.SET_ACCESS,
			Inheritance: windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT,
			Trustee:     windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_USER, TrusteeValue: windows.TrusteeValueFromSID(sid)},
		}
	}
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{entry(me), entry(system)}, nil)
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(filepath.Clean(dir), windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}
