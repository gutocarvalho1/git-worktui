package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/gutocarvalho1/git-wt/internal/git"
)

// ErrNoBaseBranch indicates that no base branch could be determined automatically.
var ErrNoBaseBranch = errors.New(`cannot determine base branch: set it with "git config wt.base <branch>" or pass --base <ref>`)

// PathExistsError reports that the target worktree path already exists.
type PathExistsError struct {
	Path string
}

func (e *PathExistsError) Error() string {
	return fmt.Sprintf("target path %q already exists; use --path to choose a different directory", e.Path)
}

// BranchCheckedOutError reports that a branch is already checked out in another worktree.
type BranchCheckedOutError struct {
	Branch       string
	WorktreePath string
}

func (e *BranchCheckedOutError) Error() string {
	return fmt.Sprintf("branch %q is already checked out in worktree %q", e.Branch, e.WorktreePath)
}

// AmbiguousBranchError reports that a remote-only branch exists on multiple remotes.
type AmbiguousBranchError struct {
	Branch  string
	Remotes []string
}

func (e *AmbiguousBranchError) Error() string {
	return fmt.Sprintf("branch %q exists on multiple remotes (%s); pass --base <remote>/<branch> to choose one", e.Branch, strings.Join(e.Remotes, ", "))
}

// CreateOptions configures Repo.CreateWorktree.
type CreateOptions struct {
	Branch string
	Base   string
	Path   string
}

// Branch represents a local or remote-tracking branch in the repository.
type Branch struct {
	Name   string
	Remote string
}

// Ref returns "<name>" for local branches and "<remote>/<name>" for remote-tracking branches.
func (b Branch) Ref() string {
	if b.Remote == "" {
		return b.Name
	}
	return b.Remote + "/" + b.Name
}

