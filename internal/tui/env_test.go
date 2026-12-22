package tui

import (
	"strings"
	"testing"
)

func TestNoColorEnv_CaseSensitivity(t *testing.T) {
	t.Run("case-insensitive (Windows) normalizes and matches mixed-case NO_COLOR and TERM", func(t *testing.T) {
		norm := normalizeNoColorEnv([]string{"Path=C:\\Windows", "No_Color=yes", "Term=xterm"}, true)
		if got := strings.Join(norm, ";"); got != "Path=C:\\Windows;NO_COLOR=1;Term=xterm" {
			t.Errorf("normalizeNoColorEnv(mixed case, true) = %q", got)
		}

		normEmpty := normalizeNoColorEnv([]string{"no_color=", "Term=xterm"}, true)
		if got := strings.Join(normEmpty, ";"); got != "no_color=;Term=xterm" {
			t.Errorf("normalizeNoColorEnv(empty mixed case, true) = %q", got)
		}

		if !isNoColorEnv([]string{"No_Color=yes"}, true) {
			t.Error("isNoColorEnv(No_Color=yes, true) = false, want true")
		}
		if isNoColorEnv([]string{"no_color=", "Term=xterm"}, true) {
			t.Error("isNoColorEnv(no_color=, true) = true, want false")
		}
		if !isNoColorEnv([]string{"Term=dumb"}, true) {
			t.Error("isNoColorEnv(Term=dumb, true) = false, want true")
		}
		if isNoColorEnv([]string{"Term=xterm-256color"}, true) {
			t.Error("isNoColorEnv(Term=xterm-256color, true) = true, want false")
		}
	})

	t.Run("case-sensitive (Unix) requires exact uppercase NO_COLOR and TERM", func(t *testing.T) {
		norm := normalizeNoColorEnv([]string{"No_Color=yes", "NO_COLOR=1"}, false)
		if got := strings.Join(norm, ";"); got != "No_Color=yes;NO_COLOR=1" {
			t.Errorf("normalizeNoColorEnv(mixed case, false) = %q", got)
		}

		if isNoColorEnv([]string{"No_Color=yes", "Term=dumb"}, false) {
			t.Error("isNoColorEnv(mixed case, false) = true, want false on case-sensitive platforms")
		}
		if !isNoColorEnv([]string{"NO_COLOR=yes"}, false) {
			t.Error("isNoColorEnv(NO_COLOR=yes, false) = false, want true")
		}
		if !isNoColorEnv([]string{"TERM=dumb"}, false) {
			t.Error("isNoColorEnv(TERM=dumb, false) = false, want true")
		}
	})
}
