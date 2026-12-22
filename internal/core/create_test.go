package core_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gutocarvalho1/git-worktui/internal/core"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

func TestBranchSlug(t *testing.T) {
	tests := []struct {
		branch string
		want   string
	}{
		{branch: "main", want: "main"},
		{branch: "feat/x", want: "feat-x"},
		{branch: "feat/nested/topic", want: "feat-nested-topic"},
		{branch: `a\b:c*d?e"f<g>h|i`, want: "a-b-c-d-e-f-g-h-i"},
		{branch: "has space\tand\nctrl\x00\x1f\x7f", want: "has-space-and-ctrl---"},
		{branch: "release/v1.2.0_rc+1", want: "release-v1.2.0_rc+1"},
	}

	for _, tc := range tests {
		if got := core.BranchSlug(tc.branch); got != tc.want {
			t.Errorf("BranchSlug(%q) = %q, want %q", tc.branch, got, tc.want)
		}
	}
}

func TestWorktreeHome(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)
	linked := tr.AddWorktree("linked-wt", "feat/linked")

	defaultHome := filepath.Join(filepath.Dir(tr.Root), filepath.Base(tr.Root)+".worktrees")

	// Default home from both main and linked worktrees.
	for _, dir := range []string{tr.Root, linked} {
		repo, err := core.DiscoverRepo(ctx, dir)
		if err != nil {
			t.Fatalf("DiscoverRepo(%s): %v", dir, err)
		}
		got, err := repo.WorktreeHome(ctx)
		if err != nil {
			t.Fatalf("WorktreeHome(%s): %v", dir, err)
		}
		if got != defaultHome {
			t.Errorf("WorktreeHome(%s) = %q, want %q", dir, got, defaultHome)
		}
	}

	// Relative worktui.dir resolves relative to the main worktree even when called from a linked worktree.
	tr.Git(tr.Root, "config", "worktui.dir", "../custom.worktrees")
	wantRel := filepath.Clean(filepath.Join(tr.Root, "../custom.worktrees"))
	for _, dir := range []string{tr.Root, linked} {
		repo, err := core.DiscoverRepo(ctx, dir)
		if err != nil {
			t.Fatalf("DiscoverRepo(%s): %v", dir, err)
		}
		got, err := repo.WorktreeHome(ctx)
		if err != nil {
			t.Fatalf("WorktreeHome(%s) with relative worktui.dir: %v", dir, err)
		}
		if got != wantRel {
			t.Errorf("WorktreeHome(%s) relative = %q, want %q", dir, got, wantRel)
		}
	}

	// Absolute worktui.dir is cleaned and returned directly.
	rawAbs := filepath.Join(tr.BaseDir, "nested", "..", "abs-wts")
	wantAbs := filepath.Join(tr.BaseDir, "abs-wts")
	tr.Git(tr.Root, "config", "worktui.dir", rawAbs)
	repo, err := core.DiscoverRepo(ctx, linked)
	if err != nil {
		t.Fatalf("DiscoverRepo(linked): %v", err)
	}
	gotAbs, err := repo.WorktreeHome(ctx)
	if err != nil {
		t.Fatalf("WorktreeHome absolute: %v", err)
	}
	if gotAbs != wantAbs {
		t.Errorf("WorktreeHome absolute = %q, want %q", gotAbs, wantAbs)
	}

	// Empty worktui.dir falls back to the default worktree home.
	tr.Git(tr.Root, "config", "worktui.dir", "")
	gotFallback, err := repo.WorktreeHome(ctx)
	if err != nil {
		t.Fatalf("WorktreeHome empty worktui.dir: %v", err)
	}
	if gotFallback != defaultHome {
		t.Errorf("WorktreeHome empty worktui.dir = %q, want %q", gotFallback, defaultHome)
	}
}

