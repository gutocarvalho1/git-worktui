package tui

import (
	"strings"
	"testing"

	"github.com/gutocarvalho1/git-worktui/internal/core"
)

func TestRemoveDialogShowsBranchState(t *testing.T) {
	for want, state := range map[string]core.BranchState{
		"Merge status: empty":                    {Base: "main", Empty: true},
		"Merge status: landed in origin/main":    {Base: "origin/main", Landed: true},
		"Merge status: this is the base branch":  {Base: "main", IsBase: true},
		"Merge status: unknown (no base branch)": {},
		"squash merges need git 2.38":            {Base: "main", SquashUnchecked: true},
	} {
		dlg := &removeDialog{info: core.RemoveInfo{
			Worktree: core.Worktree{Path: "/repos/app.worktrees/x", Branch: "x"},
			Branch:   state,
		}}
		if view := dlg.view(120, newTheme(true)); !strings.Contains(view, want) {
			t.Errorf("view for %+v does not contain %q:\n%s", state, want, view)
		}
	}
}
