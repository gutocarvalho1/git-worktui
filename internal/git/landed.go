package git

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Version returns the major and minor version of the git binary.
func Version(ctx context.Context, dir string) (major, minor int, err error) {
	out, err := Run(ctx, dir, "version")
	if err != nil {
		return 0, 0, err
	}
	return ParseVersion(out)
}

// ParseVersion parses `git version` output such as "git version 2.39.3 (Apple Git-145)".
func ParseVersion(output string) (major, minor int, err error) {
	fields := strings.Fields(output)
	if len(fields) >= 3 {
		parts := strings.Split(fields[2], ".")
		if len(parts) >= 2 {
			major, errMajor := strconv.Atoi(parts[0])
			minor, errMinor := strconv.Atoi(parts[1])
			if errMajor == nil && errMinor == nil {
				return major, minor, nil
			}
		}
	}
	return 0, 0, fmt.Errorf("unrecognized git version output: %q", strings.TrimSpace(output))
}

// ResolveRef returns the object name that rev resolves to.
func ResolveRef(ctx context.Context, dir, rev string) (string, error) {
	out, err := Run(ctx, dir, "rev-parse", "--verify", "--quiet", rev)
	return strings.TrimSpace(out), err
}

// ShortHash returns the abbreviated form of a commit hash.
func ShortHash(ctx context.Context, dir, hash string) (string, error) {
	out, err := Run(ctx, dir, "rev-parse", "--short", hash)
	return strings.TrimSpace(out), err
}

// SymbolicFullName returns the full ref name rev refers to, or "" if rev is
// not a ref (for example a commit hash).
func SymbolicFullName(ctx context.Context, dir, rev string) (string, error) {
	out, err := Run(ctx, dir, "rev-parse", "--symbolic-full-name", rev)
	return strings.TrimSpace(out), err
}

