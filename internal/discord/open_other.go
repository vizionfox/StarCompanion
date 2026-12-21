//go:build !windows

package discord

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
)

func open(i int) (io.ReadWriteCloser, error) {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	return net.Dial("unix", filepath.Join(dir, "discord-ipc-"+strconv.Itoa(i)))
}
