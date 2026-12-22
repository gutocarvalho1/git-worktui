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

func TestRunPath_Found(t *testing.T) {
	tr := testrepo.New(t)
	linked := tr.AddWorktree("wt-feat", "feat/x")
	spaced := tr.AddWorktree("wt with spaces", "fix/spaces")
	_ = tr.AddDetachedWorktree("wt-detached")

	nested := filepath.Join(linked, "sub", "dir")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}

	tests := []struct {
		name   string
		wd     string
		branch string
		want   string
	}{
		{name: "main from main", wd: tr.Root, branch: "main", want: tr.Root},
		{name: "linked slash branch from main", wd: tr.Root, branch: "feat/x", want: linked},
		{name: "main from linked subdir", wd: nested, branch: "main", want: tr.Root},
		{name: "path with spaces from linked", wd: linked, branch: "fix/spaces", want: spaced},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cli.Run(context.Background(), []string{"path", tc.branch}, tc.wd, &stdout, &stderr)
			if code != cli.ExitOK {
				t.Fatalf("exit code = %d, want %d (stderr: %q)", code, cli.ExitOK, stderr.String())
			}
			if stderr.Len() != 0 {
				t.Errorf("expected empty stderr, got %q", stderr.String())
			}
			wantOut := tc.want + "\n"
			if stdout.String() != wantOut {
				t.Errorf("stdout = %q, want %q", stdout.String(), wantOut)
			}
		})
	}
}

func TestRunPath_NotFound(t *testing.T) {
	tr := testrepo.New(t)
	_ = tr.AddDetachedWorktree("wt-detached")
	tr.Git(tr.Root, "branch", "unattached")

	for _, branch := range []string{"does-not-exist", "unattached", ""} {
		t.Run("branch="+branch, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cli.Run(context.Background(), []string{"path", branch}, tr.Root, &stdout, &stderr)
			if code != cli.ExitError {
				t.Fatalf("exit code = %d, want %d (stdout=%q stderr=%q)", code, cli.ExitError, stdout.String(), stderr.String())
			}
			if stdout.Len() != 0 {
				t.Errorf("expected empty stdout, got %q", stdout.String())
			}
			if stderr.Len() == 0 {
				t.Errorf("expected error message on stderr, got empty")
			}
		})
	}
}

func TestRunPath_OutsideRepo(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := cli.Run(context.Background(), []string{"path", "main"}, t.TempDir(), &stdout, &stderr)
	if code != cli.ExitError {
		t.Fatalf("exit code = %d, want %d", code, cli.ExitError)
	}
	if stdout.Len() != 0 {
		t.Errorf("expected empty stdout, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "not a git repository") {
		t.Errorf("stderr = %q, want message mentioning not a git repository", stderr.String())
	}
}

func TestRunPath_UsageAndHelp(t *testing.T) {
	wd := t.TempDir()

	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{name: "missing branch", args: []string{"path"}, wantCode: cli.ExitUsage},
		{name: "extra args", args: []string{"path", "main", "extra"}, wantCode: cli.ExitUsage},
		{name: "unknown flag", args: []string{"path", "--nope"}, wantCode: cli.ExitUsage},
		{name: "help flag", args: []string{"path", "-h"}, wantCode: cli.ExitOK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cli.Run(context.Background(), tc.args, wd, &stdout, &stderr)
			if code != tc.wantCode {
				t.Errorf("Run(%v) = %d, want %d (stdout=%q stderr=%q)", tc.args, code, tc.wantCode, stdout.String(), stderr.String())
			}
			if stdout.Len() != 0 {
				t.Errorf("Run(%v) expected empty stdout, got %q", tc.args, stdout.String())
			}
			if !strings.Contains(stderr.String(), "Usage: git worktui path <branch>") {
				t.Errorf("Run(%v) stderr = %q, want path usage message", tc.args, stderr.String())
			}
		})
	}
}
