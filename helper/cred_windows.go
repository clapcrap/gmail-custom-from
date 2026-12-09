//go:build windows

package main

import (
	"strings"
	"syscall"
	"unsafe"
)

// Windows Credential Manager access via advapi32 (CredWriteW / CredReadW /
// CredDeleteW / CredEnumerateW). Passwords are stored as generic
// credentials under target name "GmailCustomFrom/<profileId>".

var (
	advapi32         = syscall.NewLazyDLL("advapi32.dll")
	procCredWriteW   = advapi32.NewProc("CredWriteW")
	procCredReadW    = advapi32.NewProc("CredReadW")
	procCredDeleteW  = advapi32.NewProc("CredDeleteW")
	procCredEnumW    = advapi32.NewProc("CredEnumerateW")
	procCredFree     = advapi32.NewProc("CredFree")
)

const (
	credTypeGeneric        = 1
	credPersistLocalMachine = 2
	errorNotFound          = 1168 // ERROR_NOT_FOUND
)

// credentialW mirrors the Win32 CREDENTIALW struct (x64 size: 80 bytes).
type credentialW struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        syscall.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

func credTarget(profileID string) string {
	return credentialTargetPrefix + profileID
}

func credSet(loc *localizer, profileID, username, password string) error {
	target, err := syscall.UTF16PtrFromString(credTarget(profileID))
	if err != nil {
		return err
	}
	user, err := syscall.UTF16PtrFromString(username)
	if err != nil {
		return err
	}
	blob := []byte(password)
	cred := credentialW{
		Type:               credTypeGeneric,
		TargetName:         target,
		CredentialBlobSize: uint32(len(blob)),
		Persist:            credPersistLocalMachine,
		UserName:           user,
	}
	if len(blob) > 0 {
		cred.CredentialBlob = &blob[0]
	}
	r, _, errno := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	if r == 0 {
		return loc.errf("helper.credSaveFailed", errno)
	}
	return nil
}

func credGet(loc *localizer, profileID string) (string, bool, error) {
	target, err := syscall.UTF16PtrFromString(credTarget(profileID))
	if err != nil {
		return "", false, err
	}
	var pcred *credentialW
	r, _, errno := procCredReadW.Call(
		uintptr(unsafe.Pointer(target)),
		uintptr(credTypeGeneric),
		0,
		uintptr(unsafe.Pointer(&pcred)),
	)
	if r == 0 {
		if errno == syscall.Errno(errorNotFound) {
			return "", false, nil
		}
		return "", false, loc.errf("helper.credReadFailed", errno)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(pcred)))
	if pcred.CredentialBlobSize == 0 || pcred.CredentialBlob == nil {
		return "", true, nil
	}
	blob := unsafe.Slice(pcred.CredentialBlob, pcred.CredentialBlobSize)
	return string(blob), true, nil
}

func credDelete(loc *localizer, profileID string) error {
	target, err := syscall.UTF16PtrFromString(credTarget(profileID))
	if err != nil {
		return err
	}
	r, _, errno := procCredDeleteW.Call(
		uintptr(unsafe.Pointer(target)),
		uintptr(credTypeGeneric),
		0,
	)
	if r == 0 && errno != syscall.Errno(errorNotFound) {
		return loc.errf("helper.credDeleteFailed", errno)
	}
	return nil
}

// credPurgeAll deletes every credential stored by this helper.
func credPurgeAll(loc *localizer) (int, error) {
	filter, err := syscall.UTF16PtrFromString(credentialTargetPrefix + "*")
	if err != nil {
		return 0, err
	}
	var count uint32
	var pcreds **credentialW
	r, _, errno := procCredEnumW.Call(
		uintptr(unsafe.Pointer(filter)),
		0,
		uintptr(unsafe.Pointer(&count)),
		uintptr(unsafe.Pointer(&pcreds)),
	)
	if r == 0 {
		if errno == syscall.Errno(errorNotFound) {
			return 0, nil
		}
		return 0, loc.errf("helper.credEnumFailed", errno)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(pcreds)))

	deleted := 0
	list := unsafe.Slice(pcreds, count)
	for _, pc := range list {
		if pc == nil || pc.TargetName == nil {
			continue
		}
		name := syscall.UTF16ToString(unsafe.Slice(pc.TargetName, 512))
		if !strings.HasPrefix(name, credentialTargetPrefix) {
			continue
		}
		id := strings.TrimPrefix(name, credentialTargetPrefix)
		if err := credDelete(loc, id); err == nil {
			deleted++
		}
	}
	return deleted, nil
}
