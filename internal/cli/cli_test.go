package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gutocarvalho1/git-worktui/internal/cli"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

func writeCLIFile(t *testing.T, dir, relPath, content string) {
	t.Helper()
	full := filepath.Join(dir, relPath)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}

func addCLIBareRemote(t *testing.T, tr *testrepo.Repo, name string) string {
	t.Helper()
	remoteDir := filepath.Join(tr.BaseDir, name+".git")
	if err := os.MkdirAll(remoteDir, 0o755); err != nil {
		t.Fatalf("mkdir bare remote: %v", err)
	}
	tr.Git(remoteDir, "init", "--bare", "-b", "main")
	tr.Git(tr.Root, "remote", "add", name, remoteDir)
	return remoteDir
}

func commitWithTime(t *testing.T, dir, relPath, content, message string, when time.Time) {
	t.Helper()
	writeCLIFile(t, dir, relPath, content)

	addCmd := exec.Command("git", "add", relPath)
	addCmd.Dir = dir
	if out, err := addCmd.CombinedOutput(); err != nil {
		t.Fatalf("git add failed: %v\n%s", err, out)
	}

	ts := when.UTC().Format(time.RFC3339)
	commitCmd := exec.Command("git", "commit", "-m", message)
	commitCmd.Dir = dir
	commitCmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+ts, "GIT_COMMITTER_DATE="+ts)
	if out, err := commitCmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit failed: %v\n%s", err, out)
	}
}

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

			for _, col := range []string{"BRANCH", "PATH", "STATUS", "BASE", "UPSTREAM", "LAST COMMIT", "FLAGS"} {
				if !strings.Contains(lines[0], col) {
					t.Errorf("header %q missing column %q", lines[0], col)
				}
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
				{path: stale, branch: "stale-wt", flag: "stale"},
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

func TestRunList_BaseAndGoneUpstream(t *testing.T) {
	tr := testrepo.New(t)
	addCLIBareRemote(t, tr, "origin")
	tr.Git(tr.Root, "push", "origin", "main")

	landed := tr.AddWorktree("wt-landed", "feat/landed")
	tr.CommitFile(landed, "landed.txt", "a\n", "Landed work")
	tr.Git(landed, "push", "-u", "origin", "feat/landed")
	tr.Git(tr.Root, "merge", "--squash", "feat/landed")
	tr.Git(tr.Root, "commit", "-m", "Squash feat/landed")
	tr.Git(tr.Root, "push", "origin", "--delete", "feat/landed")

	open := tr.AddWorktree("wt-open", "feat/open")
	tr.CommitFile(open, "open.txt", "a\n", "Open work")
	tr.AddWorktree("wt-empty", "feat/empty")

	run := func(args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := cli.Run(context.Background(), args, tr.Root, &stdout, &stderr); code != cli.ExitOK {
			t.Fatalf("exit code = %d, want %d (stderr: %s)", code, cli.ExitOK, stderr.String())
		}
		return stdout.String()
	}

	table := run("list")
	for branch, want := range map[string][]string{
		"main ":       {" - "},
		"feat/landed": {" landed ", " gone "},
		"feat/open":   {" ↑1 ↓0 ", " no upstream "},
		"feat/empty":  {" empty "},
	} {
		var row string
		for _, line := range strings.Split(table, "\n") {
			if strings.HasPrefix(line, branch) {
				row = line
			}
		}
		for _, cell := range want {
			if !strings.Contains(row, cell) {
				t.Errorf("row of %q = %q, want %q in it\n%s", branch, row, cell, table)
			}
		}
	}

	var entries []struct {
		Branch       string `json:"branch"`
		Ahead        int    `json:"ahead"`
		HasUpstream  bool   `json:"hasUpstream"`
		UpstreamGone bool   `json:"upstreamGone"`
		Base         string `json:"base"`
		BaseAhead    int    `json:"baseAhead"`
		BaseBehind   int    `json:"baseBehind"`
		Landed       bool   `json:"landed"`
		Empty        bool   `json:"empty"`
	}
	if err := json.Unmarshal([]byte(run("list", "--json")), &entries); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for _, e := range entries {
		if e.Branch != "feat/landed" {
			continue
		}
		if !e.UpstreamGone || e.HasUpstream || e.Ahead != 0 || e.Base != "main" ||
			e.BaseAhead != 1 || e.BaseBehind != 1 || !e.Landed || e.Empty {
			t.Errorf("unexpected landed JSON entry: %+v", e)
		}
	}
}

func TestRunList_StatusColumns(t *testing.T) {
	tr := testrepo.New(t)
	addCLIBareRemote(t, tr, "origin")
	tr.Git(tr.Root, "push", "-u", "origin", "main")

	// Dirty worktree with ahead/behind and an older commit (3 days ago).
	wtDirty := tr.AddWorktree("wt-dirty", "feat/dirty")
	tr.Git(wtDirty, "push", "-u", "origin", "feat/dirty")
	wtPusher := tr.AddWorktree("wt-pusher", "pusher")
	tr.CommitFile(wtPusher, "remote.txt", "remote\n", "Remote commit")
	tr.Git(wtPusher, "push", "origin", "pusher:feat/dirty")
	tr.Git(wtDirty, "fetch", "origin")

	commitWithTime(t, wtDirty, "work.txt", "work\n", "Implement status column", time.Now().Add(-72*time.Hour))
	writeCLIFile(t, wtDirty, "staged.txt", "s\n")
	tr.Git(wtDirty, "add", "staged.txt")
	writeCLIFile(t, wtDirty, "work.txt", "work modified\n")
	writeCLIFile(t, wtDirty, "new1.txt", "u1\n")
	writeCLIFile(t, wtDirty, "new2.txt", "u2\n")

	// Local branch with no upstream.
	wtLocal := tr.AddWorktree("wt-local", "feat/local")

	// Stale worktree.
	wtStale := tr.MakeStaleWorktree("wt-stale", "feat/stale")

	var stdout, stderr bytes.Buffer
	code := cli.Run(context.Background(), []string{"list"}, tr.Root, &stdout, &stderr)
	if code != cli.ExitOK {
		t.Fatalf("exit code = %d, want %d (stderr: %s)", code, cli.ExitOK, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("expected empty stderr, got %q", stderr.String())
	}

	out := stdout.String()
	findRow := func(path string) string {
		for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n")[1:] {
			if strings.Contains(line, path) {
				return line
			}
		}
		t.Fatalf("missing row for %q in:\n%s", path, out)
		return ""
	}

	mainRow := findRow(tr.Root)
	for _, want := range []string{"main", "clean", "up to date", "Initial commit"} {
		if !strings.Contains(mainRow, want) {
			t.Errorf("main row %q missing %q", mainRow, want)
		}
	}

	dirtyRow := findRow(wtDirty)
	for _, want := range []string{"feat/dirty", "+1 ~1 ?2", "↑1 ↓1", "3d ago Implement status column"} {
		if !strings.Contains(dirtyRow, want) {
			t.Errorf("dirty row %q missing %q", dirtyRow, want)
		}
	}

	localRow := findRow(wtLocal)
	for _, want := range []string{"feat/local", "clean", "no upstream"} {
		if !strings.Contains(localRow, want) {
			t.Errorf("local row %q missing %q", localRow, want)
		}
	}

	staleRow := findRow(wtStale)
	if !strings.Contains(staleRow, "stale") {
		t.Errorf("stale row %q missing stale flag", staleRow)
	}
	if strings.Contains(staleRow, "prunable") {
		t.Errorf("stale row %q should use glossary term 'stale', not 'prunable'", staleRow)
	}
}

func TestRunList_JSON(t *testing.T) {
	t.Run("outputs valid JSON array with stable field names and accurate values", func(t *testing.T) {
		tr := testrepo.New(t)
		addCLIBareRemote(t, tr, "origin")
		tr.Git(tr.Root, "push", "-u", "origin", "main")

		// Dirty + ahead 2, behind 1.
		wtDirty := tr.AddWorktree("wt-dirty", "feat/json")
		tr.Git(wtDirty, "push", "-u", "origin", "feat/json")
		wtPusher := tr.AddWorktree("wt-pusher", "pusher")
		tr.CommitFile(wtPusher, "r.txt", "r\n", "Remote")
		tr.Git(wtPusher, "push", "origin", "pusher:feat/json")
		tr.Git(wtDirty, "fetch", "origin")
		tr.CommitFile(wtDirty, "a.txt", "a\n", "First <commit> & test")
		tr.CommitFile(wtDirty, "b.txt", "b\n", "Second <commit> & test")
		writeCLIFile(t, wtDirty, "s.txt", "staged\n")
		tr.Git(wtDirty, "add", "s.txt")
		writeCLIFile(t, wtDirty, "a.txt", "modified\n")
		writeCLIFile(t, wtDirty, "u.txt", "untracked\n")

		// Detached, locked, stale.
		wtDetached := tr.AddDetachedWorktree("wt-detached")
		wtLocked := tr.AddWorktree("wt-locked", "feat/locked")
		tr.LockWorktree(wtLocked, "busy")
		wtStale := tr.MakeStaleWorktree("wt-stale", "feat/stale")

		var stdout, stderr bytes.Buffer
		code := cli.Run(context.Background(), []string{"list", "--json"}, tr.Root, &stdout, &stderr)
		if code != cli.ExitOK {
			t.Fatalf("exit code = %d, want %d (stderr: %s)", code, cli.ExitOK, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Errorf("expected empty stderr, got %q", stderr.String())
		}

		// Verify stdout contains ONLY valid JSON array with exact stable keys.
		rawBytes := stdout.Bytes()
		if !json.Valid(rawBytes) {
			t.Fatalf("stdout is not valid JSON:\n%s", stdout.String())
		}

		var rawItems []map[string]any
		if err := json.Unmarshal(rawBytes, &rawItems); err != nil {
			t.Fatalf("unmarshal raw JSON array: %v\n%s", err, stdout.String())
		}

		wantKeys := []string{
			"path", "branch", "head", "main", "locked", "stale",
			"staged", "unstaged", "untracked",
			"ahead", "behind", "hasUpstream", "lastCommit",
			"upstreamGone", "base", "baseAhead", "baseBehind", "landed", "empty",
		}
		for i, item := range rawItems {
			if len(item) != len(wantKeys) {
				t.Errorf("item[%d] has %d keys (%v), want %d (%v)", i, len(item), item, len(wantKeys), wantKeys)
			}
			for _, k := range wantKeys {
				if _, ok := item[k]; !ok {
					t.Errorf("item[%d] missing required key %q", i, k)
				}
			}
		}

		type jsonCommit struct {
			Subject string `json:"subject"`
			Time    string `json:"time"`
		}
		type jsonEntry struct {
			Path        string      `json:"path"`
			Branch      string      `json:"branch"`
			Head        string      `json:"head"`
			Main        bool        `json:"main"`
			Locked      bool        `json:"locked"`
			Stale       bool        `json:"stale"`
			Staged      int         `json:"staged"`
			Unstaged    int         `json:"unstaged"`
			Untracked   int         `json:"untracked"`
			Ahead       int         `json:"ahead"`
			Behind      int         `json:"behind"`
			HasUpstream bool        `json:"hasUpstream"`
			LastCommit  *jsonCommit `json:"lastCommit"`
		}

		var entries []jsonEntry
		if err := json.Unmarshal(rawBytes, &entries); err != nil {
			t.Fatalf("unmarshal typed JSON entries: %v", err)
		}

		byPath := make(map[string]jsonEntry, len(entries))
		for _, e := range entries {
			byPath[e.Path] = e
		}

		mainE := byPath[tr.Root]
		if !mainE.Main || mainE.Branch != "main" || mainE.Head == "" || !mainE.HasUpstream || mainE.Ahead != 0 || mainE.Behind != 0 {
			t.Errorf("unexpected main JSON entry: %+v", mainE)
		}
		if mainE.LastCommit == nil || mainE.LastCommit.Subject != "Initial commit" {
			t.Errorf("unexpected main lastCommit: %+v", mainE.LastCommit)
		}
		if _, err := time.Parse(time.RFC3339, mainE.LastCommit.Time); err != nil {
			t.Errorf("main lastCommit.time %q is not valid RFC3339: %v", mainE.LastCommit.Time, err)
		}

		dirtyE := byPath[wtDirty]
		if dirtyE.Main || dirtyE.Branch != "feat/json" || dirtyE.Staged != 1 || dirtyE.Unstaged != 1 || dirtyE.Untracked != 1 ||
			!dirtyE.HasUpstream || dirtyE.Ahead != 2 || dirtyE.Behind != 1 {
			t.Errorf("unexpected dirty JSON entry: %+v", dirtyE)
		}
		if dirtyE.LastCommit == nil || dirtyE.LastCommit.Subject != "Second <commit> & test" {
			t.Errorf("unexpected dirty lastCommit: %+v", dirtyE.LastCommit)
		}
		// Ensure HTML characters were not escaped in stdout JSON.
		if strings.Contains(stdout.String(), `\u003c`) || strings.Contains(stdout.String(), `\u0026`) {
			t.Errorf("JSON output unexpectedly HTML-escaped commit subject:\n%s", stdout.String())
		}

		detE := byPath[wtDetached]
		if detE.Branch != "" || detE.HasUpstream || detE.LastCommit == nil {
			t.Errorf("unexpected detached JSON entry: %+v", detE)
		}

		lockedE := byPath[wtLocked]
		if !lockedE.Locked || lockedE.Stale || lockedE.LastCommit == nil {
			t.Errorf("unexpected locked JSON entry: %+v", lockedE)
		}

		staleE := byPath[wtStale]
		if !staleE.Stale || staleE.Staged != 0 || staleE.Unstaged != 0 || staleE.Untracked != 0 || staleE.HasUpstream || staleE.LastCommit != nil {
			t.Errorf("unexpected stale JSON entry: %+v", staleE)
		}
	})

	t.Run("unborn HEAD emits null lastCommit", func(t *testing.T) {
		empty := testrepo.NewEmpty(t)
		var stdout, stderr bytes.Buffer
		code := cli.Run(context.Background(), []string{"list", "--json"}, empty.Root, &stdout, &stderr)
		if code != cli.ExitOK {
			t.Fatalf("exit code = %d, want %d (stderr: %s)", code, cli.ExitOK, stderr.String())
		}
		if stderr.Len() != 0 {
			t.Errorf("expected empty stderr, got %q", stderr.String())
		}

		var rawItems []map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &rawItems); err != nil {
			t.Fatalf("unmarshal JSON: %v\n%s", err, stdout.String())
		}
		if len(rawItems) != 1 {
			t.Fatalf("got %d items, want 1", len(rawItems))
		}
		if val, ok := rawItems[0]["lastCommit"]; !ok || val != nil {
			t.Errorf("lastCommit = %#v (present=%v), want nil", val, ok)
		}
	})
}

func TestRunList_StatusErrorExitsNonZero(t *testing.T) {
	tr := testrepo.New(t)
	broken := tr.AddWorktree("wt-broken", "feat/broken")

	// Corrupt the linked worktree's .git file so `git worktree list` in main
	// still sees the worktree as present (not stale), while `git status` inside
	// the linked worktree fails.
	missingGitDir := filepath.Join(tr.BaseDir, "nonexistent-gitdir")
	if err := os.WriteFile(filepath.Join(broken, ".git"), []byte("gitdir: "+filepath.ToSlash(missingGitDir)+"\n"), 0o644); err != nil {
		t.Fatalf("corrupt .git file: %v", err)
	}

	t.Run("table reports error on stderr, marks row as error, and exits 1", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := cli.Run(context.Background(), []string{"list"}, tr.Root, &stdout, &stderr)
		if code != cli.ExitError {
			t.Fatalf("exit code = %d, want %d (stdout=%q stderr=%q)", code, cli.ExitError, stdout.String(), stderr.String())
		}
		if !strings.Contains(stderr.String(), broken) {
			t.Errorf("stderr = %q, want error mentioning %q", stderr.String(), broken)
		}
		out := stdout.String()
		if !strings.Contains(out, tr.Root) || !strings.Contains(out, "clean") {
			t.Errorf("expected healthy main row in table:\n%s", out)
		}
		var brokenRow string
		for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n")[1:] {
			if strings.Contains(line, broken) {
				brokenRow = line
				break
			}
		}
		if brokenRow == "" || !strings.Contains(brokenRow, "error") {
			t.Errorf("expected broken worktree row marked 'error' in table:\n%s", out)
		}
	})

	t.Run("json reports error on stderr, writes nothing to stdout, and exits 1", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := cli.Run(context.Background(), []string{"list", "--json"}, tr.Root, &stdout, &stderr)
		if code != cli.ExitError {
			t.Fatalf("exit code = %d, want %d (stdout=%q stderr=%q)", code, cli.ExitError, stdout.String(), stderr.String())
		}
		if stdout.Len() != 0 {
			t.Errorf("expected empty stdout when status computation fails, got:\n%s", stdout.String())
		}
		if !strings.Contains(stderr.String(), broken) {
			t.Errorf("stderr = %q, want error mentioning %q", stderr.String(), broken)
		}
	})
}

