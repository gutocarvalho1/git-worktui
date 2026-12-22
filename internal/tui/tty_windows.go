//go:build windows

package tui

import (
	"os"
	"syscall"

	tea "charm.land/bubbletea/v2"
)

func openInteractiveTTY() (*os.File, *os.File, error) {
	if !isConsoleFile(os.Stdin) {
		return nil, nil, ErrNoTTY
	}
	ttyIn, ttyOut, err := tea.OpenTTY()
	if err != nil {
		return nil, nil, ErrNoTTY
	}
	if !isConsoleFile(ttyIn) || !isConsoleFile(ttyOut) {
		closeTTY(ttyIn, ttyOut)
		return nil, nil, ErrNoTTY
	}
	return ttyIn, ttyOut, nil
}

func isConsoleFile(f *os.File) bool {
	if f == nil {
		return false
	}
	var mode uint32
	return syscall.GetConsoleMode(syscall.Handle(f.Fd()), &mode) == nil
}
