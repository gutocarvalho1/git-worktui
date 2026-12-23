package core

import (
	"context"
	"testing"
)

// SetGitVersion makes the landed check believe git has the given version.
func SetGitVersion(t *testing.T, major, minor int) {
	t.Helper()
	original := gitVersion
	gitVersion = func(context.Context, string) (int, int, error) { return major, minor, nil }
	t.Cleanup(func() { gitVersion = original })
}
