package tui

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gutocarvalho1/git-worktui/internal/core"
)

type editorResolvedMsg struct {
	gen  uint64
	path string
	cmd  core.Command
	err  error
}

type execFinishedMsg struct {
	gen    uint64
	action string
	err    error
}

func (m Model) openEditorAction() (tea.Model, tea.Cmd) {
	row, ok := m.selectedRow()
	if !ok {
		m.setNotice("no worktree selected", true)
		return m, nil
	}
	m.clearNotice()

	wt := row.status.Worktree
	if wt.Stale {
		m.setNotice("cannot open editor: worktree is stale", true)
		return m, nil
	}
	if wt.Bare {
		m.setNotice("cannot open editor: bare repository", true)
		return m, nil
	}

	m.cancelRefresh()
	m.refreshing = false
	m.actionGen++
	gen := m.actionGen
	m.execGen = gen
	m.mode = modeExec
	return m, resolveEditorCmd(m.ctx, m.source, wt.Path, gen)
}

func (m Model) handleEditorResolved(msg editorResolvedMsg) (tea.Model, tea.Cmd) {
	if m.mode != modeExec || msg.gen != m.execGen {
		return m, nil
	}
	if msg.err != nil {
		m.mode = modeList
		m.setNotice(msg.err.Error(), true)
		return m, nil
	}

	cmd := buildEditorCmd(msg.cmd, msg.path)
	return m, m.runExecProcess(cmd, msg.gen, "editor")
}

func (m Model) openShellAction() (tea.Model, tea.Cmd) {
	row, ok := m.selectedRow()
	if !ok {
		m.setNotice("no worktree selected", true)
		return m, nil
	}
	m.clearNotice()

	wt := row.status.Worktree
	if wt.Stale {
		m.setNotice("cannot open shell: worktree is stale", true)
		return m, nil
	}
	if wt.Bare {
		m.setNotice("cannot open shell: bare repository", true)
		return m, nil
	}

	shell := strings.TrimSpace(m.source.ResolveShell())
	if shell == "" {
		shell = core.ResolveShell()
	}

	m.cancelRefresh()
	m.refreshing = false
	m.actionGen++
	gen := m.actionGen
	m.execGen = gen
	m.mode = modeExec

	cmd := buildShellCmd(shell, wt.Path)
	return m, m.runExecProcess(cmd, gen, "shell")
}

func (m Model) handleExecFinished(msg execFinishedMsg) (tea.Model, tea.Cmd) {
	if m.mode != modeExec || msg.gen != m.execGen {
		return m, nil
	}
	m.mode = modeList
	if msg.err != nil {
		m.setNotice(fmt.Sprintf("%s exited with error: %v", msg.action, msg.err), true)
	}
	return m, m.startRefresh()
}

func (m Model) runExecProcess(c *exec.Cmd, gen uint64, action string) tea.Cmd {
	runner := m.execProcess
	if runner == nil {
		runner = tea.ExecProcess
	}
	return runner(c, func(err error) tea.Msg {
		return execFinishedMsg{
			gen:    gen,
			action: action,
			err:    err,
		}
	})
}

func buildEditorCmd(spec core.Command, worktreePath string) *exec.Cmd {
	args := make([]string, 0, len(spec.Args)+1)
	args = append(args, spec.Args...)
	args = append(args, worktreePath)
	c := exec.Command(spec.Name, args...)
	c.Dir = worktreePath
	return c
}

func buildShellCmd(shell, worktreePath string) *exec.Cmd {
	c := exec.Command(shell)
	c.Dir = worktreePath
	return c
}

func resolveEditorCmd(ctx context.Context, source DataSource, worktreePath string, gen uint64) tea.Cmd {
	return func() tea.Msg {
		cmd, err := source.ResolveEditor(ctx)
		return editorResolvedMsg{
			gen:  gen,
			path: worktreePath,
			cmd:  cmd,
			err:  err,
		}
	}
}
