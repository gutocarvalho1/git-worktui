package git

import (
	"context"
	"errors"
	"strings"
)

// ConfigGet reads a single Git configuration value via `git config --get`.
// It returns ("", false, nil) when the key is not set.
func ConfigGet(ctx context.Context, dir, key string) (string, bool, error) {
	out, err := Run(ctx, dir, "config", "--get", key)
	if err != nil {
		var cmdErr *CommandError
		if errors.As(err, &cmdErr) && cmdErr.ExitCode == 1 {
			return "", false, nil
		}
		return "", false, err
	}
	return strings.TrimRight(out, "\r\n"), true, nil
}

// ConfigGetPath reads a Git configuration value using `git config --type=path --get`
// so tilde expansion is handled by git itself. Relative paths stay relative and
// non-empty paths are normalized for the current OS.
func ConfigGetPath(ctx context.Context, dir, key string) (string, bool, error) {
	out, err := Run(ctx, dir, "config", "--type=path", "--get", key)
	if err != nil {
		var cmdErr *CommandError
		if errors.As(err, &cmdErr) && cmdErr.ExitCode == 1 {
			return "", false, nil
		}
		return "", false, err
	}
	val := strings.TrimRight(out, "\r\n")
	if strings.TrimSpace(val) == "" {
		return "", true, nil
	}
	return normalizePath(val), true, nil
}
