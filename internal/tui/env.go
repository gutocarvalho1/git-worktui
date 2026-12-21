package tui

import (
	"runtime"
	"strings"
)

// NormalizeNoColorEnv returns a copy of env where any non-empty NO_COLOR value
// is normalized to "NO_COLOR=1". Per https://no-color.org/, any non-empty
// NO_COLOR disables color, while an empty NO_COLOR= leaves color enabled.
// On Windows, environment variable names are matched case-insensitively.
func NormalizeNoColorEnv(env []string) []string {
	return normalizeNoColorEnv(env, runtime.GOOS == "windows")
}

// IsNoColorEnv reports whether env disables terminal color output (non-empty
// NO_COLOR or TERM=dumb). On Windows, environment variable names are matched
// case-insensitively.
func IsNoColorEnv(env []string) bool {
	return isNoColorEnv(env, runtime.GOOS == "windows")
}

func normalizeNoColorEnv(env []string, caseInsensitive bool) []string {
	out := make([]string, len(env))
	for i, entry := range env {
		key, val, ok := strings.Cut(entry, "=")
		if ok && envKeyMatches(key, "NO_COLOR", caseInsensitive) && val != "" {
			out[i] = "NO_COLOR=1"
		} else {
			out[i] = entry
		}
	}
	return out
}

func isNoColorEnv(env []string, caseInsensitive bool) bool {
	var noColorVal string
	var termVal string
	for _, entry := range env {
		key, val, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if envKeyMatches(key, "NO_COLOR", caseInsensitive) {
			noColorVal = val
		} else if envKeyMatches(key, "TERM", caseInsensitive) {
			termVal = val
		}
	}
	return noColorVal != "" || termVal == "dumb"
}

func envKeyMatches(key, target string, caseInsensitive bool) bool {
	if caseInsensitive {
		return strings.EqualFold(key, target)
	}
	return key == target
}
