package core_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gutocarvalho1/git-worktui/internal/core"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

func writeFile(t *testing.T, dir, relPath, content string) {
	t.Helper()
	full := filepath.Join(dir, relPath)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}

func addBareRemote(t *testing.T, tr *testrepo.Repo, name string) string {
	t.Helper()
	remoteDir := filepath.Join(tr.BaseDir, name+".git")
	if err := os.MkdirAll(remoteDir, 0o755); err != nil {
		t.Fatalf("mkdir bare remote: %v", err)
	}
	tr.Git(remoteDir, "init", "--bare", "-b", "main")
	tr.Git(tr.Root, "remote", "add", name, remoteDir)
	return remoteDir
}

func TestListWorktreeStatuses_CleanDirtyAndUpstream(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)
	addBareRemote(t, tr, "origin")

	// Main worktree: clean, synced with origin/main.
	tr.Git(tr.Root, "push", "-u", "origin", "main")

	// Staged only (no upstream).
	wtStaged := tr.AddWorktree("wt-staged", "feat/staged")
	writeFile(t, wtStaged, "staged.txt", "staged\n")
	tr.Git(wtStaged, "add", "staged.txt")

	// Unstaged only (no upstream).
	wtUnstaged := tr.AddWorktree("wt-unstaged", "feat/unstaged")
	writeFile(t, wtUnstaged, "README.md", "modified\n")

	// Untracked only (no upstream).
	wtUntracked := tr.AddWorktree("wt-untracked", "feat/untracked")
	writeFile(t, wtUntracked, "a.txt", "a\n")
	writeFile(t, wtUntracked, "b.txt", "b\n")

	// Combined staged + unstaged + untracked, plus ahead 2 and behind 1.
	wtCombined := tr.AddWorktree("wt-combined", "feat/combined")
	tr.Git(wtCombined, "push", "-u", "origin", "feat/combined")
	// Advance remote feat/combined by 1 commit using a temporary commit in a helper worktree.
	wtPusher := tr.AddWorktree("wt-pusher", "pusher")
	tr.CommitFile(wtPusher, "upstream.txt", "from remote\n", "Upstream change")
	tr.Git(wtPusher, "push", "origin", "pusher:feat/combined")
	tr.Git(wtCombined, "fetch", "origin")
	// Make 2 local commits in wtCombined.
	tr.CommitFile(wtCombined, "c1.txt", "1\n", "Local commit 1")
	tr.CommitFile(wtCombined, "c2.txt", "2\n", "Local commit 2")
	// Add 1 staged-only, 1 both-staged-and-unstaged, 1 untracked -> Staged=2, Unstaged=1, Untracked=1.
	writeFile(t, wtCombined, "only-staged.txt", "s\n")
	tr.Git(wtCombined, "add", "only-staged.txt")
	writeFile(t, wtCombined, "c1.txt", "1 staged\n")
	tr.Git(wtCombined, "add", "c1.txt")
	writeFile(t, wtCombined, "c1.txt", "1 staged + unstaged\n")
	writeFile(t, wtCombined, "extra.txt", "u\n")

	repo, err := core.DiscoverRepo(ctx, tr.Root)
	if err != nil {
		t.Fatalf("DiscoverRepo failed: %v", err)
	}

	statuses, err := repo.ListWorktreeStatuses(ctx)
	if err != nil {
		t.Fatalf("ListWorktreeStatuses failed: %v", err)
	}

	// Verify order matches ListWorktrees.
	wts, err := repo.ListWorktrees(ctx)
	if err != nil {
		t.Fatalf("ListWorktrees failed: %v", err)
	}
	if len(statuses) != len(wts) {
		t.Fatalf("got %d statuses, want %d", len(statuses), len(wts))
	}
	for i := range wts {
		if statuses[i].Path != wts[i].Path {
			t.Errorf("order mismatch at %d: got %q, want %q", i, statuses[i].Path, wts[i].Path)
		}
	}

	byPath := make(map[string]core.WorktreeStatus, len(statuses))
	for _, s := range statuses {
		if s.Err != nil {
			t.Errorf("unexpected error on %s: %v", s.Path, s.Err)
		}
		byPath[s.Path] = s
	}

	// Clean + synced with upstream.
	mainSt := byPath[tr.Root]
	if !mainSt.Main || mainSt.Staged != 0 || mainSt.Unstaged != 0 || mainSt.Untracked != 0 ||
		!mainSt.HasUpstream || mainSt.Ahead != 0 || mainSt.Behind != 0 {
		t.Errorf("unexpected main status: %+v", mainSt)
	}
	if mainSt.LastCommit == nil || mainSt.LastCommit.Subject != "Initial commit" || mainSt.LastCommit.Time.Location() != time.UTC {
		t.Errorf("unexpected main last commit: %+v", mainSt.LastCommit)
	}

	// Staged only + no upstream.
	stagedSt := byPath[wtStaged]
	if stagedSt.Staged != 1 || stagedSt.Unstaged != 0 || stagedSt.Untracked != 0 || stagedSt.HasUpstream {
		t.Errorf("unexpected staged worktree status: %+v", stagedSt)
	}

	// Unstaged only + no upstream.
	unstagedSt := byPath[wtUnstaged]
	if unstagedSt.Staged != 0 || unstagedSt.Unstaged != 1 || unstagedSt.Untracked != 0 || unstagedSt.HasUpstream {
		t.Errorf("unexpected unstaged worktree status: %+v", unstagedSt)
	}

	// Untracked only + no upstream.
	untrackedSt := byPath[wtUntracked]
	if untrackedSt.Staged != 0 || untrackedSt.Unstaged != 0 || untrackedSt.Untracked != 2 || untrackedSt.HasUpstream {
		t.Errorf("unexpected untracked worktree status: %+v", untrackedSt)
	}

	// Combined + ahead 2, behind 1.
	combSt := byPath[wtCombined]
	if combSt.Staged != 2 || combSt.Unstaged != 1 || combSt.Untracked != 1 ||
		!combSt.HasUpstream || combSt.Ahead != 2 || combSt.Behind != 1 {
		t.Errorf("unexpected combined worktree status: %+v", combSt)
	}
	if combSt.LastCommit == nil || combSt.LastCommit.Subject != "Local commit 2" {
		t.Errorf("unexpected combined last commit: %+v", combSt.LastCommit)
	}
}

