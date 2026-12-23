package cli_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gutocarvalho1/git-worktui/internal/cli"
	"github.com/gutocarvalho1/git-worktui/internal/git"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

func TestRunRm_TargetsAndFlagPositions(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)

	wtBranch := tr.AddWorktree("wt-branch", "feat/branch")
	wtAbs := tr.AddWorktree("wt-abs", "feat/abs")
	wtRel := tr.AddWorktree("wt-rel", "feat/rel")
	wtBefore := tr.AddWorktree("wt-before", "feat/before")
	wtAfter := tr.AddWorktree("wt-after", "feat/after")
	wtMixed := tr.AddWorktree("wt-mixed", "feat/mixed")
	wtDash := tr.AddWorktree("wt-dash", "feat/dash")

	writeCLIFile(t, wtBefore, "dirty.txt", "dirty\n")
	writeCLIFile(t, wtAfter, "dirty.txt", "dirty\n")
	writeCLIFile(t, wtMixed, "dirty.txt", "dirty\n")

	subDir := filepath.Join(tr.Root, "nested", "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir subdir: %v", err)
	}

	tests := []struct {
		name           string
		wd             string
		args           []string
		wtPath         string
		branch         string
		wantBranchGone bool
	}{
		{
			name:           "remove by branch name",
			wd:             tr.Root,
			args:           []string{"rm", "feat/branch"},
			wtPath:         wtBranch,
			branch:         "feat/branch",
			wantBranchGone: false,
		},
		{
			name:           "remove by absolute path",
			wd:             tr.Root,
			args:           []string{"rm", wtAbs},
			wtPath:         wtAbs,
			branch:         "feat/abs",
			wantBranchGone: false,
		},
		{
			name:           "remove by relative path from subdir",
			wd:             subDir,
			args:           []string{"rm", "../../../wt-rel"},
			wtPath:         wtRel,
			branch:         "feat/rel",
			wantBranchGone: false,
		},
		{
			name:           "flags before target",
			wd:             tr.Root,
			args:           []string{"rm", "--force", "--delete-branch", "feat/before"},
			wtPath:         wtBefore,
			branch:         "feat/before",
			wantBranchGone: true,
		},
		{
			name:           "flags after target",
			wd:             tr.Root,
			args:           []string{"rm", "feat/after", "--delete-branch", "--force"},
			wtPath:         wtAfter,
			branch:         "feat/after",
			wantBranchGone: true,
		},
		{
			name:           "interspersed flags with equals syntax",
			wd:             tr.Root,
			args:           []string{"rm", "--force=true", "feat/mixed", "--delete-branch=false"},
			wtPath:         wtMixed,
			branch:         "feat/mixed",
			wantBranchGone: false,
		},
		{
			name:           "double dash separator before target",
			wd:             tr.Root,
			args:           []string{"rm", "--", "feat/dash"},
			wtPath:         wtDash,
			branch:         "feat/dash",
			wantBranchGone: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cli.Run(ctx, tc.args, tc.wd, &stdout, &stderr)
			if code != cli.ExitOK {
				t.Fatalf("Run(%v) = %d, want %d (stderr: %s)", tc.args, code, cli.ExitOK, stderr.String())
			}
			wantPrefix := ""
			if tc.wantBranchGone {
				wantPrefix = "Deleted branch " + tc.branch + " (was "
			}
			if got := stdout.String(); !strings.HasPrefix(got, wantPrefix) || (wantPrefix == "" && got != "") {
				t.Errorf("stdout = %q, want prefix %q", got, wantPrefix)
			}
			if stderr.Len() != 0 {
				t.Errorf("expected empty stderr, got %q", stderr.String())
			}
			if _, err := os.Stat(tc.wtPath); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("worktree %q still exists after rm: %v", tc.wtPath, err)
			}
			exists, err := git.LocalBranchExists(ctx, tr.Root, tc.branch)
			if err != nil {
				t.Fatalf("LocalBranchExists(%s): %v", tc.branch, err)
			}
			if exists == tc.wantBranchGone {
				t.Errorf("branch %q exists=%v, wantBranchGone=%v", tc.branch, exists, tc.wantBranchGone)
			}
		})
	}
}

