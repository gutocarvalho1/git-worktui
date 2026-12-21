package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/gutocarvalho1/git-wt/internal/core"
)

const (
	ExitOK    = 0
	ExitError = 1
	ExitUsage = 2
)

// Run dispatches a git-wt CLI invocation and returns its process exit code.
func Run(ctx context.Context, args []string, wd string, stdout, stderr io.Writer) int {
	rootFlags := flag.NewFlagSet("git-wt", flag.ContinueOnError)
	rootFlags.SetOutput(stderr)
	rootFlags.Usage = func() {
		writeRootUsage(stderr)
	}

	if err := rootFlags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}

	rest := rootFlags.Args()
	if len(rest) == 0 {
		writeRootUsage(stderr)
		return ExitUsage
	}

	switch rest[0] {
	case "list":
		return runList(ctx, rest[1:], wd, stdout, stderr)
	case "path":
		return runPath(ctx, rest[1:], wd, stdout, stderr)
	case "shell-init":
		return runShellInit(rest[1:], stdout, stderr)
	case "help":
		writeRootUsage(stdout)
		return ExitOK
	default:
		fmt.Fprintf(stderr, "git-wt: unknown command %q\n\n", rest[0])
		writeRootUsage(stderr)
		return ExitUsage
	}
}

func runList(ctx context.Context, args []string, wd string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("git-wt list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: git wt list")
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}

	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "git-wt list: unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		fs.Usage()
		return ExitUsage
	}

	repo, err := core.DiscoverRepo(ctx, wd)
	if err != nil {
		fmt.Fprintf(stderr, "git-wt: %v\n", err)
		return ExitError
	}

	worktrees, err := repo.ListWorktrees(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "git-wt: %v\n", err)
		return ExitError
	}

	if err := writeWorktreeTable(stdout, worktrees); err != nil {
		fmt.Fprintf(stderr, "git-wt: %v\n", err)
		return ExitError
	}

	return ExitOK
}

func writeWorktreeTable(w io.Writer, worktrees []core.Worktree) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, "BRANCH\tPATH\tFLAGS"); err != nil {
		return err
	}

	for _, wt := range worktrees {
		branch := wt.Branch
		switch {
		case wt.Detached:
			branch = "(detached)"
		case wt.Bare:
			branch = "(bare)"
		}

		flags := formatFlags(wt)
		if flags == "" {
			if _, err := fmt.Fprintf(tw, "%s\t%s\n", branch, wt.Path); err != nil {
				return err
			}
		} else {
			if _, err := fmt.Fprintf(tw, "%s\t%s\t%s\n", branch, wt.Path, flags); err != nil {
				return err
			}
		}
	}

	return tw.Flush()
}

func formatFlags(wt core.Worktree) string {
	var flags []string
	if wt.Main {
		flags = append(flags, "main")
	}
	if wt.Locked {
		flags = append(flags, "locked")
	}
	if wt.Stale {
		flags = append(flags, "prunable")
	}
	return strings.Join(flags, ",")
}

func writeRootUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: git wt <command>")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  list    List worktrees for the current repository")
	fmt.Fprintln(w, "  path    Print the path of the worktree for a branch")
	fmt.Fprintln(w, "  shell-init  Print a shell wrapper function (gwt)")
	fmt.Fprintln(w, "  help    Show this help message")
}