func TestListWorktreeStatuses_AheadOnlyAndBehindOnly(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)
	addBareRemote(t, tr, "origin")
	tr.Git(tr.Root, "push", "-u", "origin", "main")

	// Ahead-only worktree.
	wtAhead := tr.AddWorktree("wt-ahead", "feat/ahead")
	tr.Git(wtAhead, "push", "-u", "origin", "feat/ahead")
	tr.CommitFile(wtAhead, "ahead.txt", "ahead\n", "Ahead commit")

	// Behind-only worktree.
	wtBehind := tr.AddWorktree("wt-behind", "feat/behind")
	tr.Git(wtBehind, "push", "-u", "origin", "feat/behind")
	wtRemoteAdv := tr.AddWorktree("wt-adv", "adv")
	tr.CommitFile(wtRemoteAdv, "b1.txt", "1\n", "Behind commit 1")
	tr.CommitFile(wtRemoteAdv, "b2.txt", "2\n", "Behind commit 2")
	tr.Git(wtRemoteAdv, "push", "origin", "adv:feat/behind")
	tr.Git(wtBehind, "fetch", "origin")

	repo, err := core.DiscoverRepo(ctx, tr.Root)
	if err != nil {
		t.Fatalf("DiscoverRepo failed: %v", err)
	}
	statuses, err := repo.ListWorktreeStatuses(ctx)
	if err != nil {
		t.Fatalf("ListWorktreeStatuses failed: %v", err)
	}

	byPath := make(map[string]core.WorktreeStatus, len(statuses))
	for _, s := range statuses {
		if s.Err != nil {
			t.Errorf("unexpected error on %s: %v", s.Path, s.Err)
		}
		byPath[s.Path] = s
	}

	aheadSt := byPath[wtAhead]
	if !aheadSt.HasUpstream || aheadSt.Ahead != 1 || aheadSt.Behind != 0 {
		t.Errorf("unexpected ahead status: %+v", aheadSt)
	}

	behindSt := byPath[wtBehind]
	if !behindSt.HasUpstream || behindSt.Ahead != 0 || behindSt.Behind != 2 {
		t.Errorf("unexpected behind status: %+v", behindSt)
	}
}

