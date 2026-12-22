package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/gutocarvalho1/git-worktui/internal/core"
)

func runPath(ctx context.Context, args []string, wd string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("git-worktui path", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: git worktui path <branch>")
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}

	if fs.NArg() != 1 {
		if fs.NArg() == 0 {
			fmt.Fprintln(stderr, "git-worktui path: missing branch argument")
		} else {
			fmt.Fprintf(stderr, "git-worktui path: unexpected arguments: %s\n", strings.Join(fs.Args()[1:], " "))
		}
		fs.Usage()
		return ExitUsage
	}

	repo, err := core.DiscoverRepo(ctx, wd)
	if err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}

	wtPath, err := repo.WorktreePath(ctx, fs.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}

	if _, err := fmt.Fprintln(stdout, wtPath); err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}

	return ExitOK
}
