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

func TestParseWorktreeList(t *testing.T) {
	raw := "" +
		"worktree /repos/app\n" +
		"HEAD 1111111111111111111111111111111111111111\n" +
		"branch refs/heads/main\n" +
		"\n" +
		"worktree /repos/app.worktrees/feat-auth\n" +
		"HEAD 2222222222222222222222222222222222222222\n" +
		"branch refs/heads/feat/auth\n" +
		"\n" +
		"worktree /repos/app.worktrees/detached-wt\n" +
		"HEAD 3333333333333333333333333333333333333333\n" +
		"detached\n" +
		"\n" +
		"worktree /repos/app.worktrees/locked-plain\n" +
		"HEAD 4444444444444444444444444444444444444444\n" +
		"branch refs/heads/locked-plain\n" +
		"locked\n" +
		"\n" +
		"worktree /repos/app.worktrees/locked-with-reason\n" +
		"HEAD 5555555555555555555555555555555555555555\n" +
		"branch refs/heads/locked-reason\n" +
		"locked on external disk\n" +
		"\n" +
		"worktree /repos/app.worktrees/stale-wt\n" +
		"HEAD 6666666666666666666666666666666666666666\n" +
		"branch refs/heads/stale-branch\n" +
		"prunable gitdir file points to non-existent location\n" +
		"\n" +
		"worktree /repos/app.worktrees/stale-plain\n" +
		"HEAD 7777777777777777777777777777777777777777\n" +
		"detached\n" +
		"locked\n" +
		"prunable\n" +
		"\n"

	entries, err := git.ParseWorktreeList(raw)
	if err != nil {
		t.Fatalf("ParseWorktreeList returned unexpected error: %v", err)
	}

	want := []git.WorktreeEntry{
		{
			Path:   filepath.Clean(filepath.FromSlash("/repos/app")),
			Head:   "1111111111111111111111111111111111111111",
			Branch: "main",
			Main:   true,
		},
		{
			Path:   filepath.Clean(filepath.FromSlash("/repos/app.worktrees/feat-auth")),
			Head:   "2222222222222222222222222222222222222222",
			Branch: "feat/auth",
		},
		{
			Path:     filepath.Clean(filepath.FromSlash("/repos/app.worktrees/detached-wt")),
			Head:     "3333333333333333333333333333333333333333",
			Detached: true,
		},
		{
			Path:   filepath.Clean(filepath.FromSlash("/repos/app.worktrees/locked-plain")),
			Head:   "4444444444444444444444444444444444444444",
			Branch: "locked-plain",
			Locked: true,
		},
		{
			Path:         filepath.Clean(filepath.FromSlash("/repos/app.worktrees/locked-with-reason")),
			Head:         "5555555555555555555555555555555555555555",
			Branch:       "locked-reason",
			Locked:       true,
			LockedReason: "on external disk",
		},
		{
			Path:           filepath.Clean(filepath.FromSlash("/repos/app.worktrees/stale-wt")),
			Head:           "6666666666666666666666666666666666666666",
			Branch:         "stale-branch",
			Prunable:       true,
			PrunableReason: "gitdir file points to non-existent location",
		},
		{
			Path:     filepath.Clean(filepath.FromSlash("/repos/app.worktrees/stale-plain")),
			Head:     "7777777777777777777777777777777777777777",
			Detached: true,
			Locked:   true,
			Prunable: true,
		},
	}

	if len(entries) != len(want) {
		t.Fatalf("got %d entries, want %d", len(entries), len(want))
	}

	for i := range want {
		if entries[i] != want[i] {
			t.Errorf("entry[%d] = %+v, want %+v", i, entries[i], want[i])
		}
	}
}

func TestParseWorktreeList_EdgeCases(t *testing.T) {
	t.Run("CRLF and spaces in path without trailing newline", func(t *testing.T) {
		raw := "worktree /tmp/my repo/main wt\r\nHEAD abc123\r\nbranch refs/heads/main\r\n\r\nworktree /tmp/my repo/bare wt\r\nbare"
		entries, err := git.ParseWorktreeList(raw)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 2 {
			t.Fatalf("got %d entries, want 2", len(entries))
		}
		if entries[0].Path != filepath.Clean(filepath.FromSlash("/tmp/my repo/main wt")) || !entries[0].Main {
			t.Errorf("unexpected main entry: %+v", entries[0])
		}
		if entries[1].Path != filepath.Clean(filepath.FromSlash("/tmp/my repo/bare wt")) || !entries[1].Bare || entries[1].Main {
			t.Errorf("unexpected bare entry: %+v", entries[1])
		}
	})

	t.Run("empty output", func(t *testing.T) {
		entries, err := git.ParseWorktreeList("  \n\r\n")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 0 {
			t.Fatalf("got %d entries, want 0", len(entries))
		}
	})

	t.Run("unknown future attributes are ignored", func(t *testing.T) {
		raw := "worktree /repos/app\nHEAD abc\nbranch refs/heads/main\nfuture-attr some value\n\n"
		entries, err := git.ParseWorktreeList(raw)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 1 || entries[0].Branch != "main" {
			t.Fatalf("unexpected entries: %+v", entries)
		}
	})

	t.Run("malformed stanza without worktree header", func(t *testing.T) {
		_, err := git.ParseWorktreeList("HEAD abc123\nbranch refs/heads/main\n")
		if err == nil {
			t.Fatal("expected error for malformed porcelain output, got nil")
		}
	})
}

