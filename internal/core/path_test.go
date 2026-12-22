package core_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gutocarvalho1/git-worktui/internal/core"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

func TestSamePath(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("mkdir real: %v", err)
	}

	if !core.SamePath(realDir, filepath.Join(realDir, ".")) {
		t.Error("SamePath should match cleaned equivalent paths")
	}
	if core.SamePath("", ".") {
		t.Error("SamePath(\"\", \".\") = true, want false")
	}
	if !core.SamePath("", "") {
		t.Error("SamePath(\"\", \"\") = false, want true")
	}
	if core.SamePath(realDir, filepath.Join(base, "other")) {
		t.Error("SamePath should be false for distinct directories")
	}

	linkDir := filepath.Join(base, "link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if !core.SamePath(realDir, linkDir) {
		t.Errorf("SamePath(%q, %q) = false, want true for symlinked directory", realDir, linkDir)
	}
	if !core.SamePath(filepath.Join(realDir, "missing-leaf"), filepath.Join(linkDir, "missing-leaf")) {
		t.Error("SamePath should resolve symlinked ancestor even when leaf does not exist")
	}
}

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
