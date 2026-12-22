package core_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gutocarvalho1/git-worktui/internal/core"
	"github.com/gutocarvalho1/git-worktui/internal/git"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

func writeCoreRemoveFile(t *testing.T, dir, relPath, content string) {
	t.Helper()
	full := filepath.Join(dir, relPath)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}

func TestFindWorktree(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)
	linked := tr.AddWorktree("wt-lookup", "feat/lookup")
	detached := tr.AddDetachedWorktree("wt-detached")
	stale := tr.MakeStaleWorktree("wt-stale", "feat/stale")

	subDir := filepath.Join(tr.Root, "nested", "dir")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir subdir: %v", err)
	}
	linkedSub := filepath.Join(linked, "sub")
	if err := os.MkdirAll(linkedSub, 0o755); err != nil {
		t.Fatalf("mkdir linked subdir: %v", err)
	}

	repo, err := core.DiscoverRepo(ctx, tr.Root)
	if err != nil {
		t.Fatalf("DiscoverRepo: %v", err)
	}

	tests := []struct {
		name     string
		target   string
		wd       string
		wantPath string
	}{
		{name: "by branch name (linked)", target: "feat/lookup", wd: tr.Root, wantPath: linked},
		{name: "by branch name (main)", target: "main", wd: tr.Root, wantPath: tr.Root},
		{name: "by absolute path (linked)", target: linked, wd: tr.Root, wantPath: linked},
		{name: "by absolute path (detached)", target: detached, wd: tr.Root, wantPath: detached},
		{name: "by relative path from root", target: "../wt-lookup", wd: tr.Root, wantPath: linked},
		{name: "by relative path from nested subdir", target: "../../../wt-lookup", wd: subDir, wantPath: linked},
		{name: "by dot from inside linked worktree", target: ".", wd: linked, wantPath: linked},
		{name: "by stale branch", target: "feat/stale", wd: tr.Root, wantPath: stale},
		{name: "by stale relative path", target: "../wt-stale", wd: tr.Root, wantPath: stale},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			wt, err := repo.FindWorktree(ctx, tc.target, tc.wd)
			if err != nil {
				t.Fatalf("FindWorktree(%q, %q): %v", tc.target, tc.wd, err)
			}
			if wt.Path != tc.wantPath {
				t.Errorf("Path = %q, want %q", wt.Path, tc.wantPath)
			}
		})
	}

	t.Run("matches symlinked worktree path", func(t *testing.T) {
		linkPath := filepath.Join(tr.BaseDir, "wt-link")
		if err := os.Symlink(linked, linkPath); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		wt, err := repo.FindWorktree(ctx, linkPath, tr.Root)
		if err != nil {
			t.Fatalf("FindWorktree(symlink): %v", err)
		}
		if wt.Path != linked {
			t.Errorf("Path = %q, want %q", wt.Path, linked)
		}
	})

	t.Run("returns ErrWorktreeNotFound for missing, empty, or subdirectory target", func(t *testing.T) {
		for _, target := range []string{"", "   ", "no-such-branch", filepath.Join(tr.BaseDir, "nope"), linkedSub} {
			_, err := repo.FindWorktree(ctx, target, tr.Root)
			if !errors.Is(err, core.ErrWorktreeNotFound) {
				t.Errorf("FindWorktree(%q) error = %v, want ErrWorktreeNotFound", target, err)
			}
		}
	})
}