func TestResolveBaseBranch_PriorityAndFallback(t *testing.T) {
	ctx := context.Background()

	t.Run("explicit base beats worktui.base, origin/HEAD, main, master", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.Git(tr.Root, "branch", "master")
		tr.Git(tr.Root, "branch", "develop")
		tr.AddBareRemote("origin")
		tr.Git(tr.Root, "push", "origin", "main")
		tr.SetRemoteHead("origin", "main")
		tr.Git(tr.Root, "config", "worktui.base", "develop")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}
		got, err := repo.ResolveBaseBranch(ctx, "custom-ref")
		if err != nil {
			t.Fatalf("ResolveBaseBranch: %v", err)
		}
		if got != "custom-ref" {
			t.Errorf("ResolveBaseBranch = %q, want %q", got, "custom-ref")
		}
	})

	t.Run("worktui.base beats origin/HEAD, main, master", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.Git(tr.Root, "branch", "master")
		tr.Git(tr.Root, "branch", "develop")
		tr.AddBareRemote("origin")
		tr.Git(tr.Root, "push", "origin", "main")
		tr.SetRemoteHead("origin", "main")
		tr.Git(tr.Root, "config", "worktui.base", "develop")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}
		got, err := repo.ResolveBaseBranch(ctx, "")
		if err != nil {
			t.Fatalf("ResolveBaseBranch: %v", err)
		}
		if got != "develop" {
			t.Errorf("ResolveBaseBranch = %q, want %q", got, "develop")
		}
	})

	t.Run("refs/remotes/origin/HEAD beats local main and master", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.Git(tr.Root, "branch", "master")
		tr.AddBareRemote("origin")
		tr.PushRemoteOnlyBranch("trunk", "origin")
		tr.SetRemoteHead("origin", "trunk")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}
		got, err := repo.ResolveBaseBranch(ctx, "")
		if err != nil {
			t.Fatalf("ResolveBaseBranch: %v", err)
		}
		if got != "origin/trunk" {
			t.Errorf("ResolveBaseBranch = %q, want %q", got, "origin/trunk")
		}
	})

	t.Run("dangling origin/HEAD falls through to local main", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.Git(tr.Root, "branch", "master")
		tr.AddBareRemote("origin")
		tr.SetRemoteHead("origin", "missing-branch")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}
		got, err := repo.ResolveBaseBranch(ctx, "")
		if err != nil {
			t.Fatalf("ResolveBaseBranch: %v", err)
		}
		if got != "main" {
			t.Errorf("ResolveBaseBranch = %q, want %q", got, "main")
		}
	})

	t.Run("local main beats local master", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.Git(tr.Root, "branch", "master")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}
		got, err := repo.ResolveBaseBranch(ctx, "")
		if err != nil {
			t.Fatalf("ResolveBaseBranch: %v", err)
		}
		if got != "main" {
			t.Errorf("ResolveBaseBranch = %q, want %q", got, "main")
		}
	})

	t.Run("local master used when main is absent", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.Git(tr.Root, "branch", "-m", "main", "master")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}
		got, err := repo.ResolveBaseBranch(ctx, "")
		if err != nil {
			t.Fatalf("ResolveBaseBranch: %v", err)
		}
		if got != "master" {
			t.Errorf("ResolveBaseBranch = %q, want %q", got, "master")
		}
	})

	t.Run("returns clear error mentioning worktui.base when no base exists", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.Git(tr.Root, "branch", "-m", "main", "trunk")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}
		_, err = repo.ResolveBaseBranch(ctx, "")
		if err == nil {
			t.Fatal("expected error when no base branch can be determined, got nil")
		}
		if !errors.Is(err, core.ErrNoBaseBranch) {
			t.Errorf("error = %v, want errors.Is(err, core.ErrNoBaseBranch)", err)
		}
		if !strings.Contains(err.Error(), "worktui.base") {
			t.Errorf("error %q should tell the user to set worktui.base", err.Error())
		}
	})
}

