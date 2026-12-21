package git

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// RepoPaths holds resolved paths for a Git repository discovered from a worktree.
type RepoPaths struct {
	WorktreeRoot string
	GitDir       string
	CommonDir    string
}

// WorktreeEntry represents one record parsed from `git worktree list --porcelain`.
type WorktreeEntry struct {
	Path           string
	Head           string
	Branch         string
	Detached       bool
	Bare           bool
	Main           bool
	Locked         bool
	LockedReason   string
	Prunable       bool
	PrunableReason string
}

// DiscoverRepo finds the Git repository containing dir from any of its worktrees.
func DiscoverRepo(ctx context.Context, dir string) (RepoPaths, error) {
	out, err := Run(ctx, dir, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-dir", "--git-common-dir")
	if err != nil {
		var cmdErr *CommandError
		if errors.As(err, &cmdErr) && strings.Contains(strings.ToLower(cmdErr.Stderr), "not a git repository") {
			return RepoPaths{}, ErrNotARepo
		}
		return RepoPaths{}, err
	}

	out = strings.ReplaceAll(out, "\r\n", "\n")
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 3 {
		return RepoPaths{}, fmt.Errorf("unexpected git rev-parse output: got %d lines, want 3", len(lines))
	}

	return RepoPaths{
		WorktreeRoot: normalizePath(lines[0]),
		GitDir:       normalizePath(lines[1]),
		CommonDir:    normalizePath(lines[2]),
	}, nil
}

// ListWorktrees runs `git worktree list --porcelain` in dir and parses the result.
func ListWorktrees(ctx context.Context, dir string) ([]WorktreeEntry, error) {
	out, err := Run(ctx, dir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	return ParseWorktreeList(out)
}

// ParseWorktreeList parses the output of `git worktree list --porcelain`.
func ParseWorktreeList(output string) ([]WorktreeEntry, error) {
	normalized := strings.ReplaceAll(output, "\r\n", "\n")
	if strings.TrimSpace(normalized) == "" {
		return nil, nil
	}

	var entries []WorktreeEntry
	var current *WorktreeEntry

	flush := func() error {
		if current == nil {
			return nil
		}
		if current.Path == "" {
			return errors.New("worktree stanza missing path")
		}
		entries = append(entries, *current)
		current = nil
		return nil
	}

	for _, line := range strings.Split(normalized, "\n") {
		if line == "" {
			if err := flush(); err != nil {
				return nil, err
			}
			continue
		}

		if path, ok := strings.CutPrefix(line, "worktree "); ok {
			if err := flush(); err != nil {
				return nil, err
			}
			current = &WorktreeEntry{
				Path: normalizePath(path),
			}
			continue
		}

		if current == nil {
			return nil, fmt.Errorf("unexpected line before worktree header: %q", line)
		}

		switch {
		case strings.HasPrefix(line, "HEAD "):
			current.Head = strings.TrimPrefix(line, "HEAD ")
		case strings.HasPrefix(line, "branch "):
			ref := strings.TrimPrefix(line, "branch ")
			current.Branch = strings.TrimPrefix(ref, "refs/heads/")
		case line == "detached":
			current.Detached = true
		case line == "bare":
			current.Bare = true
		case line == "locked":
			current.Locked = true
		case strings.HasPrefix(line, "locked "):
			current.Locked = true
			current.LockedReason = strings.TrimPrefix(line, "locked ")
		case line == "prunable":
			current.Prunable = true
		case strings.HasPrefix(line, "prunable "):
			current.Prunable = true
			current.PrunableReason = strings.TrimPrefix(line, "prunable ")
		}
	}

	if err := flush(); err != nil {
		return nil, err
	}

	if len(entries) > 0 {
		entries[0].Main = true
	}

	return entries, nil
}

func normalizePath(p string) string {
	return filepath.Clean(filepath.FromSlash(p))
}
