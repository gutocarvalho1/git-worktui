package git_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gutocarvalho1/git-worktui/internal/git"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

func TestParseStatus_CleanWithUpstreamAndAheadBehind(t *testing.T) {
	raw := "" +
		"# branch.oid 1111111111111111111111111111111111111111\n" +
		"# branch.head main\n" +
		"# branch.upstream origin/main\n" +
		"# branch.ab +3 -2\n"

	got, err := git.ParseStatus(raw)
	if err != nil {
		t.Fatalf("ParseStatus returned unexpected error: %v", err)
	}

	want := git.Status{
		HasUpstream: true,
		Ahead:       3,
		Behind:      2,
	}
	if got != want {
		t.Errorf("ParseStatus() = %+v, want %+v", got, want)
	}
}

func TestParseStatus_EntryTypesAndEdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    git.Status
		wantErr bool
	}{
		{
			name: "ordinary, rename, copy, unmerged, untracked, ignored with CRLF",
			raw: "" +
				"# branch.oid 1111111111111111111111111111111111111111\r\n" +
				"# branch.head feat/status\r\n" +
				"# branch.upstream origin/feat/status\r\n" +
				"# branch.ab +0 -0\r\n" +
				"# stash 2\r\n" +
				"1 M. N... 100644 100644 100644 aaa bbb staged.go\r\n" +
				"1 .M N... 100644 100644 100644 aaa bbb unstaged.go\r\n" +
				"1 MM N... 100644 100644 100644 aaa bbb both.go\r\n" +
				"2 R. N... 100644 100644 100644 aaa bbb R100 new.go\told.go\r\n" +
				"2 CM N... 100644 100644 100644 aaa bbb C90 copy.go\tsrc.go\r\n" +
				"u UU N... 100644 100644 100644 100644 aaa bbb ccc conflict.go\r\n" +
				"? untracked1.txt\r\n" +
				"? dir with spaces/untracked2.txt\r\n" +
				"! ignored.log\r\n",
			want: git.Status{
				Staged:      4, // M., MM, R., CM
				Unstaged:    4, // .M, MM, CM, u UU
				Untracked:   2,
				HasUpstream: true,
				Ahead:       0,
				Behind:      0,
			},
		},
		{
			name: "no upstream and detached head",
			raw: "" +
				"# branch.oid 2222222222222222222222222222222222222222\n" +
				"# branch.head (detached)\n",
			want: git.Status{
				HasUpstream: false,
			},
		},
		{
			name: "unborn branch with staged and untracked files",
			raw: "" +
				"# branch.oid (initial)\n" +
				"# branch.head main\n" +
				"1 A. N... 000000 100644 100644 0000000 aaa added.go\n" +
				"? todo.txt\n",
			want: git.Status{
				Staged:      1,
				Untracked:   1,
				HasUpstream: false,
			},
		},
		{
			name: "upstream without branch.ab is gone",
			raw: "" +
				"# branch.oid 3333333333333333333333333333333333333333\n" +
				"# branch.head feat/gone\n" +
				"# branch.upstream origin/feat/gone\n",
			want: git.Status{UpstreamGone: true},
		},
		{
			name: "upstream of an unborn branch is not gone",
			raw: "" +
				"# branch.oid (initial)\n" +
				"# branch.head main\n" +
				"# branch.upstream origin/main\n",
			want: git.Status{},
		},
		{
			name: "empty output",
			raw:  " \r\n\n",
			want: git.Status{},
		},
		{
			name:    "malformed branch.ab",
			raw:     "# branch.ab +abc -0\n",
			wantErr: true,
		},
		{
			name:    "malformed ordinary entry missing XY",
			raw:     "1 M\n",
			wantErr: true,
		},
		{
			name:    "unexpected line type",
			raw:     "M modified.go\n",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := git.ParseStatus(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ParseStatus() error = nil, want error (got %+v)", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseStatus() unexpected error: %v", err)
			}
			if got != tc.want {
				t.Errorf("ParseStatus() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestParseLastCommit(t *testing.T) {
	t.Run("converts offset timestamp to UTC and preserves subject", func(t *testing.T) {
		raw := "2026-06-15T14:30:45-03:00\r\nfeat(cli): add list --json (#3)\r\n"
		got, err := git.ParseLastCommit(raw)
		if err != nil {
			t.Fatalf("ParseLastCommit() unexpected error: %v", err)
		}
		if got == nil {
			t.Fatal("ParseLastCommit() = nil, want commit")
		}
		wantTime := time.Date(2026, 6, 15, 17, 30, 45, 0, time.UTC)
		if !got.Time.Equal(wantTime) || got.Time.Location() != time.UTC {
			t.Errorf("Time = %v (%v), want %v (UTC)", got.Time, got.Time.Location(), wantTime)
		}
		if got.Subject != "feat(cli): add list --json (#3)" {
			t.Errorf("Subject = %q, want %q", got.Subject, "feat(cli): add list --json (#3)")
		}
	})

	t.Run("empty output returns nil commit", func(t *testing.T) {
		got, err := git.ParseLastCommit(" \n")
		if err != nil {
			t.Fatalf("ParseLastCommit() unexpected error: %v", err)
		}
		if got != nil {
			t.Fatalf("ParseLastCommit() = %+v, want nil", got)
		}
	})

	t.Run("empty commit subject is allowed", func(t *testing.T) {
		got, err := git.ParseLastCommit("2026-06-15T17:30:45Z\n\n")
		if err != nil {
			t.Fatalf("ParseLastCommit() unexpected error: %v", err)
		}
		if got == nil || got.Subject != "" {
			t.Fatalf("ParseLastCommit() = %+v, want empty subject", got)
		}
	})

	t.Run("invalid timestamp returns error", func(t *testing.T) {
		_, err := git.ParseLastCommit("not-a-timestamp\nhello\n")
		if err == nil {
			t.Fatal("ParseLastCommit() error = nil, want error")
		}
	})
}

func TestGetStatusAndLastCommit_RealRepo(t *testing.T) {
	ctx := context.Background()

	t.Run("unborn HEAD returns zero status and nil commit without error", func(t *testing.T) {
		empty := testrepo.NewEmpty(t)

		st, err := git.GetStatus(ctx, empty.Root)
		if err != nil {
			t.Fatalf("GetStatus(empty) unexpected error: %v", err)
		}
		if st != (git.Status{}) {
			t.Errorf("GetStatus(empty) = %+v, want zero Status", st)
		}

		c, err := git.LastCommit(ctx, empty.Root)
		if err != nil {
			t.Fatalf("LastCommit(empty) unexpected error: %v", err)
		}
		if c != nil {
			t.Errorf("LastCommit(empty) = %+v, want nil", c)
		}
	})

	t.Run("dirty counts, rename, upstream ahead/behind, and last commit", func(t *testing.T) {
		tr := testrepo.New(t)

		// Set up local bare upstream remote.
		remoteDir := filepath.Join(tr.BaseDir, "upstream.git")
		if err := os.MkdirAll(remoteDir, 0o755); err != nil {
			t.Fatalf("mkdir remote: %v", err)
		}
		tr.Git(remoteDir, "init", "--bare", "-b", "main")
		tr.Git(tr.Root, "remote", "add", "origin", remoteDir)
		tr.Git(tr.Root, "push", "-u", "origin", "main")

		// Push a commit from another worktree so main is behind by 1.
		other := tr.AddWorktree("wt-other", "other")
		tr.CommitFile(other, "remote.txt", "from remote\n", "Remote commit")
		tr.Git(other, "push", "origin", "other:main")
		tr.Git(tr.Root, "fetch", "origin")

		// Make 2 local commits on main so main is ahead 2, behind 1.
		tr.CommitFile(tr.Root, "local1.txt", "1\n", "First local commit")
		tr.CommitFile(tr.Root, "local2.txt", "2\n", "Second local commit")

		// Stage a rename + also modify it in worktree (2 RM -> 1 staged, 1 unstaged).
		tr.Git(tr.Root, "mv", "local1.txt", "local1-renamed.txt")
		if err := os.WriteFile(filepath.Join(tr.Root, "local1-renamed.txt"), []byte("1 modified\n"), 0o644); err != nil {
			t.Fatalf("modify renamed file: %v", err)
		}
		// Add an untracked file.
		if err := os.WriteFile(filepath.Join(tr.Root, "untracked.txt"), []byte("new\n"), 0o644); err != nil {
			t.Fatalf("write untracked file: %v", err)
		}

		st, err := git.GetStatus(ctx, tr.Root)
		if err != nil {
			t.Fatalf("GetStatus() failed: %v", err)
		}
		wantStatus := git.Status{
			Staged:      1,
			Unstaged:    1,
			Untracked:   1,
			HasUpstream: true,
			Ahead:       2,
			Behind:      1,
		}
		if st != wantStatus {
			t.Errorf("GetStatus() = %+v, want %+v", st, wantStatus)
		}

		c, err := git.LastCommit(ctx, tr.Root)
		if err != nil {
			t.Fatalf("LastCommit() failed: %v", err)
		}
		if c == nil {
			t.Fatal("LastCommit() = nil, want commit")
		}
		if c.Subject != "Second local commit" {
			t.Errorf("LastCommit().Subject = %q, want %q", c.Subject, "Second local commit")
		}
		if c.Time.Location() != time.UTC {
			t.Errorf("LastCommit().Time location = %v, want UTC", c.Time.Location())
		}
		if time.Since(c.Time) > time.Minute || time.Since(c.Time) < -time.Minute {
			t.Errorf("LastCommit().Time = %v, expected recent timestamp", c.Time)
		}
	})

	t.Run("gone upstream after remote delete and fetch --prune reports gone", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.AddBareRemote("origin")
		tr.Git(tr.Root, "push", "-u", "origin", "main")

		wtGone := tr.AddWorktree("wt-gone", "feat/gone")
		tr.Git(wtGone, "push", "-u", "origin", "feat/gone")

		before, err := git.GetStatus(ctx, wtGone)
		if err != nil {
			t.Fatalf("GetStatus(before prune): %v", err)
		}
		if !before.HasUpstream {
			t.Fatalf("expected HasUpstream=true before remote delete, got %+v", before)
		}

		tr.Git(tr.Root, "push", "origin", "--delete", "feat/gone")
		tr.Git(wtGone, "fetch", "--prune", "origin")

		after, err := git.GetStatus(ctx, wtGone)
		if err != nil {
			t.Fatalf("GetStatus(after prune): %v", err)
		}
		if !after.UpstreamGone || after.HasUpstream || after.Ahead != 0 || after.Behind != 0 {
			t.Errorf("GetStatus(gone upstream) = %+v, want only UpstreamGone", after)
		}
	})

	t.Run("outside git repo returns error", func(t *testing.T) {
		outside := t.TempDir()
		if _, err := git.GetStatus(ctx, outside); err == nil {
			t.Error("GetStatus(outside) = nil, want error")
		}
		if _, err := git.LastCommit(ctx, outside); err == nil {
			t.Error("LastCommit(outside) = nil, want error")
		}
	})
}
