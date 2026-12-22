package cli

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/gutocarvalho1/git-worktui/internal/core"
)

type newArgs struct {
	branch string
	base   string
	path   string
}

func runNew(ctx context.Context, args []string, wd string, stdout, stderr io.Writer) int {
	parsed, help, err := parseNewArgs(args)
	if help {
		writeNewUsage(stderr)
		return ExitOK
	}
	if err != nil {
		fmt.Fprintf(stderr, "git-worktui new: %v\n", err)
		writeNewUsage(stderr)
		return ExitUsage
	}

	targetPath := parsed.path
	if targetPath != "" {
		targetPath = filepath.FromSlash(targetPath)
		if !filepath.IsAbs(targetPath) {
			targetPath = filepath.Join(wd, targetPath)
		}
		targetPath = filepath.Clean(targetPath)
	}

	repo, err := core.DiscoverRepo(ctx, wd)
	if err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}

	createdPath, err := repo.CreateWorktree(ctx, core.CreateOptions{
		Branch: parsed.branch,
		Base:   parsed.base,
		Path:   targetPath,
	})
	if err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}

	if _, err := fmt.Fprintln(stdout, createdPath); err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}
	return ExitOK
}

func parseNewArgs(args []string) (newArgs, bool, error) {
	var out newArgs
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
			return newArgs{}, false, fmt.Errorf("unknown flag: %s", arg)
		}

		name, val, hasEq := strings.Cut(trimmed, "=")
		switch name {
		case "h", "help":
			if hasEq {
				return newArgs{}, false, fmt.Errorf("flag %s does not accept a value", arg)
			}
			return newArgs{}, true, nil
		case "base":
			if !hasEq {
				if i+1 >= len(args) {
					return newArgs{}, false, fmt.Errorf("flag needs an argument: %s", arg)
				}
				i++
				val = args[i]
			}
			if strings.TrimSpace(val) == "" {
				return newArgs{}, false, fmt.Errorf("--base requires a non-empty value")
			}
			out.base = val
		case "path":
			if !hasEq {
				if i+1 >= len(args) {
					return newArgs{}, false, fmt.Errorf("flag needs an argument: %s", arg)
				}
				i++
				val = args[i]
			}
			if strings.TrimSpace(val) == "" {
				return newArgs{}, false, fmt.Errorf("--path requires a non-empty value")
			}
			out.path = val
		default:
			return newArgs{}, false, fmt.Errorf("unknown flag: %s", arg)
		}
	}

	if len(positionals) == 0 {
		return newArgs{}, false, fmt.Errorf("missing branch name")
	}
	if len(positionals) > 1 {
		return newArgs{}, false, fmt.Errorf("unexpected arguments: %s", strings.Join(positionals[1:], " "))
	}
	if strings.TrimSpace(positionals[0]) == "" {
		return newArgs{}, false, fmt.Errorf("branch name cannot be empty")
	}

	out.branch = positionals[0]
	return out, false, nil
}

func writeNewUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: git worktui new <branch> [--base <ref>] [--path <dir>]")
}
