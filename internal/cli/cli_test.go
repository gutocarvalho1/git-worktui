package cli_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/gutocarvalho1/git-wt/internal/cli"
	"github.com/gutocarvalho1/git-wt/internal/testrepo"
)

func TestRunList_FromMainAndLinkedWorktree(t *testing.T) {
	tr := testrepo.New(t)
	linked := tr.AddWorktree("wt-feat", "feat/ui")
	detached := tr.AddDetachedWorktree("wt-detached")
	locked := tr.AddWorktree("wt-locked", "locked-wt")
	tr.LockWorktree(locked, "")
	stale := tr.MakeStaleWorktree("wt-stale", "stale-wt")

	for _, tc := range []struct {
		name string
		wd   string
	}{
		{name: "main worktree", wd: tr.Root},
		{name: "linked worktree", wd: linked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cli.Run(context.Background(), []string{"list"}, tc.wd, &stdout, &stderr)
			if code != cli.ExitOK {
				t.Fatalf("exit code = %d, want %d (stderr: %s)", code, cli.ExitOK, stderr.String())
			}
			if stderr.Len() != 0 {
				t.Errorf("expected empty stderr, got %q", stderr.String())
			}

			out := stdout.String()
			lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
			if len(lines) != 6 {
				t.Fatalf("got %d lines, want 6 (header + 5 worktrees):\n%s", len(lines), out)
			}

			if !strings.Contains(lines[0], "BRANCH") || !strings.Contains(lines[0], "PATH") || !strings.Contains(lines[0], "FLAGS") {
				t.Errorf("unexpected header line: %q", lines[0])
			}

			wantRows := []struct {
				path   string
				branch string
				flag   string
			}{
				{path: tr.Root, branch: "main", flag: "main"},
				{path: linked, branch: "feat/ui", flag: ""},
				{path: detached, branch: "(detached)", flag: ""},
				{path: locked, branch: "locked-wt", flag: "locked"},
				{path: stale, branch: "stale-wt", flag: "prunable"},
			}

			for _, want := range wantRows {
				var matched string
				for _, line := range lines[1:] {
					if strings.Contains(line, want.path) {
						matched = line
						break
					}
				}
				if matched == "" {
					t.Errorf("missing row for path %q in output:\n%s", want.path, out)
					continue
				}
				if !strings.Contains(matched, want.branch) {
					t.Errorf("row %q does not contain branch %q", matched, want.branch)
				}
				if want.flag != "" && !strings.Contains(matched, want.flag) {
					t.Errorf("row %q does not contain flag %q", matched, want.flag)
				}
			}
		})
	}
}

func TestRunList_OutsideRepo(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := cli.Run(context.Background(), []string{"list"}, t.TempDir(), &stdout, &stderr)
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

func TestRun_UsageAndHelpExitCodes(t *testing.T) {
	wd := t.TempDir()

	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{name: "no args", args: nil, wantCode: cli.ExitUsage},
		{name: "unknown command", args: []string{"bogus"}, wantCode: cli.ExitUsage},
		{name: "unknown root flag", args: []string{"--nope"}, wantCode: cli.ExitUsage},
		{name: "unknown list flag", args: []string{"list", "--nope"}, wantCode: cli.ExitUsage},
		{name: "extra list arg", args: []string{"list", "extra"}, wantCode: cli.ExitUsage},
		{name: "help command", args: []string{"help"}, wantCode: cli.ExitOK},
		{name: "root -h", args: []string{"-h"}, wantCode: cli.ExitOK},
		{name: "list -h", args: []string{"list", "-h"}, wantCode: cli.ExitOK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cli.Run(context.Background(), tc.args, wd, &stdout, &stderr)
			if code != tc.wantCode {
				t.Errorf("Run(%v) = %d, want %d (stdout=%q stderr=%q)", tc.args, code, tc.wantCode, stdout.String(), stderr.String())
			}
			if tc.wantCode == cli.ExitUsage && stderr.Len() == 0 {
				t.Errorf("Run(%v) returned usage error with empty stderr", tc.args)
			}
		})
	}
}