func TestRunRm_SafetyGuards(t *testing.T) {
	ctx := context.Background()

	t.Run("refuses main worktree with and without --force", func(t *testing.T) {
		tr := testrepo.New(t)

		for _, args := range [][]string{
			{"rm", "main"},
			{"rm", "--force", "main"},
			{"rm", tr.Root, "--force"},
		} {
			var stdout, stderr bytes.Buffer
			code := cli.Run(ctx, args, tr.Root, &stdout, &stderr)
			if code != cli.ExitError {
				t.Fatalf("Run(%v) = %d, want %d", args, code, cli.ExitError)
			}
			if stdout.Len() != 0 {
				t.Errorf("expected empty stdout, got %q", stdout.String())
			}
			if !strings.Contains(strings.ToLower(stderr.String()), "main worktree") {
				t.Errorf("stderr = %q, want message mentioning main worktree", stderr.String())
			}
		}
		if _, err := os.Stat(tr.Root); err != nil {
			t.Errorf("main worktree should still exist: %v", err)
		}
	})

	t.Run("refuses locked worktree with and without --force and says git worktree unlock", func(t *testing.T) {
		tr := testrepo.New(t)
		locked := tr.AddWorktree("wt-locked", "feat/locked")
		tr.LockWorktree(locked, "mounted drive")

		for _, args := range [][]string{
			{"rm", "feat/locked"},
			{"rm", "feat/locked", "--force"},
		} {
			var stdout, stderr bytes.Buffer
			code := cli.Run(ctx, args, tr.Root, &stdout, &stderr)
			if code != cli.ExitError {
				t.Fatalf("Run(%v) = %d, want %d", args, code, cli.ExitError)
			}
			if stdout.Len() != 0 {
				t.Errorf("expected empty stdout, got %q", stdout.String())
			}
			if !strings.Contains(stderr.String(), "git worktree unlock") {
				t.Errorf("stderr = %q, want message saying 'git worktree unlock'", stderr.String())
			}
		}
		if _, err := os.Stat(locked); err != nil {
			t.Errorf("locked worktree should still exist: %v", err)
		}
	})

	t.Run("refuses dirty worktree without --force and succeeds with --force", func(t *testing.T) {
		cases := []struct {
			name      string
			makeDirty func(t *testing.T, tr *testrepo.Repo, wtPath string)
		}{
			{
				name: "staged",
				makeDirty: func(t *testing.T, tr *testrepo.Repo, wtPath string) {
					writeCLIFile(t, wtPath, "staged.txt", "s\n")
					tr.Git(wtPath, "add", "staged.txt")
				},
			},
			{
				name: "unstaged",
				makeDirty: func(t *testing.T, tr *testrepo.Repo, wtPath string) {
					writeCLIFile(t, wtPath, "README.md", "edited\n")
				},
			},
			{
				name: "untracked",
				makeDirty: func(t *testing.T, tr *testrepo.Repo, wtPath string) {
					writeCLIFile(t, wtPath, "untracked.txt", "u\n")
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				tr := testrepo.New(t)
				wtPath := tr.AddWorktree("wt-dirty", "feat/dirty")
				tc.makeDirty(t, tr, wtPath)

				var stdout, stderr bytes.Buffer
				code := cli.Run(ctx, []string{"rm", "feat/dirty"}, tr.Root, &stdout, &stderr)
				if code != cli.ExitError {
					t.Fatalf("dirty rm without --force: code=%d, want %d", code, cli.ExitError)
				}
				if stdout.Len() != 0 {
					t.Errorf("expected empty stdout, got %q", stdout.String())
				}
				if !strings.Contains(stderr.String(), "--force") {
					t.Errorf("stderr = %q, want message suggesting --force", stderr.String())
				}
				if _, err := os.Stat(wtPath); err != nil {
					t.Errorf("dirty worktree should still exist: %v", err)
				}

				stdout.Reset()
				stderr.Reset()
				code = cli.Run(ctx, []string{"rm", "feat/dirty", "--force"}, tr.Root, &stdout, &stderr)
				if code != cli.ExitOK {
					t.Fatalf("dirty rm with --force: code=%d, want %d (stderr: %s)", code, cli.ExitOK, stderr.String())
				}
				if stdout.Len() != 0 || stderr.Len() != 0 {
					t.Errorf("expected empty stdout/stderr, got stdout=%q stderr=%q", stdout.String(), stderr.String())
				}
				if _, err := os.Stat(wtPath); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("dirty worktree still exists after --force: %v", err)
				}
			})
		}
	})

	t.Run("outside git repository exits 1", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := cli.Run(ctx, []string{"rm", "feat/x"}, t.TempDir(), &stdout, &stderr)
		if code != cli.ExitError {
			t.Fatalf("outside repo: code=%d, want %d", code, cli.ExitError)
		}
		if stdout.Len() != 0 {
			t.Errorf("expected empty stdout, got %q", stdout.String())
		}
		if !strings.Contains(stderr.String(), "not a git repository") {
			t.Errorf("stderr = %q, want message mentioning not a git repository", stderr.String())
		}
	})
}