func TestListWorktreeStatuses_DetachedStaleLockedAndUnborn(t *testing.T) {
	ctx := context.Background()

	t.Run("detached, stale, locked (existing and missing dir)", func(t *testing.T) {
		tr := testrepo.New(t)

		// Detached HEAD with an untracked file.
		wtDetached := tr.AddDetachedWorktree("wt-detached")
		writeFile(t, wtDetached, "note.txt", "detached note\n")

		// Stale worktree whose directory was deleted.
		wtStale := tr.MakeStaleWorktree("wt-stale", "feat/stale")

		// Locked worktree with existing directory and a staged change.
		wtLocked := tr.AddWorktree("wt-locked", "feat/locked")
		tr.LockWorktree(wtLocked, "keep mounted")
		writeFile(t, wtLocked, "locked.txt", "locked change\n")
		tr.Git(wtLocked, "add", "locked.txt")

		// Locked worktree whose directory was deleted (git does not mark locked worktrees prunable).
		wtLockedMissing := tr.AddWorktree("wt-locked-missing", "feat/locked-missing")
		tr.LockWorktree(wtLockedMissing, "removable drive")
		if err := os.RemoveAll(wtLockedMissing); err != nil {
			t.Fatalf("remove locked worktree dir: %v", err)
		}

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo failed: %v", err)
		}

		statuses, err := repo.ListWorktreeStatuses(ctx)
		if err != nil {
			t.Fatalf("ListWorktreeStatuses failed: %v", err)
		}

		byPath := make(map[string]core.WorktreeStatus, len(statuses))
		for _, s := range statuses {
			if s.Err != nil {
				t.Errorf("unexpected error on %s: %v", s.Path, s.Err)
			}
			byPath[s.Path] = s
		}

		det := byPath[wtDetached]
		if !det.Detached || det.Branch != "" || det.HasUpstream || det.Untracked != 1 || det.LastCommit == nil {
			t.Errorf("unexpected detached status: %+v", det)
		}

		stale := byPath[wtStale]
		if !stale.Stale || stale.Staged != 0 || stale.Unstaged != 0 || stale.Untracked != 0 || stale.HasUpstream || stale.LastCommit != nil {
			t.Errorf("unexpected stale status: %+v", stale)
		}

		locked := byPath[wtLocked]
		if !locked.Locked || locked.LockedReason != "keep mounted" || locked.Stale || locked.Staged != 1 || locked.LastCommit == nil {
			t.Errorf("unexpected locked status: %+v", locked)
		}

		lockedMissing := byPath[wtLockedMissing]
		if !lockedMissing.Locked || lockedMissing.Stale || lockedMissing.Staged != 0 || lockedMissing.LastCommit != nil {
			t.Errorf("unexpected locked-missing status: %+v", lockedMissing)
		}
	})

	t.Run("unborn HEAD repo with staged and untracked files", func(t *testing.T) {
		empty := testrepo.NewEmpty(t)
		writeFile(t, empty.Root, "staged.txt", "hello\n")
		empty.Git(empty.Root, "add", "staged.txt")
		writeFile(t, empty.Root, "untracked.txt", "world\n")

		repo, err := core.DiscoverRepo(ctx, empty.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo failed: %v", err)
		}

		statuses, err := repo.ListWorktreeStatuses(ctx)
		if err != nil {
			t.Fatalf("ListWorktreeStatuses failed: %v", err)
		}
		if len(statuses) != 1 {
			t.Fatalf("got %d statuses, want 1", len(statuses))
		}
		st := statuses[0]
		if st.Err != nil {
			t.Fatalf("unexpected status error: %v", st.Err)
		}
		if !st.Main || st.Branch != "main" || st.Staged != 1 || st.Unstaged != 0 || st.Untracked != 1 || st.HasUpstream || st.LastCommit != nil {
			t.Errorf("unexpected unborn status: %+v", st)
		}
	})

	t.Run("bare repo with linked worktree does not fail status collection", func(t *testing.T) {
		tr := testrepo.New(t)
		bareDir := filepath.Join(tr.BaseDir, "bare.git")
		tr.Git(tr.BaseDir, "clone", "--bare", tr.Root, bareDir)
		linkedDir := filepath.Join(tr.BaseDir, "bare-linked")
		tr.Git(bareDir, "worktree", "add", linkedDir, "main")

		repo, err := core.DiscoverRepo(ctx, linkedDir)
		if err != nil {
			t.Fatalf("DiscoverRepo(bare linked) failed: %v", err)
		}
		statuses, err := repo.ListWorktreeStatuses(ctx)
		if err != nil {
			t.Fatalf("ListWorktreeStatuses(bare) failed: %v", err)
		}
		if len(statuses) != 2 {
			t.Fatalf("got %d statuses, want 2", len(statuses))
		}
		for _, s := range statuses {
			if s.Err != nil {
				t.Errorf("unexpected error on %s: %v", s.Path, s.Err)
			}
		}
		if !statuses[0].Bare || statuses[0].LastCommit != nil {
			t.Errorf("unexpected bare entry status: %+v", statuses[0])
		}
		if statuses[1].Bare || statuses[1].Branch != "main" || statuses[1].LastCommit == nil {
			t.Errorf("unexpected linked entry status: %+v", statuses[1])
		}
	})
}

