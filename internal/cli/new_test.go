package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gutocarvalho1/git-worktui/internal/cli"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

func TestRunNew_FlagPositionsAndStdoutContract(t *testing.T) {
	tr := testrepo.New(t)
	tr.Git(tr.Root, "checkout", "-b", "release")
	releaseSHA := tr.CommitFile(tr.Root, "release.txt", "v1\n", "Release commit")
	tr.Git(tr.Root, "checkout", "main")

	subDir := filepath.Join(tr.Root, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir sub: %v", err)
	}

	tests := []struct {
		name     string
		wd       string
		args     []string
		wantPath string
		wantBr   string
		wantSHA  string
	}{
		{
			name:     "flags after branch",
			wd:       tr.Root,
			args:     []string{"new", "feat/after", "--base", "release", "--path", filepath.Join(tr.BaseDir, "wt-after")},
			wantPath: filepath.Join(tr.BaseDir, "wt-after"),
			wantBr:   "feat/after",
			wantSHA:  releaseSHA,
		},
		{
			name:     "flags before branch",
			wd:       tr.Root,
			args:     []string{"new", "--base", "release", "--path", filepath.Join(tr.BaseDir, "wt-before"), "feat/before"},
			wantPath: filepath.Join(tr.BaseDir, "wt-before"),
			wantBr:   "feat/before",
			wantSHA:  releaseSHA,
		},
		{
			name:     "interspersed flags with equals syntax",
			wd:       tr.Root,
			args:     []string{"new", "--base=release", "feat/mixed", "--path=" + filepath.Join(tr.BaseDir, "wt-mixed")},
			wantPath: filepath.Join(tr.BaseDir, "wt-mixed"),
			wantBr:   "feat/mixed",
			wantSHA:  releaseSHA,
		},
		{
			name:     "relative --path resolves against working directory",
			wd:       subDir,
			args:     []string{"new", "feat/rel-path", "--path", "../../wt-rel"},
			wantPath: filepath.Clean(filepath.Join(subDir, "../../wt-rel")),
			wantBr:   "feat/rel-path",
			wantSHA:  tr.Git(tr.Root, "rev-parse", "main"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cli.Run(context.Background(), tc.args, tc.wd, &stdout, &stderr)
			if code != cli.ExitOK {
				t.Fatalf("Run(%v) = %d, want %d (stderr: %s)", tc.args, code, cli.ExitOK, stderr.String())
			}
			if stderr.Len() != 0 {
				t.Errorf("expected empty stderr, got %q", stderr.String())
			}
			if stdout.String() != tc.wantPath+"\n" {
				t.Errorf("stdout = %q, want %q", stdout.String(), tc.wantPath+"\n")
			}
			if got := tr.Git(tc.wantPath, "rev-parse", "--abbrev-ref", "HEAD"); got != tc.wantBr {
				t.Errorf("branch = %q, want %q", got, tc.wantBr)
			}
			if got := tr.Git(tc.wantPath, "rev-parse", "HEAD"); got != tc.wantSHA {
				t.Errorf("HEAD = %s, want %s", got, tc.wantSHA)
			}
		})
	}
}