// BranchSlug converts a branch name into a filesystem-safe directory name by
// replacing "/", path separators, filesystem-unsafe characters, control
// characters, and whitespace with "-".
func BranchSlug(branch string) string {
	var b strings.Builder
	b.Grow(len(branch))
	for _, r := range branch {
		if isUnsafeSlugRune(r) {
			b.WriteByte('-')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isUnsafeSlugRune(r rune) bool {
	if unicode.IsControl(r) || unicode.IsSpace(r) {
		return true
	}
	switch r {
	case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
		return true
	default:
		return false
	}
}

// WorktreeHome returns the directory where new linked worktrees are placed by default.
// If `git config wt.dir` is set and non-empty, relative values are resolved against
// the main worktree and absolute values are cleaned. Otherwise it defaults to
// `../<repo>.worktrees` beside the main worktree.
func (r *Repo) WorktreeHome(ctx context.Context) (string, error) {
	dir, ok, err := git.ConfigGetPath(ctx, r.WorktreeRoot, "wt.dir")
	if err != nil {
		return "", err
	}
	if ok && strings.TrimSpace(dir) != "" {
		if filepath.IsAbs(dir) {
			return filepath.Clean(dir), nil
		}
		return filepath.Clean(filepath.Join(r.MainWorktree, dir)), nil
	}
	return filepath.Join(filepath.Dir(r.MainWorktree), filepath.Base(r.MainWorktree)+".worktrees"), nil
}

// ResolveBaseBranch determines the base branch for a new branch using the
// precedence: explicitBase, git config wt.base, refs/remotes/origin/HEAD,
// local main, local master.
func (r *Repo) ResolveBaseBranch(ctx context.Context, explicitBase string) (string, error) {
	if base := strings.TrimSpace(explicitBase); base != "" {
		return base, nil
	}

	if configured, ok, err := git.ConfigGet(ctx, r.WorktreeRoot, "wt.base"); err != nil {
		return "", err
	} else if ok && strings.TrimSpace(configured) != "" {
		return strings.TrimSpace(configured), nil
	}

	if originHead, ok, err := git.SymbolicRefShort(ctx, r.WorktreeRoot, "refs/remotes/origin/HEAD"); err != nil {
		return "", err
	} else if ok && originHead != "" {
		resolves, err := git.RefResolvesToCommit(ctx, r.WorktreeRoot, originHead)
		if err != nil {
			return "", err
		}
		if resolves {
			return originHead, nil
		}
	}

	for _, candidate := range []string{"main", "master"} {
		exists, err := git.LocalBranchExists(ctx, r.WorktreeRoot, candidate)
		if err != nil {
			return "", err
		}
		if exists {
			return candidate, nil
		}
	}

	return "", ErrNoBaseBranch
}

// ListBranches returns all local branches followed by all non-symbolic remote-tracking branches.
func (r *Repo) ListBranches(ctx context.Context) ([]Branch, error) {
	local, remote, err := git.ListBranches(ctx, r.WorktreeRoot)
	if err != nil {
		return nil, err
	}

	branches := make([]Branch, 0, len(local)+len(remote))
	for _, name := range local {
		branches = append(branches, Branch{Name: name})
	}
	for _, ref := range remote {
		branches = append(branches, Branch{Name: ref.Name, Remote: ref.Remote})
	}
	return branches, nil
}

// CreateWorktree creates a new linked worktree for opts.Branch and returns its path.
func (r *Repo) CreateWorktree(ctx context.Context, opts CreateOptions) (string, error) {
	if strings.TrimSpace(opts.Branch) == "" {
		return "", errors.New("branch name is required")
	}
	branch := opts.Branch

	worktrees, err := r.ListWorktrees(ctx)
	if err != nil {
		return "", err
	}
	for _, wt := range worktrees {
		if !wt.Detached && !wt.Bare && wt.Branch == branch {
			return "", &BranchCheckedOutError{
				Branch:       branch,
				WorktreePath: wt.Path,
			}
		}
	}

	targetPath, err := r.resolveTargetPath(ctx, branch, opts.Path)
	if err != nil {
		return "", err
	}

	if _, err := os.Lstat(targetPath); err == nil {
		return "", &PathExistsError{Path: targetPath}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("check target path %q: %w", targetPath, err)
	}

	localExists, err := git.LocalBranchExists(ctx, r.WorktreeRoot, branch)
	if err != nil {
		return "", err
	}
	if localExists {
		if err := git.AddWorktree(ctx, r.WorktreeRoot, targetPath, branch); err != nil {
			return "", err
		}
		return targetPath, nil
	}

	if explicitBase := strings.TrimSpace(opts.Base); explicitBase != "" {
		if err := git.AddWorktreeNewBranch(ctx, r.WorktreeRoot, targetPath, branch, explicitBase); err != nil {
			return "", err
		}
		return targetPath, nil
	}

	remoteMatches, err := git.FindRemoteBranches(ctx, r.WorktreeRoot, branch)
	if err != nil {
		return "", err
	}
	if len(remoteMatches) == 1 {
		if err := git.AddWorktreeTracking(ctx, r.WorktreeRoot, targetPath, branch, remoteMatches[0].FullRef); err != nil {
			return "", err
		}
		return targetPath, nil
	}
	if len(remoteMatches) > 1 {
		if match, ok, err := r.matchDefaultRemote(ctx, remoteMatches); err != nil {
			return "", err
		} else if ok {
			if err := git.AddWorktreeTracking(ctx, r.WorktreeRoot, targetPath, branch, match.FullRef); err != nil {
				return "", err
			}
			return targetPath, nil
		}

		remotes := make([]string, len(remoteMatches))
		for i, m := range remoteMatches {
			remotes[i] = m.ShortRef()
		}
		return "", &AmbiguousBranchError{
			Branch:  branch,
			Remotes: remotes,
		}
	}

	base, err := r.ResolveBaseBranch(ctx, "")
	if err != nil {
		return "", err
	}
	if err := git.AddWorktreeNewBranch(ctx, r.WorktreeRoot, targetPath, branch, base); err != nil {
		return "", err
	}
	return targetPath, nil
}

func (r *Repo) resolveTargetPath(ctx context.Context, branch, explicitPath string) (string, error) {
	if p := strings.TrimSpace(explicitPath); p != "" {
		p = filepath.FromSlash(p)
		if !filepath.IsAbs(p) {
			p = filepath.Join(r.WorktreeRoot, p)
		}
		return filepath.Clean(p), nil
	}

	home, err := r.WorktreeHome(ctx)
	if err != nil {
		return "", err
	}
	slug := BranchSlug(branch)
	if slug == "" || slug == "." || slug == ".." {
		return "", fmt.Errorf("invalid branch name %q", branch)
	}
	return filepath.Join(home, slug), nil
}

func (r *Repo) matchDefaultRemote(ctx context.Context, matches []git.BranchRef) (git.BranchRef, bool, error) {
	defaultRemote, ok, err := git.ConfigGet(ctx, r.WorktreeRoot, "checkout.defaultRemote")
	if err != nil || !ok {
		return git.BranchRef{}, false, err
	}
	defaultRemote = strings.TrimSpace(defaultRemote)
	for _, m := range matches {
		if m.Remote == defaultRemote {
			return m, true, nil
		}
	}
	return git.BranchRef{}, false, nil
}
