//go:build !windows

package core

import (
	"os"
	"strings"
)

// ResolveShell returns $SHELL on Unix systems, falling back to /bin/sh.
func ResolveShell() string {
	if sh := strings.TrimSpace(os.Getenv("SHELL")); sh != "" {
		return sh
	}
	return "/bin/sh"
}
