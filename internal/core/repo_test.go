package core_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/gutocarvalho1/git-worktui/internal/core"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

func TestDiscoverRepoAndListWorktrees(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)
	linked := tr.AddWorktree("wt-feature", "feat/list")
	detached := tr.AddDetachedWorktree("wt-detached")
	locked := tr.AddWorktree("wt-locked", "locked")
	tr.LockWorktree(locked, "pinned")
	stale := tr.MakeStaleWorktree("wt-stale", "stale")

	for _, dir := range []string{tr.Root, linked} {
		repo, err := core.DiscoverRepo(ctx, dir)
		if err != nil {
			t.Fatalf("DiscoverRepo(%s) failed: %v", dir, err)
		}
		if repo.WorktreeRoot != dir {
			t.Errorf("WorktreeRoot = %q, want %q", repo.WorktreeRoot, dir)
		}
		if repo.MainWorktree != tr.Root {
			t.Errorf("MainWorktree = %q, want %q", repo.MainWorktree, tr.Root)
		}
		if repo.CommonDir != filepath.Join(tr.Root, ".git") {
			t.Errorf("CommonDir = %q, want %q", repo.CommonDir, filepath.Join(tr.Root, ".git"))
		}

		wts, err := repo.ListWorktrees(ctx)
		if err != nil {
			t.Fatalf("ListWorktrees(%s) failed: %v", dir, err)
		}
		if len(wts) != 5 {
			t.Fatalf("got %d worktrees, want 5", len(wts))
		}

		byPath := make(map[string]core.Worktree, len(wts))
		for _, wt := range wts {
			byPath[wt.Path] = wt
		}

		if wt := byPath[tr.Root]; !wt.Main || wt.Branch != "main" {
			t.Errorf("unexpected main worktree: %+v", wt)
		}
		if wt := byPath[linked]; wt.Main || wt.Branch != "feat/list" {
			t.Errorf("unexpected linked worktree: %+v", wt)
		}
		if wt := byPath[detached]; !wt.Detached || wt.Branch != "" {
			t.Errorf("unexpected detached worktree: %+v", wt)
		}
		if wt := byPath[locked]; !wt.Locked || wt.LockedReason != "pinned" {
			t.Errorf("unexpected locked worktree: %+v", wt)
		}
		if wt := byPath[stale]; !wt.Stale {
			t.Errorf("unexpected stale worktree: %+v", wt)
		}
	}
}

func TestDiscoverRepo_OutsideRepo(t *testing.T) {
	_, err := core.DiscoverRepo(context.Background(), t.TempDir())
	if !errors.Is(err, core.ErrNotARepo) {
		t.Fatalf("DiscoverRepo outside repo: got %v, want ErrNotARepo", err)
	}
}
