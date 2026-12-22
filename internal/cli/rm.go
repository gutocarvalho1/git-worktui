package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/gutocarvalho1/git-worktui/internal/core"
)

type rmArgs struct {
	target       string
	force        bool
	deleteBranch bool
}

func runRm(ctx context.Context, args []string, wd string, stdout, stderr io.Writer) int {
	_ = stdout

	parsed, help, err := parseRmArgs(args)
	if help {
		writeRmUsage(stderr)
		return ExitOK
	}
	if err != nil {
		fmt.Fprintf(stderr, "git-worktui rm: %v\n", err)
		writeRmUsage(stderr)
		return ExitUsage
	}

	repo, err := core.DiscoverRepo(ctx, wd)
	if err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}

	if _, err := repo.RemoveWorktree(ctx, core.RemoveOptions{
		Target:       parsed.target,
		WorkDir:      wd,
		Force:        parsed.force,
		DeleteBranch: parsed.deleteBranch,
	}); err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}

	return ExitOK
}

func parseRmArgs(args []string) (rmArgs, bool, error) {
	var out rmArgs
	var positionals []string

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positionals = append(positionals, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positionals = append(positionals, arg)
			continue
		}

		trimmed := strings.TrimPrefix(arg, "-")
		trimmed = strings.TrimPrefix(trimmed, "-")
		if trimmed == "" || strings.HasPrefix(trimmed, "-") {
			return rmArgs{}, false, fmt.Errorf("unknown flag: %s", arg)
		}

		name, val, hasEq := strings.Cut(trimmed, "=")
		switch name {
		case "h", "help":
			if hasEq {
				return rmArgs{}, false, fmt.Errorf("flag %s does not accept a value", arg)
			}
			return rmArgs{}, true, nil
		case "force":
			b, err := parseBoolFlag(arg, val, hasEq)
			if err != nil {
				return rmArgs{}, false, err
			}
			out.force = b
		case "delete-branch":
			b, err := parseBoolFlag(arg, val, hasEq)
			if err != nil {
				return rmArgs{}, false, err
			}
			out.deleteBranch = b
		default:
			return rmArgs{}, false, fmt.Errorf("unknown flag: %s", arg)
		}
	}

	if len(positionals) == 0 {
		return rmArgs{}, false, fmt.Errorf("missing branch or path")
	}
	if len(positionals) > 1 {
		return rmArgs{}, false, fmt.Errorf("unexpected arguments: %s", strings.Join(positionals[1:], " "))
	}
	if strings.TrimSpace(positionals[0]) == "" {
		return rmArgs{}, false, fmt.Errorf("branch or path cannot be empty")
	}

	out.target = positionals[0]
	return out, false, nil
}

func parseBoolFlag(arg, val string, hasEq bool) (bool, error) {
	if !hasEq {
		return true, nil
	}
	b, err := strconv.ParseBool(val)
	if err != nil {
		return false, fmt.Errorf("invalid boolean value %q for %s", val, arg)
	}
	return b, nil
}

func writeRmUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: git worktui rm <branch|path> [--force] [--delete-branch]")
}
