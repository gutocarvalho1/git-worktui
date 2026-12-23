package core

import (
	"context"
	"sync/atomic"
	"testing"
)

// CountMergeChecks counts how often git is asked whether a branch's content is
// in the base branch.
func CountMergeChecks(t *testing.T) *atomic.Int32 {
	t.Helper()
	var count atomic.Int32
	original := contentWasIn
	contentWasIn = func(ctx context.Context, dir, base, branch string) (bool, error) {
		count.Add(1)
		return original(ctx, dir, base, branch)
	}
	t.Cleanup(func() { contentWasIn = original })
	return &count
}

// SetGitVersion makes the landed check believe git has the given version.
func SetGitVersion(t *testing.T, major, minor int) {
	t.Helper()
	original := gitVersion
	gitVersion = func(context.Context, string) (int, int, error) { return major, minor, nil }
	t.Cleanup(func() { gitVersion = original })
}
