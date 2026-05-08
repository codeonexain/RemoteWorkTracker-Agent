package tracker

import (
	"syscall"
	"unsafe"
)

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procGetWindowTextW      = user32.NewProc("GetWindowTextW")
	procGetLastInputInfo    = user32.NewProc("GetLastInputInfo")
)

type LASTINPUTINFO struct {
	CbSize uint32
	DwTime uint32
}

func GetActiveWindowTitle() (string, error) {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return "", nil
	}
	buf := make([]uint16, 256)
	procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf), nil
}

func GetIdleDuration() (uint32, error) {
	lii := LASTINPUTINFO{CbSize: uint32(unsafe.Sizeof(LASTINPUTINFO{}))}
	ret, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&lii)))
	if ret == 0 {
		return 0, syscall.GetLastError()
	}
	ms, _, _ := kernel32.NewProc("GetTickCount").Call()
	if ms == 0 {
		return 0, syscall.GetLastError()
	}
	idle := uint32(ms) - lii.DwTime
	return idle / 1000, nil
}
