package core_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/gutocarvalho1/git-worktui/internal/core"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

func baseStatuses(t *testing.T, repo *core.Repo) map[string]core.WorktreeStatus {
	t.Helper()
	statuses, err := repo.ListWorktreeStatuses(context.Background())
	if err != nil {
		t.Fatalf("ListWorktreeStatuses: %v", err)
	}
	byName := make(map[string]core.WorktreeStatus, len(statuses))
	for _, ws := range statuses {
		if ws.Err != nil {
			t.Fatalf("%s: %v", ws.Path, ws.Err)
		}
		byName[filepath.Base(ws.Path)] = ws
	}
	return byName
}

func discover(t *testing.T, tr *testrepo.Repo) *core.Repo {
	t.Helper()
	repo, err := core.DiscoverRepo(context.Background(), tr.Root)
	if err != nil {
		t.Fatalf("DiscoverRepo: %v", err)
	}
	return repo
}

func TestListWorktreeStatusesBase(t *testing.T) {
	tr := testrepo.New(t)
	open := tr.AddWorktree("open", "open")
	tr.CommitFile(open, "open.txt", "a\n", "Open work")
	landed := tr.AddWorktree("landed", "landed")
	tr.CommitFile(landed, "landed.txt", "a\n", "Landed work")
	tr.Git(tr.Root, "merge", "--squash", "landed")
	tr.Git(tr.Root, "commit", "-m", "Squash landed")
	tr.AddWorktree("empty", "empty")
	detached := tr.AddDetachedWorktree("detached")
	tr.CommitFile(detached, "detached.txt", "a\n", "Detached work")
	tr.AddDetachedWorktree("detached-at-base")
	tr.MakeStaleWorktree("stale", "stale")
	missing := tr.AddWorktree("missing", "missing")
	tr.LockWorktree(missing, "")
	if err := os.RemoveAll(missing); err != nil {
		t.Fatal(err)
	}
	orphan := tr.AddDetachedWorktree("unborn")
	tr.Git(orphan, "checkout", "--orphan", "unborn")

	got := baseStatuses(t, discover(t, tr))

	want := map[string]core.BaseStatus{
		"repo":             {},
		"open":             {Name: "main", Ahead: 1, Behind: 1},
		"landed":           {Name: "main", Ahead: 1, Behind: 1, Landed: true},
		"empty":            {Name: "main", Empty: true},
		"detached":         {Name: "main", Ahead: 1},
		"detached-at-base": {Name: "main"},
		"stale":            {},
		"missing":          {Name: "main", Empty: true},
		"unborn":           {},
	}
	for name, base := range want {
		if got[name].Base != base {
			t.Errorf("%s: Base = %+v, want %+v", name, got[name].Base, base)
		}
	}
}

func TestListWorktreeStatusesRemoteBase(t *testing.T) {
	tr := testrepo.New(t)
	useOrigin(tr)

	got := baseStatuses(t, discover(t, tr))

	// The local counterpart of origin/main is the base branch itself.
	if base := got["repo"].Base; base != (core.BaseStatus{}) {
		t.Errorf("Base = %+v, want none", base)
	}
}

func TestListWorktreeStatusesRepeatsMergeCheckOnlyWhenCommitsMove(t *testing.T) {
	tr, wt := newLandedRepo(t)
	tr.CommitFile(wt, "g.txt", "g\n", "Add g")
	checks := core.CountMergeChecks(t)
	repo := discover(t, tr)

	refresh := func(step string, want int32) {
		t.Helper()
		baseStatuses(t, repo)
		if got := checks.Load(); got != want {
			t.Errorf("%s: merge checks = %d, want %d", step, got, want)
		}
	}
	refresh("first", 1)
	refresh("nothing moved", 1)
	tr.CommitFile(tr.Root, "other.txt", "x\n", "Unrelated")
	refresh("base moved", 2)
	tr.CommitFile(wt, "h.txt", "h\n", "Add h")
	refresh("branch moved", 3)

	// Deleting a branch must not rely on what the list remembered.
	if _, err := repo.BranchState(context.Background(), branch); err != nil {
		t.Fatalf("BranchState: %v", err)
	}
	if got := checks.Load(); got != 4 {
		t.Errorf("BranchState: merge checks = %d, want 4", got)
	}
}