func TestListBranches(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)
	tr.AddBareRemote("origin")
	tr.Git(tr.Root, "push", "-u", "origin", "main")
	tr.SetRemoteHead("origin", "main")
	tr.Git(tr.Root, "branch", "feat/local")
	tr.PushRemoteOnlyBranch("feat/remote", "origin")

	repo, err := core.DiscoverRepo(ctx, tr.Root)
	if err != nil {
		t.Fatalf("DiscoverRepo: %v", err)
	}

	got, err := repo.ListBranches(ctx)
	if err != nil {
		t.Fatalf("ListBranches: %v", err)
	}

	want := []core.Branch{
		{Name: "feat/local"},
		{Name: "main"},
		{Name: "feat/remote", Remote: "origin"},
		{Name: "main", Remote: "origin"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListBranches = %+v, want %+v", got, want)
	}
	if got[0].Ref() != "feat/local" || got[2].Ref() != "origin/feat/remote" {
		t.Errorf("unexpected Branch.Ref() values: %q, %q", got[0].Ref(), got[2].Ref())
	}
}

func TestCreateWorktree_NewBranchAndOverrides(t *testing.T) {
	ctx := context.Background()

	t.Run("default worktree home from main and linked worktree", func(t *testing.T) {
		tr := testrepo.New(t)
		mainSHA := tr.Git(tr.Root, "rev-parse", "main")

		// Create from main worktree.
		repoFromMain, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo(main): %v", err)
		}
		got1, err := repoFromMain.CreateWorktree(ctx, core.CreateOptions{Branch: "feat/one"})
		if err != nil {
			t.Fatalf("CreateWorktree(feat/one): %v", err)
		}
		want1 := filepath.Join(filepath.Dir(tr.Root), filepath.Base(tr.Root)+".worktrees", "feat-one")
		if got1 != want1 {
			t.Fatalf("path = %q, want %q", got1, want1)
		}
		if got := tr.Git(got1, "rev-parse", "--abbrev-ref", "HEAD"); got != "feat/one" {
			t.Errorf("branch = %q, want %q", got, "feat/one")
		}
		if got := tr.Git(got1, "rev-parse", "HEAD"); got != mainSHA {
			t.Errorf("HEAD = %s, want %s", got, mainSHA)
		}

		// Commit on feat/one, then create feat/two from inside feat/one; it must still branch from main, not feat/one!
		tr.CommitFile(got1, "one.txt", "1\n", "Commit on feat/one")

		repoFromLinked, err := core.DiscoverRepo(ctx, got1)
		if err != nil {
			t.Fatalf("DiscoverRepo(linked): %v", err)
		}
		got2, err := repoFromLinked.CreateWorktree(ctx, core.CreateOptions{Branch: "feat/two"})
		if err != nil {
			t.Fatalf("CreateWorktree(feat/two): %v", err)
		}
		want2 := filepath.Join(filepath.Dir(tr.Root), filepath.Base(tr.Root)+".worktrees", "feat-two")
		if got2 != want2 {
			t.Fatalf("path = %q, want %q", got2, want2)
		}
		if got := tr.Git(got2, "rev-parse", "HEAD"); got != mainSHA {
			t.Errorf("feat/two HEAD = %s, want main %s", got, mainSHA)
		}
	})

	t.Run("explicit --base starts new branch from that ref", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.Git(tr.Root, "checkout", "-b", "release")
		releaseSHA := tr.CommitFile(tr.Root, "rel.txt", "rel\n", "Release commit")
		tr.Git(tr.Root, "checkout", "main")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}
		wtPath, err := repo.CreateWorktree(ctx, core.CreateOptions{
			Branch: "hotfix/urgent",
			Base:   "release",
		})
		if err != nil {
			t.Fatalf("CreateWorktree: %v", err)
		}
		if got := tr.Git(wtPath, "rev-parse", "HEAD"); got != releaseSHA {
			t.Errorf("HEAD = %s, want release %s", got, releaseSHA)
		}
	})

	t.Run("worktui.dir override and --path override", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.Git(tr.Root, "config", "worktui.dir", "../custom-home")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}

		// Uses worktui.dir by default.
		wt1, err := repo.CreateWorktree(ctx, core.CreateOptions{Branch: "feat/home"})
		if err != nil {
			t.Fatalf("CreateWorktree(worktui.dir): %v", err)
		}
		want1 := filepath.Clean(filepath.Join(tr.Root, "../custom-home", "feat-home"))
		if wt1 != want1 {
			t.Errorf("wt1 = %q, want %q", wt1, want1)
		}

		// Explicit Path overrides worktui.dir.
		explicitPath := filepath.Join(tr.BaseDir, "somewhere-else", "my-wt")
		wt2, err := repo.CreateWorktree(ctx, core.CreateOptions{
			Branch: "feat/custom-path",
			Path:   explicitPath,
		})
		if err != nil {
			t.Fatalf("CreateWorktree(--path): %v", err)
		}
		if wt2 != explicitPath {
			t.Errorf("wt2 = %q, want %q", wt2, explicitPath)
		}
		if got := tr.Git(wt2, "rev-parse", "--abbrev-ref", "HEAD"); got != "feat/custom-path" {
			t.Errorf("branch = %q, want %q", got, "feat/custom-path")
		}
	})

	t.Run("new branch from refs/remotes/origin/HEAD does not auto-track origin/main", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.AddBareRemote("origin")
		tr.Git(tr.Root, "push", "-u", "origin", "main")
		tr.SetRemoteHead("origin", "main")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}
		wtPath, err := repo.CreateWorktree(ctx, core.CreateOptions{Branch: "feat/no-auto-track"})
		if err != nil {
			t.Fatalf("CreateWorktree: %v", err)
		}

		wt, err := repo.FindWorktree(ctx, wtPath, tr.Root)
		if err != nil {
			t.Fatalf("FindWorktree: %v", err)
		}
		ws := repo.WorktreeStatus(ctx, wt)
		if ws.Err != nil {
			t.Fatalf("WorktreeStatus: %v", ws.Err)
		}
		if ws.HasUpstream {
			t.Errorf("new branch from origin/main unexpectedly has upstream: %+v", ws)
		}
	})

	t.Run("symlinked worktui.dir returns canonical path matching ListWorktrees", func(t *testing.T) {
		tr := testrepo.New(t)
		realHome := filepath.Join(tr.BaseDir, "real-worktree-home")
		if err := os.MkdirAll(realHome, 0o755); err != nil {
			t.Fatalf("mkdir realHome: %v", err)
		}
		linkHome := filepath.Join(tr.BaseDir, "link-worktree-home")
		if err := os.Symlink(realHome, linkHome); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		tr.Git(tr.Root, "config", "worktui.dir", linkHome)

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}
		createdPath, err := repo.CreateWorktree(ctx, core.CreateOptions{Branch: "feat/symlink"})
		if err != nil {
			t.Fatalf("CreateWorktree: %v", err)
		}
		wantCanonical := filepath.Join(realHome, "feat-symlink")
		if createdPath != wantCanonical {
			t.Errorf("CreateWorktree returned %q, want canonical %q", createdPath, wantCanonical)
		}

		wts, err := repo.ListWorktrees(ctx)
		if err != nil {
			t.Fatalf("ListWorktrees: %v", err)
		}
		var found bool
		for _, wt := range wts {
			if wt.Branch == "feat/symlink" {
				found = true
				if wt.Path != createdPath {
					t.Errorf("ListWorktrees path = %q, CreateWorktree path = %q; want exact match", wt.Path, createdPath)
				}
			}
		}
		if !found {
			t.Fatalf("created worktree feat/symlink not found in ListWorktrees: %+v", wts)
		}
	})

	t.Run("fails with ErrNoBaseBranch when no base branch can be determined", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.Git(tr.Root, "branch", "-m", "main", "trunk")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}
		_, err = repo.CreateWorktree(ctx, core.CreateOptions{Branch: "feat/no-base"})
		if !errors.Is(err, core.ErrNoBaseBranch) {
			t.Fatalf("error = %v, want ErrNoBaseBranch", err)
		}
	})
}

