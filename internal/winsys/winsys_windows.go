// Package winsys holds the few Windows calls that StarCompanion needs.
package winsys

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	crypt32   = syscall.NewLazyDLL("crypt32.dll")
	protect   = crypt32.NewProc("CryptProtectData")
	unprotect = crypt32.NewProc("CryptUnprotectData")
	localFree = syscall.NewLazyDLL("kernel32.dll").NewProc("LocalFree")
	msgBox    = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
)

type blob struct {
	size uint32
	data *byte
}

func crypt(p *syscall.LazyProc, in []byte) ([]byte, error) {
	if len(in) == 0 {
		return nil, errors.New("nothing to protect")
	}
	src, out := blob{uint32(len(in)), &in[0]}, blob{}
	const noUI = 1
	ok, _, err := p.Call(uintptr(unsafe.Pointer(&src)), 0, 0, 0, 0, noUI, uintptr(unsafe.Pointer(&out)))
	if ok == 0 {
		return nil, err
	}
	defer localFree.Call(uintptr(unsafe.Pointer(out.data)))
	return append([]byte(nil), unsafe.Slice(out.data, out.size)...), nil
}

// Protect encrypts b so that only this Windows user can read it.
func Protect(b []byte) ([]byte, error) { return crypt(protect, b) }

// Unprotect reverses Protect.
func Unprotect(b []byte) ([]byte, error) { return crypt(unprotect, b) }

// Running tells whether a program with this file name is running.
func Running(name string) bool {
	h, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	e := syscall.ProcessEntry32{}
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(h, &e); err == nil; err = syscall.Process32Next(h, &e) {
		if strings.EqualFold(syscall.UTF16ToString(e.ExeFile[:]), name) {
			return true
		}
	}
	return false
}

// OpenWindow shows url in its own Edge window, or in the default browser.
func OpenWindow(url string) error {
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		edge := filepath.Join(os.Getenv(env), `Microsoft\Edge\Application\msedge.exe`)
		if _, err := os.Stat(edge); err == nil {
			if exec.Command(edge, "--app="+url, "--window-size=1180,860").Start() == nil {
				return nil
			}
		}
	}
	return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
}

// Alert shows an error, since the program has no console.
func Alert(text string) {
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString("StarCompanion")
	msgBox.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x10)
}