// MergeBase returns the best common ancestor of a and b, or "" if they share no
// history.
func MergeBase(ctx context.Context, dir, a, b string) (string, error) {
	out, err := Run(ctx, dir, "merge-base", a, b)
	if err != nil {
		if isExitCode(err, 1) {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// AheadBehind returns how many commits tip has that base lacks, and how many
// base has that tip lacks.
func AheadBehind(ctx context.Context, dir, base, tip string) (ahead, behind int, err error) {
	out, err := Run(ctx, dir, "rev-list", "--left-right", "--count", base+"..."+tip, "--")
	if err != nil {
		return 0, 0, err
	}
	left, right, _ := strings.Cut(strings.TrimSpace(out), "\t")
	behind, errBehind := strconv.Atoi(left)
	ahead, errAhead := strconv.Atoi(right)
	if errBehind != nil || errAhead != nil {
		return 0, 0, fmt.Errorf("unrecognized git rev-list output: %q", strings.TrimSpace(out))
	}
	return ahead, behind, nil
}

// ContentWasIn reports whether branch's changes have been in base: whether
// merging branch would have changed nothing, either at base's tip or at any
// commit on base's first-parent history since they forked. Looking back finds
// squash and rebase merges whose lines base has edited since. It needs git 2.38
// or later.
func ContentWasIn(ctx context.Context, dir, base, branch string) (bool, error) {
	fork, err := MergeBase(ctx, dir, base, branch)
	if err != nil || fork == "" {
		return false, err
	}
	merge, err := mergeTreeArgs(ctx, dir)
	if err != nil || merge == nil {
		return false, err
	}

	tree, err := ResolveRef(ctx, dir, base+"^{tree}")
	if err != nil {
		return false, err
	}
	unchanged, err := mergeChangesNothing(ctx, dir, merge, treeCommit{base, tree}, branch)
	if err != nil || unchanged {
		return unchanged, err
	}

	// Only a commit that touched what the branch changes can answer differently.
	paths, err := changedPaths(ctx, dir, fork, branch)
	if err != nil {
		return false, err
	}
	// Ask in batches, to stay within the system's command line limit.
	for batch := range slices.Chunk(paths, 100) {
		commits, err := commitsTouching(ctx, dir, fork, base, batch)
		if err != nil {
			return false, err
		}
		for _, commit := range commits {
			unchanged, err := mergeChangesNothing(ctx, dir, merge, commit, branch)
			if err != nil || unchanged {
				return unchanged, err
			}
		}
	}
	return false, nil
}

type treeCommit struct{ hash, tree string }

// mergeTreeArgs returns the git arguments that merge two commits in memory, or
// nil if the merge could not be trusted.
//
// Merge drivers are made to fail, so they report a conflict: a driver such as
// "ours", or the built-in "union", can otherwise drop the branch's changes and
// make unmerged work look merged.
func mergeTreeArgs(ctx context.Context, dir string) ([]string, error) {
	drivers, err := mergeDriverKeys(ctx, dir)
	if err != nil {
		return nil, err
	}

	args := []string{"-c", "merge.renormalize=false", "-c", "merge.union.driver=false"}
	for _, key := range drivers {
		// "-c" splits at the first "=", so such a driver cannot be overridden.
		if strings.Contains(key, "=") {
			return nil, nil
		}
		args = append(args, "-c", key+"=false")
	}
	return append(args, "merge-tree", "--write-tree"), nil
}

// mergeChangesNothing reports whether merging branch into commit would leave
// the commit's tree unchanged. A conflict reports false.
func mergeChangesNothing(ctx context.Context, dir string, merge []string, commit treeCommit, branch string) (bool, error) {
	out, err := Run(ctx, dir, append(slices.Clip(merge), commit.hash, branch)...)
	if err != nil {
		if isExitCode(err, 1) {
			return false, nil
		}
		return false, err
	}
	merged, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	return strings.TrimSpace(merged) == commit.tree, nil
}

// changedPaths returns the files that differ between from and to.
func changedPaths(ctx context.Context, dir, from, to string) ([]string, error) {
	out, err := Run(ctx, dir, "diff-tree", "-r", "-z", "--name-only", "--no-renames", from, to)
	if err != nil {
		return nil, err
	}
	return strings.FieldsFunc(out, func(r rune) bool { return r == 0 }), nil
}

// commitsTouching returns the commits on to's first-parent history after from
// that change any of paths, oldest first.
func commitsTouching(ctx context.Context, dir, from, to string, paths []string) ([]treeCommit, error) {
	args := append([]string{
		"--literal-pathspecs", "rev-list", "--reverse", "--first-parent",
		"--no-commit-header", "--format=%H %T", from + ".." + to, "--",
	}, paths...)
	out, err := Run(ctx, dir, args...)
	if err != nil {
		return nil, err
	}

	var commits []treeCommit
	for _, line := range strings.Split(out, "\n") {
		if hash, tree, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			commits = append(commits, treeCommit{hash, tree})
		}
	}
	return commits, nil
}

func mergeDriverKeys(ctx context.Context, dir string) ([]string, error) {
	out, err := Run(ctx, dir, "config", "--name-only", "--get-regexp", `^merge\..*\.driver$`)
	if err != nil {
		if isExitCode(err, 1) {
			return nil, nil
		}
		return nil, err
	}
	var keys []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			keys = append(keys, line)
		}
	}
	return keys, nil
}

// ReflogEntry is one recorded movement of a ref.
type ReflogEntry struct {
	Hash    string
	Message string
}

// Reflog returns the reflog of ref, oldest entry first. A ref without a reflog
// yields no entries.
func Reflog(ctx context.Context, dir, ref string) ([]ReflogEntry, error) {
	out, err := Run(ctx, dir, "log", "--walk-reflogs", "--no-show-signature", "--format=%H%x09%gs", ref, "--")
	if err != nil {
		return nil, err
	}

	var entries []ReflogEntry
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		hash, message, ok := strings.Cut(line, "\t")
		if ok {
			entries = append(entries, ReflogEntry{Hash: hash, Message: message})
		}
	}
	slices.Reverse(entries)
	return entries, nil
}

// ForceDeleteBranch deletes a local branch via `git branch -D`. Callers must
// first establish that no work would be lost.
func ForceDeleteBranch(ctx context.Context, repoDir, branch string) error {
	_, err := Run(ctx, repoDir, "branch", "-D", "--", branch)
	return err
}