func TestDiscoverRepoAndListWorktrees_RealRepo(t *testing.T) {
	ctx := context.Background()
	repo := testrepo.New(t)

	linked := repo.AddWorktree("wt-feat", "feat/demo")
	detached := repo.AddDetachedWorktree("wt-detached")
	locked := repo.AddWorktree("wt-locked", "locked-branch")
	repo.LockWorktree(locked, "hold on")
	stale := repo.MakeStaleWorktree("wt-stale", "stale-branch")

	// Discover from main worktree root.
	mainInfo, err := git.DiscoverRepo(ctx, repo.Root)
	if err != nil {
		t.Fatalf("DiscoverRepo(main) failed: %v", err)
	}
	if mainInfo.WorktreeRoot != repo.Root {
		t.Errorf("WorktreeRoot = %q, want %q", mainInfo.WorktreeRoot, repo.Root)
	}
	if mainInfo.CommonDir != filepath.Join(repo.Root, ".git") {
		t.Errorf("CommonDir = %q, want %q", mainInfo.CommonDir, filepath.Join(repo.Root, ".git"))
	}

	// Discover from a nested subdirectory of a linked worktree.
	subDir := filepath.Join(linked, "nested", "dir")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir nested dir: %v", err)
	}
	linkedInfo, err := git.DiscoverRepo(ctx, subDir)
	if err != nil {
		t.Fatalf("DiscoverRepo(linked subdir) failed: %v", err)
	}
	if linkedInfo.WorktreeRoot != linked {
		t.Errorf("WorktreeRoot = %q, want %q", linkedInfo.WorktreeRoot, linked)
	}
	if linkedInfo.CommonDir != mainInfo.CommonDir {
		t.Errorf("CommonDir = %q, want %q", linkedInfo.CommonDir, mainInfo.CommonDir)
	}

	// Outside any git repository returns ErrNotARepo.
	outside := t.TempDir()
	_, err = git.DiscoverRepo(ctx, outside)
	if !errors.Is(err, git.ErrNotARepo) {
		t.Fatalf("DiscoverRepo(outside) error = %v, want ErrNotARepo", err)
	}

	// ListWorktrees returns identical entries from both main and linked worktrees.
	for _, fromDir := range []string{repo.Root, linked} {
		entries, err := git.ListWorktrees(ctx, fromDir)
		if err != nil {
			t.Fatalf("ListWorktrees(%s) failed: %v", fromDir, err)
		}
		if len(entries) != 5 {
			t.Fatalf("ListWorktrees(%s) got %d entries, want 5: %+v", fromDir, len(entries), entries)
		}

		byPath := make(map[string]git.WorktreeEntry, len(entries))
		for _, e := range entries {
			byPath[e.Path] = e
		}

		if e := byPath[repo.Root]; !e.Main || e.Branch != "main" || e.Detached || e.Locked || e.Prunable {
			t.Errorf("unexpected main entry from %s: %+v", fromDir, e)
		}
		if e := byPath[linked]; e.Main || e.Branch != "feat/demo" || e.Detached || e.Locked || e.Prunable {
			t.Errorf("unexpected linked entry from %s: %+v", fromDir, e)
		}
		if e := byPath[detached]; e.Main || e.Branch != "" || !e.Detached {
			t.Errorf("unexpected detached entry from %s: %+v", fromDir, e)
		}
		if e := byPath[locked]; e.Main || e.Branch != "locked-branch" || !e.Locked || e.LockedReason != "hold on" {
			t.Errorf("unexpected locked entry from %s: %+v", fromDir, e)
		}
		if e := byPath[stale]; e.Main || e.Branch != "stale-branch" || !e.Prunable {
			t.Errorf("unexpected stale entry from %s: %+v", fromDir, e)
		}
	}
}
