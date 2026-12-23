package tui

import (
	"fmt"
	"strings"

	"github.com/gutocarvalho1/git-worktui/internal/format"
)

const maxVisibleSuggestions = 8

func (d *newDialog) view(width, height int, th theme) string {
	var lines []string
	lines = append(lines, capLineWidth(th.title.Render("New worktree"), width), "")

	// Branch input row.
	if d.focus == newFocusBranch {
		lines = append(lines, capLineWidth(d.branchInput.View(), width))
	} else {
		branchVal := d.branchInput.Value()
		if branchVal == "" {
			branchVal = th.muted.Render("(empty)")
		}
		lines = append(lines, capLineWidth("Branch: "+branchVal, width))
	}

	// Base branch row.
	if d.focus == newFocusBase {
		lines = append(lines, capLineWidth(d.baseInput.View(), width))
	} else {
		var baseDisplay string
		val := strings.TrimSpace(d.baseInput.Value())
		switch {
		case val != "":
			baseDisplay = val
		case !d.baseLoaded:
			baseDisplay = "loading…"
		case d.baseErr != nil:
			baseDisplay = "(none — press ctrl+b to choose)"
		default:
			baseDisplay = "(default)"
		}
		baseLine := fmt.Sprintf("Base:   %s  %s", baseDisplay, th.muted.Render("(ctrl+b to change)"))
		lines = append(lines, capLineWidth(baseLine, width))
	}

	lines = append(lines, "")

	if d.submitting {
		lines = append(lines, capLineWidth(th.muted.Render("Creating worktree…"), width), "")
	}

	if d.err != nil {
		lines = append(lines, capLineWidth(th.err.Render(fmt.Sprintf("Error: %v", d.err)), width))
		if d.checkedOutPath != "" {
			offer := fmt.Sprintf("Press g or enter to go to %s, or edit the branch name.", d.checkedOutPath)
			lines = append(lines, capLineWidth(th.selected.Render(offer), width))
		}
		lines = append(lines, "")
	}

	// Live branch suggestions (local & remote).
	matches := d.filteredSuggestions()
	if !d.branchesLoaded {
		lines = append(lines, capLineWidth(th.muted.Render("Loading branches…"), width))
	} else if len(matches) > 0 {
		heading := "Matching branches:"
		if d.focus == newFocusBase {
			heading = "Base branch suggestions:"
		}
		lines = append(lines, capLineWidth(th.header.Render(heading), width))

		limit := maxVisibleSuggestions
		if height > 0 {
			avail := height - len(lines) - 3
			if avail < 1 {
				avail = 1
			}
			if avail < limit {
				limit = avail
			}
		}

		sel := d.suggestionIdx
		if sel < 0 {
			sel = 0
		}
		if sel >= len(matches) {
			sel = len(matches) - 1
		}

		start := 0
		if sel >= limit {
			start = sel - limit + 1
		}
		end := min(len(matches), start+limit)

		for i := start; i < end; i++ {
			b := matches[i]
			label := sanitizeCell(b.Ref())
			prefix := "  "
			if i == sel {
				prefix = th.selected.Render("> ")
				label = th.selected.Render(label)
			} else if b.Remote != "" {
				label = th.muted.Render(label)
			}
			lines = append(lines, capLineWidth(prefix+label, width))
		}
		if len(matches) > end {
			more := fmt.Sprintf("  … and %d more", len(matches)-end)
			lines = append(lines, capLineWidth(th.muted.Render(more), width))
		}
	} else {
		lines = append(lines, capLineWidth(th.muted.Render("No matching branches (will create a new branch)."), width))
	}

	var footer string
	switch {
	case d.checkedOutPath != "":
		footer = "g/enter: go to worktree  esc: cancel"
	case d.focus == newFocusBase:
		footer = "enter/ctrl+b: back to branch  tab: accept  ↑/↓: select  esc: cancel"
	default:
		footer = "enter: create  tab: accept  ↑/↓: select  ctrl+b: base branch  esc: cancel"
	}
	lines = append(lines, "", capLineWidth(th.muted.Render(footer), width))
	return strings.Join(lines, "\n")
}