func TestRunList_OutsideRepo(t *testing.T) {
	for _, args := range [][]string{{"list"}, {"list", "--json"}} {
		var stdout, stderr bytes.Buffer
		code := cli.Run(context.Background(), args, t.TempDir(), &stdout, &stderr)
		if code != cli.ExitError {
			t.Fatalf("Run(%v) exit code = %d, want %d", args, code, cli.ExitError)
		}
		if stdout.Len() != 0 {
			t.Errorf("Run(%v) expected empty stdout, got %q", args, stdout.String())
		}
		if !strings.Contains(stderr.String(), "not a git repository") {
			t.Errorf("Run(%v) stderr = %q, want message mentioning not a git repository", args, stderr.String())
		}
	}
}

func TestRun_BareCommand(t *testing.T) {
	t.Run("outside a repo exits 1 without touching stdout", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := cli.Run(context.Background(), nil, t.TempDir(), &stdout, &stderr)
		if code != cli.ExitError {
			t.Fatalf("Run(nil) outside repo = %d, want %d (stderr=%q)", code, cli.ExitError, stderr.String())
		}
		if stdout.Len() != 0 {
			t.Errorf("expected empty stdout, got %q", stdout.String())
		}
		if !strings.Contains(stderr.String(), "not a git repository") {
			t.Errorf("stderr = %q, want message mentioning not a git repository", stderr.String())
		}
	})

	t.Run("inside main and linked worktrees with no terminal exits 1 pointing to git worktui list", func(t *testing.T) {
		tr := testrepo.New(t)
		linked := tr.AddWorktree("wt-feat", "feat/ui")

		for _, tc := range []struct {
			name string
			wd   string
		}{
			{name: "main worktree", wd: tr.Root},
			{name: "linked worktree", wd: linked},
		} {
			t.Run(tc.name, func(t *testing.T) {
				var stdout, stderr bytes.Buffer
				code := cli.Run(context.Background(), nil, tc.wd, &stdout, &stderr)
				if code != cli.ExitError {
					t.Fatalf("Run(nil) with no terminal = %d, want %d (stderr=%q)", code, cli.ExitError, stderr.String())
				}
				if stdout.Len() != 0 {
					t.Errorf("expected empty stdout, got %q", stdout.String())
				}
				if !strings.Contains(stderr.String(), "git worktui list") {
					t.Errorf("stderr = %q, want message pointing to 'git worktui list'", stderr.String())
				}
			})
		}
	})
}

func TestRun_UsageAndHelpExitCodes(t *testing.T) {
	wd := t.TempDir()

	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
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

	t.Run("help mentions interactive TUI for bare git worktui", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := cli.Run(context.Background(), []string{"help"}, wd, &stdout, &stderr)
		if code != cli.ExitOK {
			t.Fatalf("Run(help) = %d, want %d", code, cli.ExitOK)
		}
		if !strings.Contains(strings.ToLower(stdout.String()), "tui") {
			t.Errorf("help output should mention interactive TUI:\n%s", stdout.String())
		}
	})
}