func TestCreateWorktree_ExistingLocalBranch(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)

	tr.Git(tr.Root, "checkout", "-b", "feat/existing")
	existingSHA := tr.CommitFile(tr.Root, "existing.txt", "hello\n", "Existing branch commit")
	tr.Git(tr.Root, "checkout", "main")
	tr.CommitFile(tr.Root, "main2.txt", "newer\n", "Newer commit on main")

	repo, err := core.DiscoverRepo(ctx, tr.Root)
	if err != nil {
		t.Fatalf("DiscoverRepo: %v", err)
	}
	wtPath, err := repo.CreateWorktree(ctx, core.CreateOptions{Branch: "feat/existing"})
	if err != nil {
		t.Fatalf("CreateWorktree(existing): %v", err)
	}
	if got := tr.Git(wtPath, "rev-parse", "HEAD"); got != existingSHA {
		t.Errorf("HEAD = %s, want existing branch commit %s", got, existingSHA)
	}
	if got := tr.Git(wtPath, "rev-parse", "--abbrev-ref", "HEAD"); got != "feat/existing" {
		t.Errorf("branch = %q, want %q", got, "feat/existing")
	}
}

func TestCreateWorktree_RemoteOnlyBranch(t *testing.T) {
	ctx := context.Background()

	t.Run("unique remote creates tracking branch automatically", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.AddBareRemote("origin")
		tr.Git(tr.Root, "push", "-u", "origin", "main")
		remoteSHA := tr.PushRemoteOnlyBranch("feat/remote-unique", "origin")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}
		wtPath, err := repo.CreateWorktree(ctx, core.CreateOptions{Branch: "feat/remote-unique"})
		if err != nil {
			t.Fatalf("CreateWorktree(remote unique): %v", err)
		}
		if got := tr.Git(wtPath, "rev-parse", "HEAD"); got != remoteSHA {
			t.Errorf("HEAD = %s, want remote commit %s", got, remoteSHA)
		}
		if got := tr.Git(wtPath, "rev-parse", "--abbrev-ref", "HEAD"); got != "feat/remote-unique" {
			t.Errorf("branch = %q, want %q", got, "feat/remote-unique")
		}
		if got := tr.Git(wtPath, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); got != "origin/feat/remote-unique" {
			t.Errorf("upstream = %q, want %q", got, "origin/feat/remote-unique")
		}
	})

	t.Run("ambiguous branch on two remotes refuses without --base and works with --base", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.AddBareRemote("origin")
		tr.AddBareRemote("upstream")
		tr.Git(tr.Root, "push", "-u", "origin", "main")
		tr.Git(tr.Root, "push", "upstream", "main")

		// Push different commits for the same branch name to origin and upstream.
		tr.Git(tr.Root, "checkout", "-b", "feat/shared")
		tr.CommitFile(tr.Root, "origin.txt", "origin\n", "Origin commit")
		tr.Git(tr.Root, "push", "origin", "feat/shared")
		upstreamSHA := tr.CommitFile(tr.Root, "upstream.txt", "upstream\n", "Upstream commit")
		tr.Git(tr.Root, "push", "upstream", "feat/shared")
		tr.Git(tr.Root, "checkout", "main")
		tr.Git(tr.Root, "branch", "-D", "feat/shared")
		tr.Git(tr.Root, "fetch", "--all")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}

		// Ambiguous without --base returns AmbiguousBranchError (even if checkout.defaultRemote is set)
		// and leaves no directory behind.
		tr.Git(tr.Root, "config", "checkout.defaultRemote", "origin")
		_, err = repo.CreateWorktree(ctx, core.CreateOptions{Branch: "feat/shared"})
		var ambErr *core.AmbiguousBranchError
		if !errors.As(err, &ambErr) {
			t.Fatalf("error = %v, want *core.AmbiguousBranchError", err)
		}
		if ambErr.Branch != "feat/shared" {
			t.Errorf("AmbiguousBranchError.Branch = %q, want %q", ambErr.Branch, "feat/shared")
		}
		wantRemotes := []string{"origin/feat/shared", "upstream/feat/shared"}
		if !reflect.DeepEqual(ambErr.Remotes, wantRemotes) {
			t.Errorf("AmbiguousBranchError.Remotes = %v, want %v", ambErr.Remotes, wantRemotes)
		}
		if !strings.Contains(ambErr.Error(), "--base") {
			t.Errorf("error message %q should suggest --base", ambErr.Error())
		}
		expectedPath := filepath.Join(filepath.Dir(tr.Root), filepath.Base(tr.Root)+".worktrees", "feat-shared")
		if _, statErr := os.Lstat(expectedPath); !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("ambiguous error left target path %q behind", expectedPath)
		}

		// Explicit --base disambiguates to upstream/feat/shared and sets up tracking.
		wtUpstream, err := repo.CreateWorktree(ctx, core.CreateOptions{
			Branch: "feat/shared",
			Base:   "upstream/feat/shared",
		})
		if err != nil {
			t.Fatalf("CreateWorktree with --base upstream/feat/shared: %v", err)
		}
		if got := tr.Git(wtUpstream, "rev-parse", "HEAD"); got != upstreamSHA {
			t.Errorf("HEAD = %s, want upstream commit %s", got, upstreamSHA)
		}
		if got := tr.Git(wtUpstream, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); got != "upstream/feat/shared" {
			t.Errorf("upstream = %q, want %q", got, "upstream/feat/shared")
		}
	})
}

