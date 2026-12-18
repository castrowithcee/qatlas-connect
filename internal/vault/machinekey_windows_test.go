//go:build windows

package vault

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// On Windows the machine key file admits the user alone, with an access list that inherits nothing.
func TestMachineKeyFileAdmitsTheUserAlone(t *testing.T) {
	_, path := keptVault(t)
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := sd.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		t.Fatalf("the access list of the machine key file inherits (control %#x, %v)", control, err)
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil || acl.AceCount != 1 {
		t.Fatalf("the machine key file has an access list of %v entries, %v, want one", acl, err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	var ace *windows.ACCESS_ALLOWED_ACE
	if err := windows.GetAce(acl, 0, &ace); err != nil {
		t.Fatal(err)
	}
	if sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart)); !sid.Equals(user.User.Sid) {
		t.Fatalf("the machine key file admits %v, want the user %v", sid, user.User.Sid)
	}
}
