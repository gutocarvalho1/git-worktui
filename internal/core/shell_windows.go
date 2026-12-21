//go:build windows

package core

import (
	"os"
	"strings"
)

// ResolveShell returns %COMSPEC% on Windows systems, falling back to cmd.exe.
func ResolveShell() string {
	if sh := strings.TrimSpace(os.Getenv("COMSPEC")); sh != "" {
		return sh
	}
	return "cmd.exe"
}
