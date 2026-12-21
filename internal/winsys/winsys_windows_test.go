package winsys

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestProtect(t *testing.T) {
	secret := []byte("test-passphrase")
	b, err := Protect(secret)
	if err != nil || bytes.Contains(b, secret) {
		t.Fatal("not encrypted", err)
	}
	if p, err := Unprotect(b); err != nil || !bytes.Equal(p, secret) {
		t.Fatal(string(p), err)
	}
}

func TestRunning(t *testing.T) {
	exe, _ := os.Executable()
	if !Running(filepath.Base(exe)) || Running("no-such-program.exe") {
		t.Fatal("process list is wrong")
	}
}
