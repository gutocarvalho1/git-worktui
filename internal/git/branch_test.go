package git_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gutocarvalho1/git-worktui/internal/git"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

func TestConfigGetAndConfigGetPath(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)

	// Unset key returns ok=false with nil error.
	if val, ok, err := git.ConfigGet(ctx, tr.Root, "worktui.base"); err != nil || ok || val != "" {
		t.Fatalf("ConfigGet unset = (%q, %v, %v), want (\"\", false, nil)", val, ok, err)
	}
	if val, ok, err := git.ConfigGetPath(ctx, tr.Root, "worktui.dir"); err != nil || ok || val != "" {
		t.Fatalf("ConfigGetPath unset = (%q, %v, %v), want (\"\", false, nil)", val, ok, err)
	}

	// Set worktui.base and read it back.
	tr.Git(tr.Root, "config", "worktui.base", "develop")
	val, ok, err := git.ConfigGet(ctx, tr.Root, "worktui.base")
	if err != nil || !ok || val != "develop" {
		t.Fatalf("ConfigGet worktui.base = (%q, %v, %v), want (\"develop\", true, nil)", val, ok, err)
	}

	// Relative worktui.dir remains relative and normalized.
	tr.Git(tr.Root, "config", "worktui.dir", "../custom-wts")
	relDir, ok, err := git.ConfigGetPath(ctx, tr.Root, "worktui.dir")
	if err != nil || !ok || relDir != filepath.Clean(filepath.FromSlash("../custom-wts")) {
		t.Fatalf("ConfigGetPath relative = (%q, %v, %v), want (%q, true, nil)", relDir, ok, err, filepath.Clean(filepath.FromSlash("../custom-wts")))
	}

	// Absolute worktui.dir is preserved and cleaned.
	absTarget := filepath.Join(tr.BaseDir, "abs-wts")
	tr.Git(tr.Root, "config", "worktui.dir", absTarget)
	gotAbs, ok, err := git.ConfigGetPath(ctx, tr.Root, "worktui.dir")
	if err != nil || !ok || gotAbs != absTarget {
		t.Fatalf("ConfigGetPath absolute = (%q, %v, %v), want (%q, true, nil)", gotAbs, ok, err, absTarget)
	}
}

func TestBranchQueries_RealRepo(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)

	tr.AddBareRemote("origin")
	tr.AddBareRemote("upstream")
	tr.Git(tr.Root, "push", "-u", "origin", "main")
	tr.Git(tr.Root, "push", "upstream", "main")
	tr.SetRemoteHead("origin", "main")

	tr.Git(tr.Root, "branch", "feat/local")
	tr.PushRemoteOnlyBranch("feat/origin-only", "origin")
	tr.PushRemoteOnlyBranch("feat/shared", "origin", "upstream")

	// LocalBranchExists
	exists, err := git.LocalBranchExists(ctx, tr.Root, "feat/local")
	if err != nil || !exists {
		t.Fatalf("LocalBranchExists(feat/local) = (%v, %v), want (true, nil)", exists, err)
	}
	exists, err = git.LocalBranchExists(ctx, tr.Root, "feat/origin-only")
	if err != nil || exists {
		t.Fatalf("LocalBranchExists(feat/origin-only) = (%v, %v), want (false, nil)", exists, err)
	}

	// SymbolicRefShort
	headRef, ok, err := git.SymbolicRefShort(ctx, tr.Root, "refs/remotes/origin/HEAD")
	if err != nil || !ok || headRef != "origin/main" {
		t.Fatalf("SymbolicRefShort(origin/HEAD) = (%q, %v, %v), want (\"origin/main\", true, nil)", headRef, ok, err)
	}
	if ref, ok, err := git.SymbolicRefShort(ctx, tr.Root, "refs/remotes/upstream/HEAD"); err != nil || ok || ref != "" {
		t.Fatalf("SymbolicRefShort(upstream/HEAD) = (%q, %v, %v), want (\"\", false, nil)", ref, ok, err)
	}

	// RefResolvesToCommit
	resolves, err := git.RefResolvesToCommit(ctx, tr.Root, "origin/main")
	if err != nil || !resolves {
		t.Fatalf("RefResolvesToCommit(origin/main) = (%v, %v), want (true, nil)", resolves, err)
	}
	resolves, err = git.RefResolvesToCommit(ctx, tr.Root, "origin/does-not-exist")
	if err != nil || resolves {
		t.Fatalf("RefResolvesToCommit(nonexistent) = (%v, %v), want (false, nil)", resolves, err)
	}

	// FindRemoteBranches: unique, ambiguous, missing
	unique, err := git.FindRemoteBranches(ctx, tr.Root, "feat/origin-only")
	if err != nil {
		t.Fatalf("FindRemoteBranches(unique) error: %v", err)
	}
	wantUnique := []git.BranchRef{
		{Name: "feat/origin-only", Remote: "origin", FullRef: "refs/remotes/origin/feat/origin-only"},
	}
	if !reflect.DeepEqual(unique, wantUnique) {
		t.Fatalf("FindRemoteBranches(unique) = %+v, want %+v", unique, wantUnique)
	}

	ambiguous, err := git.FindRemoteBranches(ctx, tr.Root, "feat/shared")
	if err != nil {
		t.Fatalf("FindRemoteBranches(ambiguous) error: %v", err)
	}
	wantAmbiguous := []git.BranchRef{
		{Name: "feat/shared", Remote: "origin", FullRef: "refs/remotes/origin/feat/shared"},
		{Name: "feat/shared", Remote: "upstream", FullRef: "refs/remotes/upstream/feat/shared"},
	}
	if !reflect.DeepEqual(ambiguous, wantAmbiguous) {
		t.Fatalf("FindRemoteBranches(ambiguous) = %+v, want %+v", ambiguous, wantAmbiguous)
	}

	none, err := git.FindRemoteBranches(ctx, tr.Root, "brand-new")
	if err != nil || len(none) != 0 {
		t.Fatalf("FindRemoteBranches(brand-new) = (%+v, %v), want empty", none, err)
	}

	// ListBranches returns sorted local branches and non-symbolic remote branches (no origin/HEAD).
	local, remote, err := git.ListBranches(ctx, tr.Root)
	if err != nil {
		t.Fatalf("ListBranches error: %v", err)
	}
	wantLocal := []string{"feat/local", "main"}
	if !reflect.DeepEqual(local, wantLocal) {
		t.Fatalf("ListBranches local = %v, want %v", local, wantLocal)
	}
	wantRemote := []git.BranchRef{
		{Name: "feat/origin-only", Remote: "origin", FullRef: "refs/remotes/origin/feat/origin-only"},
		{Name: "feat/shared", Remote: "origin", FullRef: "refs/remotes/origin/feat/shared"},
		{Name: "main", Remote: "origin", FullRef: "refs/remotes/origin/main"},
		{Name: "feat/shared", Remote: "upstream", FullRef: "refs/remotes/upstream/feat/shared"},
		{Name: "main", Remote: "upstream", FullRef: "refs/remotes/upstream/main"},
	}
	if !reflect.DeepEqual(remote, wantRemote) {
		t.Fatalf("ListBranches remote = %+v, want %+v", remote, wantRemote)
	}
}
