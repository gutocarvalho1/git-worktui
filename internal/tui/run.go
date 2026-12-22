package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
)

// ErrNoTTY is returned when git worktui is invoked without an interactive terminal.
var ErrNoTTY = errors.New("no interactive terminal available (try 'git worktui list')")

// Run starts the interactive TUI on the controlling terminal (never on stdout).
// If the user selects a worktree via go-to (Enter), Run writes only that
// worktree's path followed by a newline to stdout.
func Run(ctx context.Context, source DataSource, stdout io.Writer) error {
	ttyIn, ttyOut, err := openInteractiveTTY()
	if err != nil {
		return err
	}
	defer closeTTY(ttyIn, ttyOut)

	env := NormalizeNoColorEnv(os.Environ())
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	model := NewModel(runCtx, source, WithNoColor(IsNoColorEnv(env)))
	prog := tea.NewProgram(
		model,
		tea.WithContext(runCtx),
		tea.WithInput(ttyIn),
		tea.WithOutput(ttyOut),
		tea.WithEnvironment(env),
	)

	finalModel, err := prog.Run()
	if err != nil {
		return err
	}

	if m, ok := finalModel.(Model); ok {
		if chosen := m.SelectedPath(); chosen != "" {
			if _, err := fmt.Fprintln(stdout, chosen); err != nil {
				return err
			}
		}
	}
	return nil
}

func closeTTY(ttyIn, ttyOut *os.File) {
	if ttyIn != nil {
		_ = ttyIn.Close()
	}
	if ttyOut != nil && ttyOut != ttyIn {
		_ = ttyOut.Close()
	}
}
