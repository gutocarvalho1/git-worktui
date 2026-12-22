//go:build !windows

package tui

import (
	"os"

	tea "charm.land/bubbletea/v2"
)

func openInteractiveTTY() (*os.File, *os.File, error) {
	if !hasInteractiveStdin() {
		return nil, nil, ErrNoTTY
	}
	ttyIn, ttyOut, err := tea.OpenTTY()
	if err != nil {
		return nil, nil, ErrNoTTY
	}
	return ttyIn, ttyOut, nil
}

func hasInteractiveStdin() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	if fi.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	if devNull, err := os.Stat(os.DevNull); err == nil && os.SameFile(fi, devNull) {
		return false
	}
	return true
}