func TestInspectRemove(t *testing.T) {
	ctx := context.Background()

	t.Run("clean merged, dirty unpushed unmerged, merged pushed, main and locked flags", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.AddBareRemote("origin")
		tr.Git(tr.Root, "push", "-u", "origin", "main")

		// Clean branch at main (no upstream, merged into main).
		cleanPath := tr.AddWorktree("wt-clean", "feat/clean")

		// Dirty branch with upstream, 2 unpushed commits, and unmerged into main.
		dirtyPath := tr.AddWorktree("wt-dirty", "feat/dirty")
		tr.Git(dirtyPath, "push", "-u", "origin", "feat/dirty")
		tr.CommitFile(dirtyPath, "one.txt", "1\n", "Unpushed 1")
		tr.CommitFile(dirtyPath, "two.txt", "2\n", "Unpushed 2")
		writeCoreRemoveFile(t, dirtyPath, "staged.txt", "s\n")
		tr.Git(dirtyPath, "add", "staged.txt")
		writeCoreRemoveFile(t, dirtyPath, "one.txt", "1 modified\n")
		writeCoreRemoveFile(t, dirtyPath, "u1.txt", "u1\n")
		writeCoreRemoveFile(t, dirtyPath, "u2.txt", "u2\n")

		// Locked worktree.
		lockedPath := tr.AddWorktree("wt-locked", "feat/locked")
		tr.LockWorktree(lockedPath, "on external drive")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}

		// Clean merged worktree.
		wtClean, err := repo.FindWorktree(ctx, cleanPath, tr.Root)
		if err != nil {
			t.Fatalf("FindWorktree(clean): %v", err)
		}
		info, err := repo.InspectRemove(ctx, wtClean)
		if err != nil {
			t.Fatalf("InspectRemove(clean): %v", err)
		}
		if info.Dirty() || info.Staged != 0 || info.Unstaged != 0 || info.Untracked != 0 {
			t.Errorf("clean info dirty state = %+v, want clean", info)
		}
		if info.HasUpstream || info.Unpushed != 0 {
			t.Errorf("clean upstream = (%v, %d), want (false, 0)", info.HasUpstream, info.Unpushed)
		}
		if !info.HasBaseBranch || info.BaseBranch != "main" || !info.MergedIntoBase {
			t.Errorf("clean base = (has=%v, branch=%q, merged=%v), want (true, main, true)", info.HasBaseBranch, info.BaseBranch, info.MergedIntoBase)
		}

		// Dirty unpushed unmerged worktree.
		wtDirty, err := repo.FindWorktree(ctx, dirtyPath, tr.Root)
		if err != nil {
			t.Fatalf("FindWorktree(dirty): %v", err)
		}
		info, err = repo.InspectRemove(ctx, wtDirty)
		if err != nil {
			t.Fatalf("InspectRemove(dirty): %v", err)
		}
		if !info.Dirty() || info.Staged != 1 || info.Unstaged != 1 || info.Untracked != 2 {
			t.Errorf("dirty counts = (+%d ~%d ?%d), want (+1 ~1 ?2)", info.Staged, info.Unstaged, info.Untracked)
		}
		if !info.HasUpstream || info.Unpushed != 2 {
			t.Errorf("dirty upstream = (has=%v, unpushed=%d), want (true, 2)", info.HasUpstream, info.Unpushed)
		}
		if !info.HasBaseBranch || info.BaseBranch != "main" || info.MergedIntoBase {
			t.Errorf("dirty base = (has=%v, branch=%q, merged=%v), want (true, main, false)", info.HasBaseBranch, info.BaseBranch, info.MergedIntoBase)
		}

		// Push and merge feat/dirty into main -> Unpushed becomes 0, MergedIntoBase becomes true.
		tr.Git(dirtyPath, "push", "origin", "feat/dirty")
		tr.Git(tr.Root, "merge", "--no-ff", "-m", "Merge feat/dirty", "feat/dirty")
		info, err = repo.InspectRemove(ctx, wtDirty)
		if err != nil {
			t.Fatalf("InspectRemove(after merge+push): %v", err)
		}
		if !info.HasUpstream || info.Unpushed != 0 {
			t.Errorf("after push upstream = (has=%v, unpushed=%d), want (true, 0)", info.HasUpstream, info.Unpushed)
		}
		if !info.HasBaseBranch || !info.MergedIntoBase {
			t.Errorf("after merge base = (has=%v, merged=%v), want (true, true)", info.HasBaseBranch, info.MergedIntoBase)
		}

		// Main and locked worktree metadata preserved.
		wtMain, err := repo.FindWorktree(ctx, tr.Root, tr.Root)
		if err != nil {
			t.Fatalf("FindWorktree(main): %v", err)
		}
		mainInfo, err := repo.InspectRemove(ctx, wtMain)
		if err != nil {
			t.Fatalf("InspectRemove(main): %v", err)
		}
		if !mainInfo.Worktree.Main {
			t.Errorf("mainInfo.Worktree.Main = false, want true")
		}

		wtLocked, err := repo.FindWorktree(ctx, lockedPath, tr.Root)
		if err != nil {
			t.Fatalf("FindWorktree(locked): %v", err)
		}
		lockedInfo, err := repo.InspectRemove(ctx, wtLocked)
		if err != nil {
			t.Fatalf("InspectRemove(locked): %v", err)
		}
		if !lockedInfo.Worktree.Locked || lockedInfo.Worktree.LockedReason != "on external drive" {
			t.Errorf("lockedInfo = (locked=%v, reason=%q), want (true, %q)", lockedInfo.Worktree.Locked, lockedInfo.Worktree.LockedReason, "on external drive")
		}
	})

	t.Run("respects worktui.base config for MergedIntoBase", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.Git(tr.Root, "checkout", "-b", "develop")
		tr.CommitFile(tr.Root, "dev.txt", "dev\n", "Develop commit")
		tr.Git(tr.Root, "config", "worktui.base", "develop")

		wtPath := tr.AddWorktree("wt-dev-child", "feat/on-dev")
		tr.Git(tr.Root, "checkout", "main")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}
		wt, err := repo.FindWorktree(ctx, wtPath, tr.Root)
		if err != nil {
			t.Fatalf("FindWorktree: %v", err)
		}
		info, err := repo.InspectRemove(ctx, wt)
		if err != nil {
			t.Fatalf("InspectRemove: %v", err)
		}
		if !info.HasBaseBranch || info.BaseBranch != "develop" || !info.MergedIntoBase {
			t.Errorf("base = (has=%v, branch=%q, merged=%v), want (true, develop, true)", info.HasBaseBranch, info.BaseBranch, info.MergedIntoBase)
		}
	})

	t.Run("detached, no base branch, and unborn HEAD do not fail", func(t *testing.T) {
		// Detached HEAD worktree.
		tr := testrepo.New(t)
		detachedPath := tr.AddDetachedWorktree("wt-detached")
		writeCoreRemoveFile(t, detachedPath, "extra.txt", "x\n")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}
		wtDet, err := repo.FindWorktree(ctx, detachedPath, tr.Root)
		if err != nil {
			t.Fatalf("FindWorktree(detached): %v", err)
		}
		info, err := repo.InspectRemove(ctx, wtDet)
		if err != nil {
			t.Fatalf("InspectRemove(detached): %v", err)
		}
		if !info.Worktree.Detached || info.Untracked != 1 || info.HasBaseBranch || info.MergedIntoBase {
			t.Errorf("detached info = %+v, want detached=true untracked=1 hasBase=false merged=false", info)
		}

		// No resolvable base branch.
		trNoBase := testrepo.New(t)
		trNoBase.Git(trNoBase.Root, "branch", "-m", "main", "trunk")
		wtPath := trNoBase.AddWorktree("wt-topic", "feat/topic")
		repoNoBase, err := core.DiscoverRepo(ctx, trNoBase.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo(no-base): %v", err)
		}
		wtTopic, err := repoNoBase.FindWorktree(ctx, wtPath, trNoBase.Root)
		if err != nil {
			t.Fatalf("FindWorktree(topic): %v", err)
		}
		info, err = repoNoBase.InspectRemove(ctx, wtTopic)
		if err != nil {
			t.Fatalf("InspectRemove(no-base): %v", err)
		}
		if info.HasBaseBranch || info.MergedIntoBase || info.BaseBranch != "" {
			t.Errorf("no-base info = (has=%v, branch=%q, merged=%v), want (false, \"\", false)", info.HasBaseBranch, info.BaseBranch, info.MergedIntoBase)
		}

		// Unborn HEAD repository.
		empty := testrepo.NewEmpty(t)
		writeCoreRemoveFile(t, empty.Root, "draft.txt", "draft\n")
		emptyRepo, err := core.DiscoverRepo(ctx, empty.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo(empty): %v", err)
		}
		wts, err := emptyRepo.ListWorktrees(ctx)
		if err != nil || len(wts) != 1 {
			t.Fatalf("ListWorktrees(empty) = (%v, %v), want 1 worktree", wts, err)
		}
		info, err = emptyRepo.InspectRemove(ctx, wts[0])
		if err != nil {
			t.Fatalf("InspectRemove(unborn): %v", err)
		}
		if info.Untracked != 1 || info.HasBaseBranch || info.MergedIntoBase {
			t.Errorf("unborn info = %+v, want untracked=1 hasBase=false merged=false", info)
		}
	})
}