func (d *removeDialog) view(width int, th theme) string {
	title := "Remove worktree"
	if d.force {
		title = "Force remove worktree"
	}

	var lines []string
	lines = append(lines, capLineWidth(th.title.Render(title), width), "")

	if d.loading {
		lines = append(
			lines,
			capLineWidth(th.muted.Render("Inspecting worktree…"), width),
			"",
			capLineWidth(th.muted.Render("esc: cancel"), width),
		)
		return strings.Join(lines, "\n")
	}

	info := d.info
	wt := info.Worktree

	if d.force {
		lines = append(
			lines,
			capLineWidth(th.err.Render("Warning: uncommitted and untracked changes will be discarded."), width),
			"",
		)
	}

	lines = append(
		lines,
		capLineWidth(fmt.Sprintf("Worktree:     %s", sanitizeCell(format.Branch(wt))), width),
		capLineWidth(fmt.Sprintf("Path:         %s", sanitizeCell(wt.Path)), width),
		"",
	)

	uncommitted := info.Staged + info.Unstaged
	var uncommittedText string
	if uncommitted == 0 {
		uncommittedText = "0"
	} else {
		uncommittedText = fmt.Sprintf("%d (%d staged, %d unstaged)", uncommitted, info.Staged, info.Unstaged)
	}
	uncommittedLine := "Uncommitted:  " + uncommittedText
	if uncommitted > 0 {
		uncommittedLine = th.dirty.Render(uncommittedLine)
	}
	lines = append(lines, capLineWidth(uncommittedLine, width))

	untrackedLine := fmt.Sprintf("Untracked:    %d", info.Untracked)
	if info.Untracked > 0 {
		untrackedLine = th.dirty.Render(untrackedLine)
	}
	lines = append(lines, capLineWidth(untrackedLine, width))

	var upstreamText string
	switch {
	case !info.HasUpstream:
		upstreamText = "no upstream"
	case info.Unpushed == 0:
		upstreamText = "up to date with upstream"
	case info.Unpushed == 1:
		upstreamText = "1 unpushed commit"
	default:
		upstreamText = fmt.Sprintf("%d unpushed commits", info.Unpushed)
	}
	upstreamLine := "Upstream:     " + upstreamText
	if info.HasUpstream && info.Unpushed > 0 {
		upstreamLine = th.ahead.Render(upstreamLine)
	}
	lines = append(lines, capLineWidth(upstreamLine, width))

	state := info.Branch
	var mergeText string
	switch {
	case wt.Detached:
		mergeText = "unknown (detached HEAD)"
	case state.Base == "":
		mergeText = "unknown (no base branch)"
	case state.IsBase:
		mergeText = "this is the base branch"
	case state.Empty:
		mergeText = "empty"
	case state.Landed:
		mergeText = fmt.Sprintf("landed in %s", state.Base)
	case state.SquashUnchecked:
		mergeText = fmt.Sprintf("not merged into %s (squash merges need git 2.38 to detect)", state.Base)
	default:
		mergeText = fmt.Sprintf("not landed in %s", state.Base)
	}
	mergeLine := "Merge status: " + mergeText
	if state.Base != "" && !state.IsBase && !state.NothingToLose() {
		mergeLine = th.dirty.Render(mergeLine)
	}
	lines = append(lines, capLineWidth(mergeLine, width), "")

	if d.canDeleteBranch() {
		box := "[ ]"
		if d.deleteBranch {
			box = "[x]"
		}
		toggle := fmt.Sprintf("%s Also delete branch %q", box, wt.Branch)
		if !state.NothingToLose() {
			toggle += " (only if git considers it merged)"
		}
		lines = append(lines, capLineWidth(toggle, width))
	} else {
		lines = append(lines, capLineWidth(th.muted.Render("Detached HEAD — no branch to delete"), width))
	}

	if d.submitting {
		lines = append(lines, "", capLineWidth(th.muted.Render("Removing worktree…"), width))
	}

	actionLabel := "remove"
	if d.force {
		actionLabel = "force remove"
	}
	var footer string
	if d.canDeleteBranch() {
		footer = fmt.Sprintf("y/enter: %s  b/space: toggle delete branch  n/esc: cancel", actionLabel)
	} else {
		footer = fmt.Sprintf("y/enter: %s  n/esc: cancel", actionLabel)
	}
	lines = append(lines, "", capLineWidth(th.muted.Render(footer), width))
	return strings.Join(lines, "\n")
}

func (d *pruneDialog) view(width int, th theme) string {
	var lines []string
	lines = append(lines, capLineWidth(th.title.Render("Prune stale worktrees"), width), "")

	if d.loading {
		lines = append(
			lines,
			capLineWidth(th.muted.Render("Checking for stale worktrees…"), width),
			"",
			capLineWidth(th.muted.Render("esc: cancel"), width),
		)
		return strings.Join(lines, "\n")
	}

	noun := "worktrees"
	if len(d.stale) == 1 {
		noun = "worktree"
	}
	prompt := fmt.Sprintf("Clear git's records for %d stale %s?", len(d.stale), noun)
	lines = append(lines, capLineWidth(prompt, width), "")

	for _, wt := range d.stale {
		entry := fmt.Sprintf("  - %s  %s", sanitizeCell(format.Branch(wt)), sanitizeCell(wt.Path))
		lines = append(lines, capLineWidth(entry, width))
	}

	if d.submitting {
		lines = append(lines, "", capLineWidth(th.muted.Render("Pruning stale worktrees…"), width))
	}

	lines = append(lines, "", capLineWidth(th.muted.Render("y/enter: prune  n/esc: cancel"), width))
	return strings.Join(lines, "\n")
}
