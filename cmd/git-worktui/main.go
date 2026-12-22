package main

import (
	"context"
	"fmt"
	"os"

	"github.com/gutocarvalho1/git-worktui/internal/cli"
)

func main() {
	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "git-worktui: %v\n", err)
		os.Exit(cli.ExitError)
	}

	os.Exit(cli.Run(context.Background(), os.Args[1:], wd, os.Stdout, os.Stderr))
}
