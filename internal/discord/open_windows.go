package discord

import (
	"io"
	"os"
	"strconv"
)

func open(i int) (io.ReadWriteCloser, error) {
	return os.OpenFile(`\\.\pipe\discord-ipc-`+strconv.Itoa(i), os.O_RDWR, 0)
}
