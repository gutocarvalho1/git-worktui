package tui

import "strings"

// NormalizeNoColorEnv returns a copy of env where any non-empty NO_COLOR value
// is normalized to "NO_COLOR=1". Per https://no-color.org/, any non-empty
// NO_COLOR disables color, while an empty NO_COLOR= leaves color enabled.
func NormalizeNoColorEnv(env []string) []string {
	out := make([]string, len(env))
	for i, entry := range env {
		if val, ok := strings.CutPrefix(entry, "NO_COLOR="); ok && val != "" {
			out[i] = "NO_COLOR=1"
		} else {
			out[i] = entry
		}
	}
	return out
}

// IsNoColorEnv reports whether env disables terminal color output (non-empty
// NO_COLOR or TERM=dumb).
func IsNoColorEnv(env []string) bool {
	var noColorVal string
	var termVal string
	for _, entry := range env {
		if val, ok := strings.CutPrefix(entry, "NO_COLOR="); ok {
			noColorVal = val
		} else if val, ok := strings.CutPrefix(entry, "TERM="); ok {
			termVal = val
		}
	}
	return noColorVal != "" || termVal == "dumb"
}
