package git_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gutocarvalho1/git-worktui/internal/git"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

func TestRemoveWorktree_RealRepo(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)

	// Clean linked worktree removes without force.
	cleanPath := tr.AddWorktree("wt-clean", "feat/clean")
	if err := git.RemoveWorktree(ctx, tr.Root, cleanPath, false); err != nil {
		t.Fatalf("RemoveWorktree(clean, force=false) failed: %v", err)
	}
	if _, err := os.Stat(cleanPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("clean worktree path %q still exists after remove: %v", cleanPath, err)
	}

	// Dirty linked worktree fails without force, succeeds with force.
	dirtyPath := tr.AddWorktree("wt-dirty", "feat/dirty")
	if err := os.WriteFile(filepath.Join(dirtyPath, "untracked.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatalf("write untracked file: %v", err)
	}
	if err := git.RemoveWorktree(ctx, tr.Root, dirtyPath, false); err == nil {
		t.Fatal("RemoveWorktree(dirty, force=false) succeeded, want error")
	}
	if _, err := os.Stat(dirtyPath); err != nil {
		t.Errorf("dirty worktree path %q should still exist after failed remove: %v", dirtyPath, err)
	}

	if err := git.RemoveWorktree(ctx, tr.Root, dirtyPath, true); err != nil {
		t.Fatalf("RemoveWorktree(dirty, force=true) failed: %v", err)
	}
	if _, err := os.Stat(dirtyPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("dirty worktree path %q still exists after force remove: %v", dirtyPath, err)
	}

	// Locked worktree fails even with force=true (single --force never unlocks).
	lockedPath := tr.AddWorktree("wt-locked", "feat/locked")
	tr.LockWorktree(lockedPath, "do not touch")
	if err := git.RemoveWorktree(ctx, tr.Root, lockedPath, true); err == nil {
		t.Fatal("RemoveWorktree(locked, force=true) succeeded, want error")
	}
	if _, err := os.Stat(lockedPath); err != nil {
		t.Errorf("locked worktree path %q should still exist: %v", lockedPath, err)
	}
}

func TestDeleteBranch_RealRepo(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)

	// Merged branch is deleted by git branch -d.
	tr.Git(tr.Root, "branch", "feat/merged")
	if err := git.DeleteBranch(ctx, tr.Root, "feat/merged"); err != nil {
		t.Fatalf("DeleteBranch(merged) failed: %v", err)
	}
	exists, err := git.LocalBranchExists(ctx, tr.Root, "feat/merged")
	if err != nil {
		t.Fatalf("LocalBranchExists(merged): %v", err)
	}
	if exists {
		t.Errorf("merged branch still exists after DeleteBranch")
	}

	// Unmerged branch is refused (never -D).
	tr.Git(tr.Root, "checkout", "-b", "feat/unmerged")
	tr.CommitFile(tr.Root, "unmerged.txt", "work\n", "Unmerged commit")
	tr.Git(tr.Root, "checkout", "main")

	err = git.DeleteBranch(ctx, tr.Root, "feat/unmerged")
	if err == nil {
		t.Fatal("DeleteBranch(unmerged) succeeded, want error")
	}
	var cmdErr *git.CommandError
	if !errors.As(err, &cmdErr) {
		t.Errorf("error = %T (%v), want *git.CommandError", err, err)
	}
	exists, err = git.LocalBranchExists(ctx, tr.Root, "feat/unmerged")
	if err != nil {
		t.Fatalf("LocalBranchExists(unmerged): %v", err)
	}
	if !exists {
		t.Errorf("unmerged branch was deleted, must remain intact")
	}
}

func TestPruneWorktrees_RealRepo(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)

	activePath := tr.AddWorktree("wt-active", "feat/active")
	stalePath := tr.MakeStaleWorktree("wt-stale", "feat/stale")

	before, err := git.ListWorktrees(ctx, tr.Root)
	if err != nil {
		t.Fatalf("ListWorktrees(before): %v", err)
	}
	if len(before) != 3 {
		t.Fatalf("got %d worktrees before prune, want 3", len(before))
	}

	if err := git.PruneWorktrees(ctx, tr.Root); err != nil {
		t.Fatalf("PruneWorktrees failed: %v", err)
	}

	after, err := git.ListWorktrees(ctx, tr.Root)
	if err != nil {
		t.Fatalf("ListWorktrees(after): %v", err)
	}
	if len(after) != 2 {
		t.Fatalf("got %d worktrees after prune, want 2: %+v", len(after), after)
	}
	for _, wt := range after {
		if wt.Path == stalePath {
			t.Errorf("stale worktree %q still listed after prune", stalePath)
		}
	}
	if _, err := os.Stat(activePath); err != nil {
		t.Errorf("active worktree %q affected by prune: %v", activePath, err)
	}
}

func TestIsAncestor_RealRepo(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)

	// Branch at main is an ancestor of main.
	tr.Git(tr.Root, "branch", "feat/at-main")
	ok, err := git.IsAncestor(ctx, tr.Root, "refs/heads/feat/at-main", "main")
	if err != nil || !ok {
		t.Fatalf("IsAncestor(at-main, main) = (%v, %v), want (true, nil)", ok, err)
	}

	// Branch with an unmerged commit is NOT an ancestor of main.
	tr.Git(tr.Root, "checkout", "-b", "feat/ahead")
	tr.CommitFile(tr.Root, "ahead.txt", "ahead\n", "Ahead commit")
	tr.Git(tr.Root, "checkout", "main")

	ok, err = git.IsAncestor(ctx, tr.Root, "refs/heads/feat/ahead", "main")
	if err != nil || ok {
		t.Fatalf("IsAncestor(ahead, main) = (%v, %v), want (false, nil)", ok, err)
	}

	// After merging into main, it becomes an ancestor.
	tr.Git(tr.Root, "merge", "--no-ff", "-m", "Merge feat/ahead", "feat/ahead")
	ok, err = git.IsAncestor(ctx, tr.Root, "refs/heads/feat/ahead", "main")
	if err != nil || !ok {
		t.Fatalf("IsAncestor(merged, main) = (%v, %v), want (true, nil)", ok, err)
	}

	// Invalid ref returns a non-nil error (not false, nil).
	ok, err = git.IsAncestor(ctx, tr.Root, "refs/heads/does-not-exist", "main")
	if err == nil || ok {
		t.Fatalf("IsAncestor(invalid, main) = (%v, %v), want (false, error)", ok, err)
	}
}

func TestParseVersion(t *testing.T) {
	for output, want := range map[string][2]int{
		"git version 2.43.0\n":                 {2, 43},
		"git version 2.39.3 (Apple Git-145)\n": {2, 39},
		"git version 2.45.0.windows.1\n":       {2, 45},
	} {
		major, minor, err := git.ParseVersion(output)
		if err != nil || major != want[0] || minor != want[1] {
			t.Errorf("ParseVersion(%q) = %d.%d, %v, want %d.%d", output, major, minor, err, want[0], want[1])
		}
	}
	if _, _, err := git.ParseVersion("nonsense"); err == nil {
		t.Error("ParseVersion(nonsense) succeeded, want error")
	}
}
