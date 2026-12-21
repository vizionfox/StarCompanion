//go:build !windows

// Package winsys holds the few Windows calls that StarCompanion needs.
package winsys

import (
	"errors"
	"fmt"
	"os"
)

var errWindows = errors.New("only available on Windows")

func Protect([]byte) ([]byte, error)   { return nil, errWindows }
func Unprotect([]byte) ([]byte, error) { return nil, errWindows }

// Running is always true here, for development without the game.
func Running(string) bool { return true }

func OpenWindow(url string) error { fmt.Println(url); return nil }
func Alert(text string)           { fmt.Fprintln(os.Stderr, text) }
