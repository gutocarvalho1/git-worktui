package testrepo

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Repo is a real git repository created in t.TempDir() for tests.
type Repo struct {
	t       *testing.T
	BaseDir string
	Root    string
}

// New creates a real git repository with an initial commit on main.
func New(t *testing.T) *Repo {
	t.Helper()
	r := NewEmpty(t)
	r.CommitFile(r.Root, "README.md", "# test repo\n", "Initial commit")
	return r
}

// NewEmpty creates a real git repository with no commits yet.
func NewEmpty(t *testing.T) *Repo {
	t.Helper()

	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("resolve temp dir: %v", err)
	}

	root := filepath.Join(base, "repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("mkdir repo root: %v", err)
	}

	r := &Repo{
		t:       t,
		BaseDir: base,
		Root:    root,
	}

	r.Git(root, "init", "-b", "main")
	r.Git(root, "config", "user.name", "Test User")
	r.Git(root, "config", "user.email", "test@example.com")
	r.Git(root, "config", "commit.gpgsign", "false")
	r.Git(root, "config", "core.autocrlf", "false")

	return r
}

// Git executes a git command in dir and fails the test if it exits non-zero.
func (r *Repo) Git(dir string, args ...string) string {
	r.t.Helper()

	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		r.t.Fatalf("git %s (in %s) failed: %v\nstderr: %s", strings.Join(args, " "), dir, err, stderr.String())
	}
	return strings.TrimRight(stdout.String(), "\r\n")
}

// CommitFile writes relPath inside dir, stages it, commits it, and returns the commit SHA.
func (r *Repo) CommitFile(dir, relPath, content, message string) string {
	r.t.Helper()

	fullPath := filepath.Join(dir, relPath)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		r.t.Fatalf("mkdir for %s: %v", fullPath, err)
	}
	if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
		r.t.Fatalf("write %s: %v", fullPath, err)
	}

	r.Git(dir, "add", relPath)
	r.Git(dir, "commit", "-m", message)
	return r.Git(dir, "rev-parse", "HEAD")
}

// AddWorktree creates a linked worktree on a new branch and returns its path.
func (r *Repo) AddWorktree(name, branch string) string {
	r.t.Helper()

	wtPath := filepath.Join(r.BaseDir, name)
	r.Git(r.Root, "worktree", "add", "-b", branch, wtPath)
	return wtPath
}

// AddDetachedWorktree creates a linked worktree with a detached HEAD and returns its path.
func (r *Repo) AddDetachedWorktree(name string) string {
	r.t.Helper()

	wtPath := filepath.Join(r.BaseDir, name)
	r.Git(r.Root, "worktree", "add", "--detach", wtPath)
	return wtPath
}

// LockWorktree locks the worktree at wtPath, optionally with a reason.
func (r *Repo) LockWorktree(wtPath, reason string) {
	r.t.Helper()

	args := []string{"worktree", "lock"}
	if reason != "" {
		args = append(args, "--reason", reason)
	}
	args = append(args, wtPath)
	r.Git(r.Root, args...)
}

// MakeStaleWorktree creates a linked worktree and removes its directory on disk
// so git records it as prunable (stale).
func (r *Repo) MakeStaleWorktree(name, branch string) string {
	r.t.Helper()

	wtPath := r.AddWorktree(name, branch)
	if err := os.RemoveAll(wtPath); err != nil {
		r.t.Fatalf("remove worktree dir %s: %v", wtPath, err)
	}
	return wtPath
}