func TestRemoveWorktree_SafetyGuards(t *testing.T) {
	ctx := context.Background()

	t.Run("refuses main worktree with and without force", func(t *testing.T) {
		tr := testrepo.New(t)
		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}

		for _, force := range []bool{false, true} {
			for _, target := range []string{"main", tr.Root, "."} {
				res, err := repo.RemoveWorktree(ctx, core.RemoveOptions{
					Target:  target,
					WorkDir: tr.Root,
					Force:   force,
				})
				if !errors.Is(err, core.ErrMainWorktree) {
					t.Fatalf("RemoveWorktree(target=%q, force=%v) error = %v, want ErrMainWorktree", target, force, err)
				}
				if res.WorktreeRemoved || res.BranchDeleted {
					t.Errorf("unexpected result on refused main remove: %+v", res)
				}
			}
		}
		if _, err := os.Stat(tr.Root); err != nil {
			t.Errorf("main worktree should still exist: %v", err)
		}
	})

	t.Run("refuses locked worktree with and without force and tells user to unlock", func(t *testing.T) {
		tr := testrepo.New(t)
		locked := tr.AddWorktree("wt-locked", "feat/locked")
		tr.LockWorktree(locked, "portable drive")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}

		for _, force := range []bool{false, true} {
			res, err := repo.RemoveWorktree(ctx, core.RemoveOptions{
				Target: "feat/locked",
				Force:  force,
			})
			var lockErr *core.WorktreeLockedError
			if !errors.As(err, &lockErr) {
				t.Fatalf("RemoveWorktree(locked, force=%v) error = %v, want *core.WorktreeLockedError", force, err)
			}
			if lockErr.Path != locked || lockErr.Reason != "portable drive" {
				t.Errorf("WorktreeLockedError = %+v, want Path=%q Reason=%q", lockErr, locked, "portable drive")
			}
			if !strings.Contains(lockErr.Error(), "git worktree unlock") {
				t.Errorf("error %q must say to run 'git worktree unlock'", lockErr.Error())
			}
			if res.WorktreeRemoved || res.BranchDeleted {
				t.Errorf("unexpected result on refused locked remove: %+v", res)
			}
		}
		if _, err := os.Stat(locked); err != nil {
			t.Errorf("locked worktree should still exist: %v", err)
		}
	})

	t.Run("refuses dirty worktree for staged, unstaged, and untracked changes unless force is set", func(t *testing.T) {
		cases := []struct {
			name          string
			makeDirty     func(t *testing.T, tr *testrepo.Repo, wtPath string)
			wantStaged    int
			wantUnstaged  int
			wantUntracked int
		}{
			{
				name: "staged change",
				makeDirty: func(t *testing.T, tr *testrepo.Repo, wtPath string) {
					writeCoreRemoveFile(t, wtPath, "staged.txt", "s\n")
					tr.Git(wtPath, "add", "staged.txt")
				},
				wantStaged: 1,
			},
			{
				name: "unstaged modification",
				makeDirty: func(t *testing.T, tr *testrepo.Repo, wtPath string) {
					writeCoreRemoveFile(t, wtPath, "README.md", "modified\n")
				},
				wantUnstaged: 1,
			},
			{
				name: "untracked file",
				makeDirty: func(t *testing.T, tr *testrepo.Repo, wtPath string) {
					writeCoreRemoveFile(t, wtPath, "untracked.txt", "u\n")
				},
				wantUntracked: 1,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				tr := testrepo.New(t)
				wtPath := tr.AddWorktree("wt-dirty", "feat/dirty")
				tc.makeDirty(t, tr, wtPath)

				repo, err := core.DiscoverRepo(ctx, tr.Root)
				if err != nil {
					t.Fatalf("DiscoverRepo: %v", err)
				}

				res, err := repo.RemoveWorktree(ctx, core.RemoveOptions{Target: "feat/dirty"})
				var dirtyErr *core.WorktreeDirtyError
				if !errors.As(err, &dirtyErr) {
					t.Fatalf("RemoveWorktree(dirty) error = %v, want *core.WorktreeDirtyError", err)
				}
				if dirtyErr.Path != wtPath || dirtyErr.Staged != tc.wantStaged || dirtyErr.Unstaged != tc.wantUnstaged || dirtyErr.Untracked != tc.wantUntracked {
					t.Errorf("WorktreeDirtyError = %+v, want Path=%q (+%d ~%d ?%d)", dirtyErr, wtPath, tc.wantStaged, tc.wantUnstaged, tc.wantUntracked)
				}
				if !strings.Contains(dirtyErr.Error(), "--force") {
					t.Errorf("error %q must suggest --force", dirtyErr.Error())
				}
				if res.WorktreeRemoved {
					t.Errorf("WorktreeRemoved = true on refused dirty remove")
				}
				if _, statErr := os.Stat(wtPath); statErr != nil {
					t.Errorf("dirty worktree should still exist after refusal: %v", statErr)
				}

				// With Force: true, removal succeeds.
				res, err = repo.RemoveWorktree(ctx, core.RemoveOptions{Target: "feat/dirty", Force: true})
				if err != nil {
					t.Fatalf("RemoveWorktree(dirty, Force: true): %v", err)
				}
				if !res.WorktreeRemoved || res.BranchDeleted {
					t.Errorf("result = %+v, want WorktreeRemoved=true BranchDeleted=false", res)
				}
				if _, statErr := os.Stat(wtPath); !errors.Is(statErr, os.ErrNotExist) {
					t.Errorf("dirty worktree %q still exists after force remove: %v", wtPath, statErr)
				}
			})
		}
	})
}

