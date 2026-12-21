package core_test

import (
	"context"
	"errors"
	"testing"

	"github.com/gutocarvalho1/git-wt/internal/core"
	"github.com/gutocarvalho1/git-wt/internal/testrepo"
)

func TestRepoWorktreePath(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)
	linked := tr.AddWorktree("wt-feat", "feat/path-lookup")
	spaced := tr.AddWorktree("wt with spaces", "fix/space-dir")
	_ = tr.AddDetachedWorktree("wt-detached")
	stale := tr.MakeStaleWorktree("wt-stale", "stale-branch")
	// Create a local branch that is not checked out in any worktree.
	tr.Git(tr.Root, "branch", "not-checked-out")

	for _, tc := range []struct {
		name string
		wd   string
	}{
		{name: "from main worktree", wd: tr.Root},
		{name: "from linked worktree", wd: linked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, err := core.DiscoverRepo(ctx, tc.wd)
			if err != nil {
				t.Fatalf("DiscoverRepo(%s) failed: %v", tc.wd, err)
			}

			foundTests := []struct {
				branch string
				want   string
			}{
				{branch: "main", want: tr.Root},
				{branch: "feat/path-lookup", want: linked},
				{branch: "fix/space-dir", want: spaced},
				{branch: "stale-branch", want: stale},
			}
			for _, ft := range foundTests {
				got, err := repo.WorktreePath(ctx, ft.branch)
				if err != nil {
					t.Errorf("WorktreePath(%q) unexpected error: %v", ft.branch, err)
					continue
				}
				if got != ft.want {
					t.Errorf("WorktreePath(%q) = %q, want %q", ft.branch, got, ft.want)
				}
			}

			notFoundBranches := []string{
				"nonexistent",
				"not-checked-out",
				"feat",
				"refs/heads/main",
				"",
			}
			for _, branch := range notFoundBranches {
				got, err := repo.WorktreePath(ctx, branch)
				if !errors.Is(err, core.ErrWorktreeNotFound) {
					t.Errorf("WorktreePath(%q) = (%q, %v), want ErrWorktreeNotFound", branch, got, err)
				}
			}
		})
	}
}
