package git_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/gutocarvalho1/git-worktui/internal/git"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

func TestAddWorktreeVariants_RealRepo(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)

	tr.AddBareRemote("origin")
	tr.Git(tr.Root, "push", "-u", "origin", "main")

	// Existing local branch at a distinct commit.
	tr.Git(tr.Root, "checkout", "-b", "feat/existing")
	existingSHA := tr.CommitFile(tr.Root, "existing.txt", "existing\n", "Commit on existing")
	tr.Git(tr.Root, "checkout", "main")

	// Remote-only branch at a distinct commit.
	remoteSHA := tr.PushRemoteOnlyBranch("feat/remote-only", "origin")

	mainSHA := tr.Git(tr.Root, "rev-parse", "main")

	// 1. AddWorktree for existing local branch.
	existingPath := filepath.Join(tr.BaseDir, "wt-existing")
	if err := git.AddWorktree(ctx, tr.Root, existingPath, "feat/existing"); err != nil {
		t.Fatalf("AddWorktree(existing) failed: %v", err)
	}
	if got := tr.Git(existingPath, "rev-parse", "HEAD"); got != existingSHA {
		t.Errorf("existing worktree HEAD = %s, want %s", got, existingSHA)
	}
	if got := tr.Git(existingPath, "rev-parse", "--abbrev-ref", "HEAD"); got != "feat/existing" {
		t.Errorf("existing worktree branch = %q, want %q", got, "feat/existing")
	}

	// 2. AddWorktreeTracking for remote-only branch.
	remotePath := filepath.Join(tr.BaseDir, "wt-remote")
	if err := git.AddWorktreeTracking(ctx, tr.Root, remotePath, "feat/remote-only", "refs/remotes/origin/feat/remote-only"); err != nil {
		t.Fatalf("AddWorktreeTracking failed: %v", err)
	}
	if got := tr.Git(remotePath, "rev-parse", "HEAD"); got != remoteSHA {
		t.Errorf("tracking worktree HEAD = %s, want %s", got, remoteSHA)
	}
	if got := tr.Git(remotePath, "rev-parse", "--abbrev-ref", "HEAD"); got != "feat/remote-only" {
		t.Errorf("tracking worktree branch = %q, want %q", got, "feat/remote-only")
	}
	if got := tr.Git(remotePath, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); got != "origin/feat/remote-only" {
		t.Errorf("tracking worktree upstream = %q, want %q", got, "origin/feat/remote-only")
	}

	// 3. AddWorktreeNewBranch for a brand-new branch starting from main.
	newPath := filepath.Join(tr.BaseDir, "nested", "wt-new")
	if err := git.AddWorktreeNewBranch(ctx, tr.Root, newPath, "feat/new", "main"); err != nil {
		t.Fatalf("AddWorktreeNewBranch failed: %v", err)
	}
	if got := tr.Git(newPath, "rev-parse", "HEAD"); got != mainSHA {
		t.Errorf("new worktree HEAD = %s, want %s", got, mainSHA)
	}
	if got := tr.Git(newPath, "rev-parse", "--abbrev-ref", "HEAD"); got != "feat/new" {
		t.Errorf("new worktree branch = %q, want %q", got, "feat/new")
	}

	// 4. AddWorktreeNewBranch starting from a remote-tracking ref (origin/main)
	// must NOT configure origin/main as the new branch's upstream.
	newFromRemotePath := filepath.Join(tr.BaseDir, "wt-new-from-origin")
	if err := git.AddWorktreeNewBranch(ctx, tr.Root, newFromRemotePath, "feat/from-origin", "origin/main"); err != nil {
		t.Fatalf("AddWorktreeNewBranch(origin/main) failed: %v", err)
	}
	if got := tr.Git(newFromRemotePath, "rev-parse", "HEAD"); got != mainSHA {
		t.Errorf("new-from-origin worktree HEAD = %s, want %s", got, mainSHA)
	}
	st, err := git.GetStatus(ctx, newFromRemotePath)
	if err != nil {
		t.Fatalf("GetStatus(new-from-origin) failed: %v", err)
	}
	if st.HasUpstream {
		t.Errorf("new branch from origin/main unexpectedly has upstream: %+v", st)
	}
}