func TestRemoveWorktree_TargetsAndDeleteBranch(t *testing.T) {
	ctx := context.Background()

	t.Run("removes clean worktree by branch, relative path, and from inside the removed worktree leaving branch intact", func(t *testing.T) {
		tr := testrepo.New(t)
		wtByBranch := tr.AddWorktree("wt-branch", "feat/by-branch")
		wtByPath := tr.AddWorktree("wt-path", "feat/by-path")
		wtSelf := tr.AddWorktree("wt-self", "feat/self")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}

		// By branch name.
		res, err := repo.RemoveWorktree(ctx, core.RemoveOptions{Target: "feat/by-branch"})
		if err != nil {
			t.Fatalf("RemoveWorktree(by branch): %v", err)
		}
		if !res.WorktreeRemoved || res.BranchDeleted || res.Worktree.Path != wtByBranch {
			t.Errorf("unexpected result: %+v", res)
		}
		if _, err := os.Stat(wtByBranch); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("worktree %q still exists", wtByBranch)
		}
		if exists, err := git.LocalBranchExists(ctx, tr.Root, "feat/by-branch"); err != nil || !exists {
			t.Errorf("branch feat/by-branch should remain without --delete-branch (exists=%v, err=%v)", exists, err)
		}

		// By relative path.
		res, err = repo.RemoveWorktree(ctx, core.RemoveOptions{Target: "../wt-path", WorkDir: tr.Root})
		if err != nil {
			t.Fatalf("RemoveWorktree(relative path): %v", err)
		}
		if !res.WorktreeRemoved || res.Worktree.Path != wtByPath {
			t.Errorf("unexpected result: %+v", res)
		}
		if _, err := os.Stat(wtByPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("worktree %q still exists", wtByPath)
		}

		// From inside the worktree being removed.
		repoFromSelf, err := core.DiscoverRepo(ctx, wtSelf)
		if err != nil {
			t.Fatalf("DiscoverRepo(self): %v", err)
		}
		res, err = repoFromSelf.RemoveWorktree(ctx, core.RemoveOptions{Target: ".", WorkDir: wtSelf, DeleteBranch: true})
		if err != nil {
			t.Fatalf("RemoveWorktree(self): %v", err)
		}
		if !res.WorktreeRemoved || !res.BranchDeleted {
			t.Errorf("self remove result = %+v, want WorktreeRemoved=true BranchDeleted=true", res)
		}
		if _, err := os.Stat(wtSelf); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("self worktree %q still exists", wtSelf)
		}
		if exists, err := git.LocalBranchExists(ctx, tr.Root, "feat/self"); err != nil || exists {
			t.Errorf("branch feat/self should be deleted (exists=%v, err=%v)", exists, err)
		}
	})

	t.Run("delete-branch deletes a merged branch after removing the worktree", func(t *testing.T) {
		tr := testrepo.New(t)
		wtPath := tr.AddWorktree("wt-merged", "feat/merged")
		tr.CommitFile(wtPath, "merged.txt", "merged\n", "Merged feature")
		tr.Git(tr.Root, "merge", "--no-ff", "-m", "Merge feat/merged", "feat/merged")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}

		res, err := repo.RemoveWorktree(ctx, core.RemoveOptions{
			Target:       "feat/merged",
			DeleteBranch: true,
		})
		if err != nil {
			t.Fatalf("RemoveWorktree(merged, DeleteBranch: true): %v", err)
		}
		if !res.WorktreeRemoved || !res.BranchDeleted {
			t.Errorf("result = %+v, want WorktreeRemoved=true BranchDeleted=true", res)
		}
		if _, err := os.Stat(wtPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("worktree %q still exists", wtPath)
		}
		if exists, err := git.LocalBranchExists(ctx, tr.Root, "feat/merged"); err != nil || exists {
			t.Errorf("merged branch should be deleted (exists=%v, err=%v)", exists, err)
		}
	})

	t.Run("delete-branch from another linked worktree deletes branch merged into main", func(t *testing.T) {
		tr := testrepo.New(t)
		wtB := tr.AddWorktree("wt-b", "feat/b")
		tr.CommitFile(wtB, "b.txt", "b\n", "Unmerged work on B")

		wtA := tr.AddWorktree("wt-a", "feat/a")
		tr.CommitFile(wtA, "a.txt", "a\n", "Feature A")
		tr.Git(tr.Root, "merge", "--no-ff", "-m", "Merge feat/a", "feat/a")

		repoFromB, err := core.DiscoverRepo(ctx, wtB)
		if err != nil {
			t.Fatalf("DiscoverRepo(wtB): %v", err)
		}

		res, err := repoFromB.RemoveWorktree(ctx, core.RemoveOptions{
			Target:       "feat/a",
			WorkDir:      wtB,
			DeleteBranch: true,
		})
		if err != nil {
			t.Fatalf("RemoveWorktree(feat/a from wtB, DeleteBranch: true): %v", err)
		}
		if !res.WorktreeRemoved || !res.BranchDeleted {
			t.Errorf("result = %+v, want WorktreeRemoved=true BranchDeleted=true", res)
		}
		if _, err := os.Stat(wtA); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("worktree %q still exists", wtA)
		}
		if exists, err := git.LocalBranchExists(ctx, tr.Root, "feat/a"); err != nil || exists {
			t.Errorf("merged branch feat/a should be deleted (exists=%v, err=%v)", exists, err)
		}
	})

	t.Run("delete-branch on an unmerged branch removes worktree, returns BranchDeleteError, and keeps branch", func(t *testing.T) {
		tr := testrepo.New(t)
		wtPath := tr.AddWorktree("wt-unmerged", "feat/unmerged")
		tr.CommitFile(wtPath, "unmerged.txt", "wip\n", "Unmerged commit")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}

		res, err := repo.RemoveWorktree(ctx, core.RemoveOptions{
			Target:       "feat/unmerged",
			DeleteBranch: true,
		})
		var delErr *core.BranchDeleteError
		if !errors.As(err, &delErr) {
			t.Fatalf("RemoveWorktree(unmerged, DeleteBranch: true) error = %v, want *core.BranchDeleteError", err)
		}
		if delErr.Branch != "feat/unmerged" || delErr.Unwrap() == nil {
			t.Errorf("BranchDeleteError = %+v, want Branch=feat/unmerged and non-nil wrapped error", delErr)
		}
		if !res.WorktreeRemoved || res.BranchDeleted {
			t.Errorf("result = %+v, want WorktreeRemoved=true BranchDeleted=false", res)
		}
		if _, statErr := os.Stat(wtPath); !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("worktree %q should remain removed even when branch delete fails: %v", wtPath, statErr)
		}
		if exists, checkErr := git.LocalBranchExists(ctx, tr.Root, "feat/unmerged"); checkErr != nil || !exists {
			t.Errorf("unmerged branch must still exist (exists=%v, err=%v)", exists, checkErr)
		}
	})

	t.Run("delete-branch on detached worktree removes worktree and returns BranchDeleteError", func(t *testing.T) {
		tr := testrepo.New(t)
		wtDetached := tr.AddDetachedWorktree("wt-detached")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}

		res, err := repo.RemoveWorktree(ctx, core.RemoveOptions{
			Target:       wtDetached,
			DeleteBranch: true,
		})
		var delErr *core.BranchDeleteError
		if !errors.As(err, &delErr) {
			t.Fatalf("RemoveWorktree(detached, DeleteBranch: true) error = %v, want *core.BranchDeleteError", err)
		}
		if !res.WorktreeRemoved || res.BranchDeleted {
			t.Errorf("result = %+v, want WorktreeRemoved=true BranchDeleted=false", res)
		}
		if _, statErr := os.Stat(wtDetached); !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("detached worktree %q should be removed: %v", wtDetached, statErr)
		}
	})
}