func TestCreateWorktree_PathCollisionAndExistingPath(t *testing.T) {
	ctx := context.Background()

	t.Run("slug collision feat/x then feat-x returns PathExistsError without adding suffix", func(t *testing.T) {
		tr := testrepo.New(t)
		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}

		firstPath, err := repo.CreateWorktree(ctx, core.CreateOptions{Branch: "feat/x"})
		if err != nil {
			t.Fatalf("CreateWorktree(feat/x): %v", err)
		}

		_, err = repo.CreateWorktree(ctx, core.CreateOptions{Branch: "feat-x"})
		var pathErr *core.PathExistsError
		if !errors.As(err, &pathErr) {
			t.Fatalf("error = %v, want *core.PathExistsError", err)
		}
		if pathErr.Path != firstPath {
			t.Errorf("PathExistsError.Path = %q, want %q", pathErr.Path, firstPath)
		}
		if !strings.Contains(pathErr.Error(), firstPath) || !strings.Contains(pathErr.Error(), "--path") {
			t.Errorf("error %q must name path %q and suggest --path", pathErr.Error(), firstPath)
		}

		// Verify no auto-suffixed directory was created in worktree home.
		home, err := repo.WorktreeHome(ctx)
		if err != nil {
			t.Fatalf("WorktreeHome: %v", err)
		}
		entries, err := os.ReadDir(home)
		if err != nil {
			t.Fatalf("ReadDir(%s): %v", home, err)
		}
		if len(entries) != 1 || entries[0].Name() != "feat-x" {
			t.Errorf("unexpected entries in worktree home: %v", entries)
		}
	})

	t.Run("pre-existing empty dir and pre-existing file return PathExistsError", func(t *testing.T) {
		tr := testrepo.New(t)
		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}

		emptyDir := filepath.Join(tr.BaseDir, "preexisting-empty")
		if err := os.MkdirAll(emptyDir, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		_, err = repo.CreateWorktree(ctx, core.CreateOptions{Branch: "feat/empty", Path: emptyDir})
		var pathErr *core.PathExistsError
		if !errors.As(err, &pathErr) || pathErr.Path != emptyDir {
			t.Fatalf("empty dir error = %v, want *core.PathExistsError{Path: %q}", err, emptyDir)
		}

		existingFile := filepath.Join(tr.BaseDir, "preexisting-file")
		if err := os.WriteFile(existingFile, []byte("occupied\n"), 0o644); err != nil {
			t.Fatalf("write file: %v", err)
		}
		_, err = repo.CreateWorktree(ctx, core.CreateOptions{Branch: "feat/file", Path: existingFile})
		pathErr = nil
		if !errors.As(err, &pathErr) || pathErr.Path != existingFile {
			t.Fatalf("file error = %v, want *core.PathExistsError{Path: %q}", err, existingFile)
		}
	})
}

