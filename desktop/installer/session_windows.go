package main

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var wtsQuerySessionInformation = windows.NewLazySystemDLL("wtsapi32.dll").NewProc("WTSQuerySessionInformationW")

const (
	wtsCurrentSession = 0xFFFFFFFF
	wtsUserName       = 5
	wtsDomainName     = 7
)

// runsAsSessionUser reports whether the installer runs as the person signed
// in to this session, which it does not when an administrator typed in their
// own credentials at the elevation prompt. When it cannot tell, it assumes so.
var runsAsSessionUser = func() bool {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return true
	}
	account, domain, _, err := user.User.Sid.LookupAccount("")
	if err != nil {
		return true
	}
	sessionAccount, ok := sessionInfo(wtsUserName)
	if !ok || sessionAccount == "" {
		return true
	}
	sessionDomain, ok := sessionInfo(wtsDomainName)
	if !ok {
		return true
	}
	return strings.EqualFold(account, sessionAccount) && strings.EqualFold(domain, sessionDomain)
}

func sessionInfo(class uintptr) (string, bool) {
	var buf *uint16
	var n uint32
	r, _, _ := wtsQuerySessionInformation.Call(0, wtsCurrentSession, class, uintptr(unsafe.Pointer(&buf)), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return "", false
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(buf)))
	return windows.UTF16PtrToString(buf), true
}