func TestStaleAndPruneWorktrees(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)

	activePath := tr.AddWorktree("wt-active", "feat/active")
	lockedMissing := tr.AddWorktree("wt-locked-missing", "feat/locked-missing")
	tr.LockWorktree(lockedMissing, "external disk")
	if err := os.RemoveAll(lockedMissing); err != nil {
		t.Fatalf("remove locked dir: %v", err)
	}
	stale1 := tr.MakeStaleWorktree("wt-stale-1", "feat/stale-1")
	stale2 := tr.MakeStaleWorktree("wt-stale-2", "feat/stale-2")

	repo, err := core.DiscoverRepo(ctx, tr.Root)
	if err != nil {
		t.Fatalf("DiscoverRepo: %v", err)
	}

	// StaleWorktrees lists only the two stale worktrees (not active, not locked).
	stale, err := repo.StaleWorktrees(ctx)
	if err != nil {
		t.Fatalf("StaleWorktrees: %v", err)
	}
	if len(stale) != 2 || stale[0].Path != stale1 || stale[1].Path != stale2 {
		t.Fatalf("StaleWorktrees = %+v, want [%q, %q]", stale, stale1, stale2)
	}

	// Dry-run returns stale worktrees without pruning them.
	dryPruned, err := repo.PruneWorktrees(ctx, true)
	if err != nil {
		t.Fatalf("PruneWorktrees(dryRun=true): %v", err)
	}
	if len(dryPruned) != 2 || dryPruned[0].Path != stale1 || dryPruned[1].Path != stale2 {
		t.Fatalf("PruneWorktrees(dryRun=true) = %+v, want [%q, %q]", dryPruned, stale1, stale2)
	}
	stillStale, err := repo.StaleWorktrees(ctx)
	if err != nil {
		t.Fatalf("StaleWorktrees after dry-run: %v", err)
	}
	if len(stillStale) != 2 {
		t.Fatalf("got %d stale worktrees after dry-run, want 2", len(stillStale))
	}

	// Real prune returns stale worktrees and clears them from git's records.
	pruned, err := repo.PruneWorktrees(ctx, false)
	if err != nil {
		t.Fatalf("PruneWorktrees(dryRun=false): %v", err)
	}
	if len(pruned) != 2 || pruned[0].Path != stale1 || pruned[1].Path != stale2 {
		t.Fatalf("PruneWorktrees(dryRun=false) = %+v, want [%q, %q]", pruned, stale1, stale2)
	}

	afterStale, err := repo.StaleWorktrees(ctx)
	if err != nil {
		t.Fatalf("StaleWorktrees after prune: %v", err)
	}
	if len(afterStale) != 0 {
		t.Fatalf("got %d stale worktrees after prune, want 0: %+v", len(afterStale), afterStale)
	}

	remaining, err := repo.ListWorktrees(ctx)
	if err != nil {
		t.Fatalf("ListWorktrees after prune: %v", err)
	}
	if len(remaining) != 3 {
		t.Fatalf("got %d worktrees after prune, want 3 (main, active, locked): %+v", len(remaining), remaining)
	}
	if _, err := os.Stat(activePath); err != nil {
		t.Errorf("active worktree %q touched by prune: %v", activePath, err)
	}
}

