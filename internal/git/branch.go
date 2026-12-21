package git

import (
	"context"
	"errors"
	"sort"
	"strings"
)

// BranchRef describes a branch reference from git's ref namespace.
type BranchRef struct {
	Name    string
	Remote  string
	FullRef string
}

// ShortRef returns "<remote>/<name>" for remote-tracking branches or "<name>" for local branches.
func (b BranchRef) ShortRef() string {
	if b.Remote == "" {
		return b.Name
	}
	return b.Remote + "/" + b.Name
}

// LocalBranchExists reports whether refs/heads/<branch> exists in the repository.
func LocalBranchExists(ctx context.Context, dir, branch string) (bool, error) {
	_, err := Run(ctx, dir, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
	if err != nil {
		var cmdErr *CommandError
		if errors.As(err, &cmdErr) && cmdErr.ExitCode == 1 {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// RefResolvesToCommit reports whether ref resolves to a commit object.
func RefResolvesToCommit(ctx context.Context, dir, ref string) (bool, error) {
	_, err := Run(ctx, dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil {
		var cmdErr *CommandError
		if errors.As(err, &cmdErr) && cmdErr.ExitCode == 1 {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// SymbolicRefShort resolves a symbolic ref to its shortened target name.
// It returns ("", false, nil) if the ref does not exist or is not symbolic.
func SymbolicRefShort(ctx context.Context, dir, ref string) (string, bool, error) {
	out, err := Run(ctx, dir, "symbolic-ref", "--quiet", "--short", ref)
	if err != nil {
		var cmdErr *CommandError
		if errors.As(err, &cmdErr) && cmdErr.ExitCode == 1 {
			return "", false, nil
		}
		return "", false, err
	}
	return strings.TrimRight(out, "\r\n"), true, nil
}

// ListBranches returns all local branch names and non-symbolic remote-tracking branches.
func ListBranches(ctx context.Context, dir string) (local []string, remote []BranchRef, err error) {
	remotes, err := listRemotes(ctx, dir)
	if err != nil {
		return nil, nil, err
	}

	out, err := Run(ctx, dir, "for-each-ref", "--format=%(refname)%09%(symref)", "refs/heads", "refs/remotes")
	if err != nil {
		return nil, nil, err
	}

	normalized := strings.ReplaceAll(out, "\r\n", "\n")
	for _, line := range strings.Split(normalized, "\n") {
		if line == "" {
			continue
		}
		refname, symref, _ := strings.Cut(line, "\t")
		if symref != "" {
			continue
		}

		if name, ok := strings.CutPrefix(refname, "refs/heads/"); ok {
			local = append(local, name)
			continue
		}
		if rest, ok := strings.CutPrefix(refname, "refs/remotes/"); ok {
			rmt, name, matched := splitRemoteBranch(rest, remotes)
			if !matched {
				continue
			}
			remote = append(remote, BranchRef{
				Name:    name,
				Remote:  rmt,
				FullRef: refname,
			})
		}
	}

	return local, remote, nil
}

// FindRemoteBranches returns all remote-tracking branches whose branch name equals branch.
func FindRemoteBranches(ctx context.Context, dir, branch string) ([]BranchRef, error) {
	_, remote, err := ListBranches(ctx, dir)
	if err != nil {
		return nil, err
	}

	var matches []BranchRef
	for _, ref := range remote {
		if ref.Name == branch {
			matches = append(matches, ref)
		}
	}
	return matches, nil
}

func listRemotes(ctx context.Context, dir string) ([]string, error) {
	out, err := Run(ctx, dir, "remote")
	if err != nil {
		return nil, err
	}
	normalized := strings.ReplaceAll(out, "\r\n", "\n")
	var remotes []string
	for _, line := range strings.Split(normalized, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			remotes = append(remotes, line)
		}
	}
	// Sort longest first so a remote containing "/" matches before a shorter prefix.
	sort.Slice(remotes, func(i, j int) bool {
		if len(remotes[i]) != len(remotes[j]) {
			return len(remotes[i]) > len(remotes[j])
		}
		return remotes[i] < remotes[j]
	})
	return remotes, nil
}

func splitRemoteBranch(rest string, remotes []string) (remote, branch string, ok bool) {
	for _, rmt := range remotes {
		prefix := rmt + "/"
		if name, matched := strings.CutPrefix(rest, prefix); matched && name != "" {
			return rmt, name, true
		}
	}
	rmt, name, found := strings.Cut(rest, "/")
	if !found || rmt == "" || name == "" {
		return "", "", false
	}
	return rmt, name, true
}