func TestRunNew_BranchCasesAndOverrides(t *testing.T) {
	t.Run("existing local branch, unique remote branch, ambiguous remote branch, and worktui.dir override", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.AddBareRemote("origin")
		tr.AddBareRemote("upstream")
		tr.Git(tr.Root, "push", "-u", "origin", "main")
		tr.Git(tr.Root, "push", "upstream", "main")

		// Existing local branch.
		tr.Git(tr.Root, "checkout", "-b", "feat/local")
		localSHA := tr.CommitFile(tr.Root, "local.txt", "local\n", "Local commit")
		tr.Git(tr.Root, "checkout", "main")

		// Unique remote-only branch.
		remoteSHA := tr.PushRemoteOnlyBranch("feat/remote", "origin")

		// Ambiguous branch on two remotes.
		ambigSHA := tr.PushRemoteOnlyBranch("feat/ambig", "origin", "upstream")

		// Configure worktui.dir override (relative to main worktree).
		tr.Git(tr.Root, "config", "worktui.dir", "../custom-wt-home")
		wantHome := filepath.Clean(filepath.Join(tr.Root, "../custom-wt-home"))

		// 1. Existing local branch.
		var stdout, stderr bytes.Buffer
		code := cli.Run(context.Background(), []string{"new", "feat/local"}, tr.Root, &stdout, &stderr)
		wantLocalPath := filepath.Join(wantHome, "feat-local")
		if code != cli.ExitOK || stdout.String() != wantLocalPath+"\n" || stderr.Len() != 0 {
			t.Fatalf("existing local: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		if got := tr.Git(wantLocalPath, "rev-parse", "HEAD"); got != localSHA {
			t.Errorf("local branch HEAD = %s, want %s", got, localSHA)
		}

		// 2. Unique remote-only branch (invoked from the linked worktree!).
		stdout.Reset()
		stderr.Reset()
		code = cli.Run(context.Background(), []string{"new", "feat/remote"}, wantLocalPath, &stdout, &stderr)
		wantRemotePath := filepath.Join(wantHome, "feat-remote")
		if code != cli.ExitOK || stdout.String() != wantRemotePath+"\n" || stderr.Len() != 0 {
			t.Fatalf("remote unique: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		if got := tr.Git(wantRemotePath, "rev-parse", "HEAD"); got != remoteSHA {
			t.Errorf("remote branch HEAD = %s, want %s", got, remoteSHA)
		}
		if got := tr.Git(wantRemotePath, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); got != "origin/feat/remote" {
			t.Errorf("remote branch upstream = %q, want %q", got, "origin/feat/remote")
		}

		// 3. Ambiguous remote branch exits 1 with empty stdout and clear stderr.
		stdout.Reset()
		stderr.Reset()
		code = cli.Run(context.Background(), []string{"new", "feat/ambig"}, tr.Root, &stdout, &stderr)
		if code != cli.ExitError {
			t.Fatalf("ambiguous remote: code=%d, want %d (stdout=%q stderr=%q)", code, cli.ExitError, stdout.String(), stderr.String())
		}
		if stdout.Len() != 0 {
			t.Errorf("ambiguous remote expected empty stdout, got %q", stdout.String())
		}
		if !strings.Contains(stderr.String(), "origin/feat/ambig") || !strings.Contains(stderr.String(), "upstream/feat/ambig") {
			t.Errorf("ambiguous stderr %q should list both remote refs", stderr.String())
		}

		// 4. Ambiguous remote branch disambiguated with --base succeeds.
		stdout.Reset()
		stderr.Reset()
		code = cli.Run(context.Background(), []string{"new", "feat/ambig", "--base", "origin/feat/ambig"}, tr.Root, &stdout, &stderr)
		wantAmbigPath := filepath.Join(wantHome, "feat-ambig")
		if code != cli.ExitOK || stdout.String() != wantAmbigPath+"\n" || stderr.Len() != 0 {
			t.Fatalf("disambiguated remote: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		if got := tr.Git(wantAmbigPath, "rev-parse", "HEAD"); got != ambigSHA {
			t.Errorf("disambiguated HEAD = %s, want %s", got, ambigSHA)
		}
	})

	t.Run("slug collision and branch already checked out", func(t *testing.T) {
		tr := testrepo.New(t)

		var stdout, stderr bytes.Buffer
		code := cli.Run(context.Background(), []string{"new", "feat/x"}, tr.Root, &stdout, &stderr)
		wantPath := filepath.Join(filepath.Dir(tr.Root), filepath.Base(tr.Root)+".worktrees", "feat-x")
		if code != cli.ExitOK || stdout.String() != wantPath+"\n" {
			t.Fatalf("first feat/x: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}

		// Slug collision: feat-x maps to the same directory as feat/x.
		stdout.Reset()
		stderr.Reset()
		code = cli.Run(context.Background(), []string{"new", "feat-x"}, tr.Root, &stdout, &stderr)
		if code != cli.ExitError {
			t.Fatalf("slug collision: code=%d, want %d", code, cli.ExitError)
		}
		if stdout.Len() != 0 {
			t.Errorf("slug collision expected empty stdout, got %q", stdout.String())
		}
		if !strings.Contains(stderr.String(), wantPath) || !strings.Contains(stderr.String(), "--path") {
			t.Errorf("slug collision stderr = %q, want path %q and --path hint", stderr.String(), wantPath)
		}

		// Branch already checked out: feat/x is already checked out at wantPath.
		stdout.Reset()
		stderr.Reset()
		code = cli.Run(context.Background(), []string{"new", "feat/x"}, tr.Root, &stdout, &stderr)
		if code != cli.ExitError {
			t.Fatalf("checked out branch: code=%d, want %d", code, cli.ExitError)
		}
		if stdout.Len() != 0 {
			t.Errorf("checked out branch expected empty stdout, got %q", stdout.String())
		}
		if !strings.Contains(stderr.String(), wantPath) {
			t.Errorf("checked out branch stderr = %q, want existing path %q", stderr.String(), wantPath)
		}
	})

	t.Run("no base branch exits 1 and tells user to set worktui.base", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.Git(tr.Root, "branch", "-m", "main", "trunk")

		var stdout, stderr bytes.Buffer
		code := cli.Run(context.Background(), []string{"new", "feat/x"}, tr.Root, &stdout, &stderr)
		if code != cli.ExitError {
			t.Fatalf("no base branch: code=%d, want %d", code, cli.ExitError)
		}
		if stdout.Len() != 0 {
			t.Errorf("expected empty stdout, got %q", stdout.String())
		}
		if !strings.Contains(stderr.String(), "worktui.base") {
			t.Errorf("stderr = %q, want message mentioning worktui.base", stderr.String())
		}
	})

	t.Run("outside git repository exits 1", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := cli.Run(context.Background(), []string{"new", "feat/x"}, t.TempDir(), &stdout, &stderr)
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

func TestRunNew_UsageAndHelpExitCodes(t *testing.T) {
	wd := t.TempDir()

	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{name: "missing branch", args: []string{"new"}, wantCode: cli.ExitUsage},
		{name: "extra positional arg", args: []string{"new", "foo", "bar"}, wantCode: cli.ExitUsage},
		{name: "unknown flag before branch", args: []string{"new", "--nope", "foo"}, wantCode: cli.ExitUsage},
		{name: "unknown flag after branch", args: []string{"new", "foo", "--nope"}, wantCode: cli.ExitUsage},
		{name: "missing --base value", args: []string{"new", "foo", "--base"}, wantCode: cli.ExitUsage},
		{name: "missing --path value", args: []string{"new", "foo", "--path"}, wantCode: cli.ExitUsage},
		{name: "empty branch name", args: []string{"new", ""}, wantCode: cli.ExitUsage},
		{name: "empty --base value", args: []string{"new", "foo", "--base="}, wantCode: cli.ExitUsage},
		{name: "empty --path value", args: []string{"new", "foo", "--path="}, wantCode: cli.ExitUsage},
		{name: "new -h", args: []string{"new", "-h"}, wantCode: cli.ExitOK},
		{name: "new --help", args: []string{"new", "--help"}, wantCode: cli.ExitOK},
		{name: "new foo -h", args: []string{"new", "foo", "-h"}, wantCode: cli.ExitOK},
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
}