func TestRemoveWorktree_RemovingCurrentWorktreeStillAllowsListRefresh(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)
	linked := tr.AddWorktree("wt-current", "feat/current")

	repo, err := core.DiscoverRepo(ctx, linked)
	if err != nil {
		t.Fatalf("DiscoverRepo(linked): %v", err)
	}

	res, err := repo.RemoveWorktree(ctx, core.RemoveOptions{
		Target:       linked,
		DeleteBranch: true,
	})
	if err != nil {
		t.Fatalf("RemoveWorktree(current): %v", err)
	}
	if !res.WorktreeRemoved || !res.BranchDeleted {
		t.Fatalf("result = %+v, want WorktreeRemoved=true BranchDeleted=true", res)
	}

	// Post-remove TUI refresh calls ListWorktrees on the same Repo instance.
	remaining, err := repo.ListWorktrees(ctx)
	if err != nil {
		t.Fatalf("ListWorktrees after removing current worktree: %v", err)
	}
	if len(remaining) != 1 || !remaining[0].Main {
		t.Errorf("remaining worktrees = %+v, want only main", remaining)
	}
}

func TestRemoveErrorMessages_PreserveWindowsPaths(t *testing.T) {
	const winPath = `C:\Users\alice\repo.worktrees\feat-x`

	for _, err := range []error{
		&core.WorktreeLockedError{Path: winPath},
		&core.WorktreeLockedError{Path: winPath, Reason: "external drive"},
		&core.WorktreeDirtyError{Path: winPath},
		&core.WorktreeDirtyError{Path: winPath, Staged: 1, Unstaged: 2, Untracked: 3},
	} {
		msg := err.Error()
		if !strings.Contains(msg, winPath) || strings.Contains(msg, `\\`) {
			t.Errorf("%T.Error() = %q, want unescaped path %s", err, msg, winPath)
		}
	}
}
