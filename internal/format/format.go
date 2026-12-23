package format

import (
	"fmt"
	"strings"
	"time"

	"github.com/gutocarvalho1/git-worktui/internal/core"
)

// Branch formats a worktree's branch label for display.
func Branch(wt core.Worktree) string {
	switch {
	case wt.Detached:
		return "(detached)"
	case wt.Bare:
		return "(bare)"
	case wt.Branch == "":
		return "-"
	default:
		return wt.Branch
	}
}

// DirtyCounts formats staged, unstaged, and untracked counts as "+N ~N ?N" or "clean".
func DirtyCounts(staged, unstaged, untracked int) string {
	var parts []string
	if staged > 0 {
		parts = append(parts, fmt.Sprintf("+%d", staged))
	}
	if unstaged > 0 {
		parts = append(parts, fmt.Sprintf("~%d", unstaged))
	}
	if untracked > 0 {
		parts = append(parts, fmt.Sprintf("?%d", untracked))
	}
	if len(parts) == 0 {
		return "clean"
	}
	return strings.Join(parts, " ")
}

// DirtyStatus formats a worktree's working tree status cell.
func DirtyStatus(ws core.WorktreeStatus) string {
	if ws.Stale || ws.Bare {
		return "-"
	}
	if ws.Err != nil {
		return "error"
	}
	return DirtyCounts(ws.Staged, ws.Unstaged, ws.Untracked)
}

// Upstream formats ahead/behind tracking status, "gone" or "no upstream".
func Upstream(ws core.WorktreeStatus) string {
	if ws.Stale || ws.Bare || ws.Err != nil {
		return "-"
	}
	if ws.UpstreamGone {
		return "gone"
	}
	if !ws.HasUpstream {
		return "no upstream"
	}
	if ws.Ahead == 0 && ws.Behind == 0 {
		return "up to date"
	}

	var parts []string
	if ws.Ahead > 0 {
		parts = append(parts, fmt.Sprintf("↑%d", ws.Ahead))
	}
	if ws.Behind > 0 {
		parts = append(parts, fmt.Sprintf("↓%d", ws.Behind))
	}
	return strings.Join(parts, " ")
}

// Base formats a worktree's state against the base branch.
func Base(ws core.WorktreeStatus) string {
	switch {
	case ws.Stale || ws.Bare || ws.Err != nil || ws.Base.Name == "":
		return "-"
	case ws.Base.Landed:
		return "landed"
	case ws.Base.Empty:
		return "empty"
	default:
		return fmt.Sprintf("↑%d ↓%d", ws.Base.Ahead, ws.Base.Behind)
	}
}

// RelativeAge formats the elapsed time between t and now as a compact relative age.
func RelativeAge(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d/(24*time.Hour)))
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%dmo ago", int(d/(30*24*time.Hour)))
	default:
		return fmt.Sprintf("%dy ago", int(d/(365*24*time.Hour)))
	}
}

// LastCommit formats a worktree's last commit age and subject.
func LastCommit(ws core.WorktreeStatus, now time.Time) string {
	if ws.LastCommit == nil {
		return "-"
	}
	age := RelativeAge(now, ws.LastCommit.Time)
	if ws.LastCommit.Subject == "" {
		return age
	}
	return age + " " + ws.LastCommit.Subject
}

// Flags formats worktree flags (main, locked, stale) as a comma-separated list.
func Flags(wt core.Worktree) string {
	var flags []string
	if wt.Main {
		flags = append(flags, "main")
	}
	if wt.Locked {
		flags = append(flags, "locked")
	}
	if wt.Stale {
		flags = append(flags, "stale")
	}
	return strings.Join(flags, ",")
}
