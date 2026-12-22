package cli_test

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/gutocarvalho1/git-worktui/internal/cli"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

func TestRunPrune_DryRunAndPrune(t *testing.T) {
	ctx := context.Background()
	tr := testrepo.New(t)

	activePath := tr.AddWorktree("wt-active", "feat/active")
	lockedMissing := tr.AddWorktree("wt-locked-missing", "feat/locked-missing")
	tr.LockWorktree(lockedMissing, "offline")
	if err := os.RemoveAll(lockedMissing); err != nil {
		t.Fatalf("remove locked dir: %v", err)
	}
	staleBranch := tr.MakeStaleWorktree("wt-stale-branch", "feat/stale-branch")
	staleDetached := tr.AddDetachedWorktree("wt-stale-detached")
	if err := os.RemoveAll(staleDetached); err != nil {
		t.Fatalf("remove detached dir: %v", err)
	}

	// 1. --dry-run lists stale worktrees without pruning them.
	var stdout, stderr bytes.Buffer
	code := cli.Run(ctx, []string{"prune", "--dry-run"}, tr.Root, &stdout, &stderr)
	if code != cli.ExitOK {
		t.Fatalf("prune --dry-run exit code = %d, want %d (stderr: %s)", code, cli.ExitOK, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("expected empty stderr, got %q", stderr.String())
	}
	dryOut := stdout.String()
	lines := strings.Split(strings.TrimRight(dryOut, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("prune --dry-run printed %d lines, want 2:\n%s", len(lines), dryOut)
	}
	if !strings.Contains(dryOut, staleBranch) || !strings.Contains(dryOut, "feat/stale-branch") {
		t.Errorf("dry-run output missing stale branch worktree %q:\n%s", staleBranch, dryOut)
	}
	if !strings.Contains(dryOut, staleDetached) || !strings.Contains(dryOut, "(detached)") {
		t.Errorf("dry-run output missing stale detached worktree %q:\n%s", staleDetached, dryOut)
	}
	if strings.Contains(dryOut, activePath) || strings.Contains(dryOut, tr.Root) || strings.Contains(dryOut, lockedMissing) {
		t.Errorf("dry-run output unexpectedly included non-stale worktree:\n%s", dryOut)
	}

	// Confirm stale worktrees are still listed after --dry-run.
	stdout.Reset()
	stderr.Reset()
	code = cli.Run(ctx, []string{"list"}, tr.Root, &stdout, &stderr)
	if code != cli.ExitOK {
		t.Fatalf("list after dry-run: code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), staleBranch) || !strings.Contains(stdout.String(), staleDetached) {
		t.Errorf("dry-run pruned stale worktrees unexpectedly:\n%s", stdout.String())
	}

	// 2. Real prune (invoked from linked worktree) lists stale worktrees and prunes them.
	stdout.Reset()
	stderr.Reset()
	code = cli.Run(ctx, []string{"prune"}, activePath, &stdout, &stderr)
	if code != cli.ExitOK {
		t.Fatalf("prune exit code = %d, want %d (stderr: %s)", code, cli.ExitOK, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("expected empty stderr, got %q", stderr.String())
	}
	if stdout.String() != dryOut {
		t.Errorf("prune stdout = %q, want same listing as dry-run %q", stdout.String(), dryOut)
	}

	// Confirm stale worktrees are gone, while existing and locked worktrees remain untouched.
	stdout.Reset()
	stderr.Reset()
	code = cli.Run(ctx, []string{"list"}, tr.Root, &stdout, &stderr)
	if code != cli.ExitOK {
		t.Fatalf("list after prune: code=%d stderr=%s", code, stderr.String())
	}
	listOut := stdout.String()
	if strings.Contains(listOut, staleBranch) || strings.Contains(listOut, staleDetached) {
		t.Errorf("stale worktrees still present after prune:\n%s", listOut)
	}
	if !strings.Contains(listOut, tr.Root) || !strings.Contains(listOut, activePath) || !strings.Contains(listOut, lockedMissing) {
		t.Errorf("non-stale worktrees missing after prune:\n%s", listOut)
	}
	if _, err := os.Stat(activePath); err != nil {
		t.Errorf("active worktree dir %q affected by prune: %v", activePath, err)
	}

	// 3. Second prune with no stale worktrees outputs nothing and exits 0.
	stdout.Reset()
	stderr.Reset()
	code = cli.Run(ctx, []string{"prune"}, tr.Root, &stdout, &stderr)
	if code != cli.ExitOK {
		t.Fatalf("second prune exit code = %d, want %d (stderr: %s)", code, cli.ExitOK, stderr.String())
	}
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Errorf("expected empty stdout/stderr when nothing to prune, got stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
}

func TestRunPrune_OutsideRepoAndUsage(t *testing.T) {
	ctx := context.Background()
	wd := t.TempDir()

	for _, args := range [][]string{{"prune"}, {"prune", "--dry-run"}} {
		var stdout, stderr bytes.Buffer
		code := cli.Run(ctx, args, wd, &stdout, &stderr)
		if code != cli.ExitError {
			t.Fatalf("Run(%v) outside repo = %d, want %d", args, code, cli.ExitError)
		}
		if stdout.Len() != 0 {
			t.Errorf("Run(%v) expected empty stdout, got %q", args, stdout.String())
		}
		if !strings.Contains(stderr.String(), "not a git repository") {
			t.Errorf("Run(%v) stderr = %q, want not a git repository", args, stderr.String())
		}
	}

	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{name: "extra arg", args: []string{"prune", "extra"}, wantCode: cli.ExitUsage},
		{name: "unknown flag", args: []string{"prune", "--nope"}, wantCode: cli.ExitUsage},
		{name: "prune -h", args: []string{"prune", "-h"}, wantCode: cli.ExitOK},
		{name: "prune --help", args: []string{"prune", "--help"}, wantCode: cli.ExitOK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cli.Run(ctx, tc.args, wd, &stdout, &stderr)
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