func TestStreamWorktreeStatuses(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)
	wt1 := tr.AddWorktree("wt-one", "feat/one")
	wt2 := tr.AddWorktree("wt-two", "feat/two")
	writeFile(t, wt1, "f.txt", "x\n")

	repo, err := core.DiscoverRepo(ctx, tr.Root)
	if err != nil {
		t.Fatalf("DiscoverRepo failed: %v", err)
	}

	wts, err := repo.ListWorktrees(ctx)
	if err != nil {
		t.Fatalf("ListWorktrees failed: %v", err)
	}

	t.Run("streams every worktree result and closes channel", func(t *testing.T) {
		ch := repo.StreamWorktreeStatuses(ctx, wts)
		seen := make(map[string]core.WorktreeStatus, len(wts))
		for ws := range ch {
			if ws.Err != nil {
				t.Errorf("unexpected error on %s: %v", ws.Path, ws.Err)
			}
			if _, dup := seen[ws.Path]; dup {
				t.Errorf("duplicate status received for %s", ws.Path)
			}
			seen[ws.Path] = ws
		}

		if len(seen) != 3 {
			t.Fatalf("received %d statuses, want 3", len(seen))
		}
		if seen[wt1].Untracked != 1 {
			t.Errorf("wt1 untracked = %d, want 1", seen[wt1].Untracked)
		}
		if seen[wt2].Untracked != 0 {
			t.Errorf("wt2 untracked = %d, want 0", seen[wt2].Untracked)
		}
	})

	t.Run("empty input returns closed channel", func(t *testing.T) {
		ch := repo.StreamWorktreeStatuses(ctx, nil)
		if _, ok := <-ch; ok {
			t.Fatal("expected closed channel for empty input")
		}
	})

	t.Run("canceled context closes channel without blocking", func(t *testing.T) {
		cancelCtx, cancel := context.WithCancel(ctx)
		cancel()

		ch := repo.StreamWorktreeStatuses(cancelCtx, wts)
		for range ch {
		}
	})
}