func TestRunRm_DeleteBranch(t *testing.T) {
	ctx := context.Background()

	t.Run("merged branch removes worktree and deletes branch with exit 0", func(t *testing.T) {
		tr := testrepo.New(t)
		wtPath := tr.AddWorktree("wt-merged", "feat/merged")
		tr.CommitFile(wtPath, "done.txt", "done\n", "Finish feature")
		tr.Git(tr.Root, "merge", "--no-ff", "-m", "Merge feat/merged", "feat/merged")
		sha := tr.Git(wtPath, "rev-parse", "--short", "HEAD")

		var stdout, stderr bytes.Buffer
		code := cli.Run(ctx, []string{"rm", "feat/merged", "--delete-branch"}, tr.Root, &stdout, &stderr)
		if code != cli.ExitOK {
			t.Fatalf("code=%d, want %d (stderr: %s)", code, cli.ExitOK, stderr.String())
		}
		want := "Deleted branch feat/merged (was " + sha + ")\n"
		if stdout.String() != want || stderr.Len() != 0 {
			t.Errorf("stdout=%q stderr=%q, want stdout=%q and empty stderr", stdout.String(), stderr.String(), want)
		}
		if _, err := os.Stat(wtPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("worktree %q still exists", wtPath)
		}
		if exists, err := git.LocalBranchExists(ctx, tr.Root, "feat/merged"); err != nil || exists {
			t.Errorf("merged branch should be deleted (exists=%v, err=%v)", exists, err)
		}
	})

	t.Run("unmerged branch leaves worktree removed, keeps branch, prints git refusal on stderr, and exits 1", func(t *testing.T) {
		tr := testrepo.New(t)
		wtPath := tr.AddWorktree("wt-unmerged", "feat/unmerged")
		tr.CommitFile(wtPath, "wip.txt", "wip\n", "Unmerged work")

		var stdout, stderr bytes.Buffer
		code := cli.Run(ctx, []string{"rm", "feat/unmerged", "--delete-branch"}, tr.Root, &stdout, &stderr)
		if code != cli.ExitError {
			t.Fatalf("code=%d, want %d (stdout=%q stderr=%q)", code, cli.ExitError, stdout.String(), stderr.String())
		}
		if stdout.Len() != 0 {
			t.Errorf("expected empty stdout, got %q", stdout.String())
		}
		if !strings.Contains(strings.ToLower(stderr.String()), "not fully merged") {
			t.Errorf("stderr = %q, want git refusal mentioning 'not fully merged'", stderr.String())
		}
		if _, err := os.Stat(wtPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("worktree %q should remain removed even though branch delete failed: %v", wtPath, err)
		}
		if exists, err := git.LocalBranchExists(ctx, tr.Root, "feat/unmerged"); err != nil || !exists {
			t.Errorf("unmerged branch must still exist (exists=%v, err=%v)", exists, err)
		}
	})
}

func TestRunRm_UsageAndHelpExitCodes(t *testing.T) {
	wd := t.TempDir()

	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{name: "missing target", args: []string{"rm"}, wantCode: cli.ExitUsage},
		{name: "extra positional arg", args: []string{"rm", "foo", "bar"}, wantCode: cli.ExitUsage},
		{name: "unknown flag before target", args: []string{"rm", "--nope", "foo"}, wantCode: cli.ExitUsage},
		{name: "unknown flag after target", args: []string{"rm", "foo", "--nope"}, wantCode: cli.ExitUsage},
		{name: "empty target", args: []string{"rm", ""}, wantCode: cli.ExitUsage},
		{name: "invalid --force value", args: []string{"rm", "--force=bogus", "foo"}, wantCode: cli.ExitUsage},
		{name: "invalid --delete-branch value", args: []string{"rm", "foo", "--delete-branch=bogus"}, wantCode: cli.ExitUsage},
		{name: "rm -h", args: []string{"rm", "-h"}, wantCode: cli.ExitOK},
		{name: "rm --help", args: []string{"rm", "--help"}, wantCode: cli.ExitOK},
		{name: "rm foo -h", args: []string{"rm", "foo", "-h"}, wantCode: cli.ExitOK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cli.Run(context.Background(), tc.args, wd, &stdout, &stderr)
			if code != tc.wantCode {
				t.Errorf("Run(%v) = %d, want %d (stdout=%q stderr=%q)", tc.args, code, tc.wantCode, stdout.String(), stderr.String())
			}
			if stdout.Len() != 0 {
				t.Errorf("Run(%v) wrote unexpected stdout: %q", tc.args, stdout.String())
			}
			if stderr.Len() == 0 {
				t.Errorf("Run(%v) expected usage or error output on stderr", tc.args)
			}
		})
	}

	t.Run("root help lists rm and prune", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := cli.Run(context.Background(), []string{"help"}, wd, &stdout, &stderr)
		if code != cli.ExitOK {
			t.Fatalf("help exit code = %d, want %d", code, cli.ExitOK)
		}
		for _, cmd := range []string{"rm", "prune"} {
			if !strings.Contains(stdout.String(), cmd) {
				t.Errorf("root help missing %q:\n%s", cmd, stdout.String())
			}
		}
	})
}