func TestCreateWorktree_BranchAlreadyCheckedOut(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)
	linked := tr.AddWorktree("wt-feat", "feat/in-use")
	stale := tr.MakeStaleWorktree("wt-stale", "feat/stale")

	repo, err := core.DiscoverRepo(ctx, tr.Root)
	if err != nil {
		t.Fatalf("DiscoverRepo: %v", err)
	}

	tests := []struct {
		name     string
		branch   string
		wantPath string
	}{
		{name: "main worktree branch", branch: "main", wantPath: tr.Root},
		{name: "linked worktree branch", branch: "feat/in-use", wantPath: linked},
		{name: "stale worktree branch", branch: "feat/stale", wantPath: stale},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := repo.CreateWorktree(ctx, core.CreateOptions{Branch: tc.branch})
			var checkedOutErr *core.BranchCheckedOutError
			if !errors.As(err, &checkedOutErr) {
				t.Fatalf("error = %v, want *core.BranchCheckedOutError", err)
			}
			if checkedOutErr.Branch != tc.branch || checkedOutErr.WorktreePath != tc.wantPath {
				t.Errorf("got %+v, want {Branch:%q WorktreePath:%q}", checkedOutErr, tc.branch, tc.wantPath)
			}
			if !strings.Contains(checkedOutErr.Error(), tc.wantPath) {
				t.Errorf("error %q must name worktree path %q", checkedOutErr.Error(), tc.wantPath)
			}
		})
	}

	// Re-creating a branch whose slug already exists at the default path still reports BranchCheckedOutError.
	createdPath, err := repo.CreateWorktree(ctx, core.CreateOptions{Branch: "feat/recheck"})
	if err != nil {
		t.Fatalf("CreateWorktree(feat/recheck): %v", err)
	}
	_, err = repo.CreateWorktree(ctx, core.CreateOptions{Branch: "feat/recheck"})
	var checkedOutErr *core.BranchCheckedOutError
	if !errors.As(err, &checkedOutErr) || checkedOutErr.WorktreePath != createdPath {
		t.Fatalf("re-creating checked-out branch: error = %v, want BranchCheckedOutError naming %q", err, createdPath)
	}
}

func TestCreateErrorMessages_PreserveWindowsPaths(t *testing.T) {
	const winPath = `C:\Users\alice\repo.worktrees\feat-x`

	pathErr := (&core.PathExistsError{Path: winPath}).Error()
	if !strings.Contains(pathErr, winPath) || strings.Contains(pathErr, `\\`) {
		t.Errorf("PathExistsError.Error() = %q, want unescaped path %s", pathErr, winPath)
	}

	checkedOutErr := (&core.BranchCheckedOutError{Branch: "feat/x", WorktreePath: winPath}).Error()
	if !strings.Contains(checkedOutErr, winPath) || strings.Contains(checkedOutErr, `\\`) {
		t.Errorf("BranchCheckedOutError.Error() = %q, want unescaped path %s", checkedOutErr, winPath)
	}
}
