package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gutocarvalho1/git-worktui/internal/cli"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

func TestRunShellInit_SupportedShellsOutsideRepo(t *testing.T) {
	outsideRepo := t.TempDir()

	tests := []struct {
		shell        string
		wantContains []string
		wantAbsent   []string
	}{
		{
			shell: "bash",
			wantContains: []string{
				"worktui()",
				"command git worktui",
				"new|path",
				`cd -- "$dir"`,
				"local ",
			},
		},
		{
			shell: "zsh",
			wantContains: []string{
				"worktui()",
				"command git worktui",
				"new|path",
				`cd -- "$dir"`,
				"local ",
			},
			// zsh defines $status as a read-only alias for $?.
			wantAbsent: []string{
				"status=",
				"local status",
			},
		},
		{
			shell: "fish",
			wantContains: []string{
				"function worktui",
				"command git worktui",
				"switch -- $argv[1]",
				"case new path",
				"cd -- $dir",
				"set -l ",
			},
		},
		{
			shell: "pwsh",
			wantContains: []string{
				"function worktui",
				"& git worktui @args",
				"Set-Location -LiteralPath $dir",
				"$LASTEXITCODE",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.shell, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cli.Run(context.Background(), []string{"shell-init", tc.shell}, outsideRepo, &stdout, &stderr)
			if code != cli.ExitOK {
				t.Fatalf("exit code = %d, want %d (stderr: %q)", code, cli.ExitOK, stderr.String())
			}
			if stderr.Len() != 0 {
				t.Errorf("expected empty stderr, got %q", stderr.String())
			}

			script := stdout.String()
			if !strings.HasSuffix(script, "\n") {
				t.Errorf("script for %s should end with newline: %q", tc.shell, script)
			}
			for _, sub := range tc.wantContains {
				if !strings.Contains(script, sub) {
					t.Errorf("script for %s missing %q:\n%s", tc.shell, sub, script)
				}
			}
			for _, bad := range tc.wantAbsent {
				if strings.Contains(script, bad) {
					t.Errorf("script for %s unexpectedly contains %q:\n%s", tc.shell, bad, script)
				}
			}
		})
	}
}

func TestRunShellInit_UsageAndHelp(t *testing.T) {
	outsideRepo := t.TempDir()

	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{name: "missing shell", args: []string{"shell-init"}, wantCode: cli.ExitUsage},
		{name: "unsupported shell sh", args: []string{"shell-init", "sh"}, wantCode: cli.ExitUsage},
		{name: "unsupported shell tcsh", args: []string{"shell-init", "tcsh"}, wantCode: cli.ExitUsage},
		{name: "uppercase BASH rejected", args: []string{"shell-init", "BASH"}, wantCode: cli.ExitUsage},
		{name: "extra args", args: []string{"shell-init", "bash", "extra"}, wantCode: cli.ExitUsage},
		{name: "unknown flag", args: []string{"shell-init", "--nope"}, wantCode: cli.ExitUsage},
		{name: "help flag", args: []string{"shell-init", "-h"}, wantCode: cli.ExitOK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cli.Run(context.Background(), tc.args, outsideRepo, &stdout, &stderr)
			if code != tc.wantCode {
				t.Errorf("Run(%v) = %d, want %d (stdout=%q stderr=%q)", tc.args, code, tc.wantCode, stdout.String(), stderr.String())
			}
			if stdout.Len() != 0 {
				t.Errorf("Run(%v) expected empty stdout, got %q", tc.args, stdout.String())
			}
			if !strings.Contains(stderr.String(), "Usage: git worktui shell-init") {
				t.Errorf("Run(%v) stderr = %q, want shell-init usage message", tc.args, stderr.String())
			}
		})
	}
}

// TestGitWorktuiHelperProcess acts as the `git-worktui` executable when invoked by shell integration tests.
func TestGitWorktuiHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_GIT_WORKTUI_HELPER") != "1" {
		return
	}
	var args []string
	for i, arg := range os.Args {
		if arg == "--" {
			args = os.Args[i+1:]
			break
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "git-worktui: %v\n", err)
		os.Exit(cli.ExitError)
	}
	os.Exit(cli.Run(context.Background(), args, wd, os.Stdout, os.Stderr))
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func writeExecutable(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
		t.Fatalf("write executable %s: %v", p, err)
	}
	return p
}

func TestShellInit_POSIXExecution_RealBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell integration test runs on Unix")
	}

	testBin, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	binDir := t.TempDir()
	writeExecutable(t, binDir, "git-worktui", fmt.Sprintf(
		"#!/bin/sh\nexec env GO_WANT_GIT_WORKTUI_HELPER=1 %s -test.run='^TestGitWorktuiHelperProcess$' -- \"$@\"\n",
		shellSingleQuote(testBin),
	))

	tr := testrepo.New(t)
	linked := tr.AddWorktree("wt-feat", "feat/x")
	spaced := tr.AddWorktree("wt with spaces", "fix/spaces")
	stale := tr.MakeStaleWorktree("wt-stale", "stale-branch")
	_ = stale

	env := append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	var testedShells int
	for _, shell := range []string{"bash", "zsh"} {
		shellPath, err := exec.LookPath(shell)
		if err != nil {
			t.Logf("%s not installed; skipping real-shell check for %s", shell, shell)
			continue
		}
		testedShells++

		t.Run(shell, func(t *testing.T) {
			runShell := func(t *testing.T, startDir, body string) (string, string, int) {
				t.Helper()
				script := fmt.Sprintf("eval \"$(git worktui shell-init %s)\"\n%s", shell, body)
				args := []string{"-c", script}
				if shell == "bash" {
					args = []string{"--norc", "--noprofile", "-c", script}
				} else if shell == "zsh" {
					args = []string{"-f", "-c", script}
				}
				cmd := exec.Command(shellPath, args...)
				cmd.Dir = startDir
				cmd.Env = env
				var stdout, stderr bytes.Buffer
				cmd.Stdout = &stdout
				cmd.Stderr = &stderr
				err := cmd.Run()
				code := 0
				if err != nil {
					if exitErr, ok := err.(*exec.ExitError); ok {
						code = exitErr.ExitCode()
					} else {
						t.Fatalf("failed running %s: %v", shell, err)
					}
				}
				return stdout.String(), stderr.String(), code
			}

			t.Run("path cd to linked branch and path with spaces and back to main", func(t *testing.T) {
				stdout, stderr, code := runShell(t, tr.Root, `
set -eu
dir=keep_dir
rc=99
worktui path feat/x
p1="$(pwd -P)"
worktui path fix/spaces
p2="$(pwd -P)"
worktui path main
p3="$(pwd -P)"
printf '%s\n%s\n%s\n%s\n%s\n' "$p1" "$p2" "$p3" "$dir" "$rc"
`)
				if code != 0 {
					t.Fatalf("code = %d, want 0 (stdout=%q stderr=%q)", code, stdout, stderr)
				}
				if stderr != "" {
					t.Errorf("unexpected stderr: %q", stderr)
				}
				lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
				want := []string{linked, spaced, tr.Root, "keep_dir", "99"}
				if len(lines) != len(want) {
					t.Fatalf("got %d lines (%q), want %d (%q)", len(lines), lines, len(want), want)
				}
				for i := range want {
					if lines[i] != want[i] {
						t.Errorf("line[%d] = %q, want %q", i, lines[i], want[i])
					}
				}
			})

			t.Run("list passthrough does not cd", func(t *testing.T) {
				stdout, stderr, code := runShell(t, tr.Root, `
out="$(worktui list)"
printf 'PWD=%s\n%s\n' "$(pwd -P)" "$out"
`)
				if code != 0 {
					t.Fatalf("code = %d, want 0 (stderr=%q)", code, stderr)
				}
				if stderr != "" {
					t.Errorf("unexpected stderr: %q", stderr)
				}
				if !strings.HasPrefix(stdout, "PWD="+tr.Root+"\n") {
					t.Errorf("expected cwd to remain %q, got output:\n%s", tr.Root, stdout)
				}
				for _, want := range []string{"BRANCH", "main", "feat/x", "fix/spaces"} {
					if !strings.Contains(stdout, want) {
						t.Errorf("list output missing %q:\n%s", want, stdout)
					}
				}
			})

			t.Run("path not found preserves exit 1 and does not cd", func(t *testing.T) {
				stdout, stderr, code := runShell(t, tr.Root, `
set -eu
rc=0
worktui path does-not-exist || rc=$?
printf '%d\n%s\n' "$rc" "$(pwd -P)"
`)
				if code != 0 {
					t.Fatalf("shell script failed with %d (stderr=%q)", code, stderr)
				}
				if stdout != fmt.Sprintf("1\n%s\n", tr.Root) {
					t.Errorf("stdout = %q, want exit 1 and unchanged cwd %q", stdout, tr.Root)
				}
				if !strings.Contains(stderr, "no worktree found") {
					t.Errorf("stderr = %q, want not-found message", stderr)
				}
			})

			t.Run("path missing arg preserves exit 2 and does not cd", func(t *testing.T) {
				stdout, stderr, code := runShell(t, tr.Root, `
rc=0
worktui path || rc=$?
printf '%d\n%s\n' "$rc" "$(pwd -P)"
`)
				if code != 0 {
					t.Fatalf("shell script failed with %d (stderr=%q)", code, stderr)
				}
				if stdout != fmt.Sprintf("2\n%s\n", tr.Root) {
					t.Errorf("stdout = %q, want exit 2 and unchanged cwd %q", stdout, tr.Root)
				}
				if !strings.Contains(stderr, "Usage: git worktui path <branch>") {
					t.Errorf("stderr = %q, want path usage", stderr)
				}
			})

			t.Run("path to stale worktree fails cd and returns non-zero", func(t *testing.T) {
				stdout, stderr, code := runShell(t, tr.Root, `
rc=0
worktui path stale-branch || rc=$?
printf '%d\n%s\n' "$rc" "$(pwd -P)"
`)
				if code != 0 {
					t.Fatalf("shell script failed with %d (stderr=%q)", code, stderr)
				}
				lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
				if len(lines) != 2 || lines[0] == "0" || lines[1] != tr.Root {
					t.Errorf("got %q, want non-zero exit code and unchanged cwd %q (stderr=%q)", stdout, tr.Root, stderr)
				}
			})

			t.Run("flag passthrough -h does not cd", func(t *testing.T) {
				stdout, stderr, code := runShell(t, tr.Root, `
worktui -h
printf '%s\n' "$(pwd -P)"
`)
				if code != 0 {
					t.Fatalf("code = %d, want 0 (stderr=%q)", code, stderr)
				}
				if stdout != tr.Root+"\n" {
					t.Errorf("stdout = %q, want %q", stdout, tr.Root+"\n")
				}
				if !strings.Contains(stderr, "Usage: git worktui [command]") {
					t.Errorf("stderr = %q, want root usage", stderr)
				}
			})
		})
	}

	if testedShells == 0 {
		t.Fatal("expected at least bash to be installed on Unix")
	}
}

func TestShellInit_POSIXExecution_NoArgAndNewStub(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell integration test runs on Unix")
	}

	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}
	startDir := filepath.Join(base, "start")
	targetSpaced := filepath.Join(base, "target with spaces")
	newSpaced := filepath.Join(base, "new worktree dir")
	for _, d := range []string{startDir, targetSpaced, newSpaced} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	// Capture the real bash/zsh init script from cli.Run.
	getInitScript := func(shell string) string {
		var out, errBuf bytes.Buffer
		if code := cli.Run(context.Background(), []string{"shell-init", shell}, base, &out, &errBuf); code != cli.ExitOK {
			t.Fatalf("shell-init %s failed (%d): %s", shell, code, errBuf.String())
		}
		return out.String()
	}

	// Stub git-worktui executable supporting no-arg TUI simulation, `new`, and passthrough subcommands.
	binDir := filepath.Join(base, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	writeExecutable(t, binDir, "git-worktui", `#!/bin/sh
case "${STUB_MODE:-}" in
  tui-pick)
    [ $# -eq 0 ] || { echo "expected 0 args, got $#" >&2; exit 9; }
    printf '%s\n' "$STUB_TARGET"
    exit 0
    ;;
  tui-empty)
    [ $# -eq 0 ] || { echo "expected 0 args, got $#" >&2; exit 9; }
    exit 0
    ;;
  tui-fail-with-stdout)
    printf '%s\n' "$STUB_TARGET"
    exit 7
    ;;
  new-ok)
    printf '%s\n' "$*" > "$STUB_ARGS_FILE"
    printf '%s\n' "$STUB_NEW_TARGET"
    exit 0
    ;;
  new-empty)
    exit 0
    ;;
  new-fail)
    printf '%s\n' "$STUB_NEW_TARGET"
    echo "simulated new failure" >&2
    exit 1
    ;;
  other-prints-dir)
    printf '%s\n' "$STUB_TARGET"
    exit 0
    ;;
esac
echo "unexpected stub mode: ${STUB_MODE:-}" >&2
exit 99
`)

	baseEnv := append(
		os.Environ(),
		"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"STUB_TARGET="+targetSpaced,
		"STUB_NEW_TARGET="+newSpaced,
	)

	for _, shell := range []string{"bash", "zsh"} {
		shellPath, err := exec.LookPath(shell)
		if err != nil {
			continue
		}
		initScript := getInitScript(shell)

		t.Run(shell, func(t *testing.T) {
			argsFile := filepath.Join(base, "args-"+shell+".txt")
			runStub := func(t *testing.T, mode, body string) (string, string, int) {
				t.Helper()
				script := initScript + "\n" + body
				args := []string{"-c", script}
				if shell == "bash" {
					args = []string{"--norc", "--noprofile", "-c", script}
				} else if shell == "zsh" {
					args = []string{"-f", "-c", script}
				}
				cmd := exec.Command(shellPath, args...)
				cmd.Dir = startDir
				cmd.Env = append(append([]string(nil), baseEnv...), "STUB_MODE="+mode, "STUB_ARGS_FILE="+argsFile)
				var stdout, stderr bytes.Buffer
				cmd.Stdout = &stdout
				cmd.Stderr = &stderr
				err := cmd.Run()
				code := 0
				if err != nil {
					if exitErr, ok := err.(*exec.ExitError); ok {
						code = exitErr.ExitCode()
					} else {
						t.Fatalf("run %s: %v", shell, err)
					}
				}
				return stdout.String(), stderr.String(), code
			}

			t.Run("no-arg cds into chosen path with spaces", func(t *testing.T) {
				stdout, stderr, code := runStub(t, "tui-pick", `set -eu; worktui; pwd -P`)
				if code != 0 || stderr != "" || stdout != targetSpaced+"\n" {
					t.Errorf("got code=%d stdout=%q stderr=%q, want code=0 stdout=%q", code, stdout, stderr, targetSpaced+"\n")
				}
			})

			t.Run("no-arg empty output does not cd", func(t *testing.T) {
				stdout, stderr, code := runStub(t, "tui-empty", `set -eu; worktui; pwd -P`)
				if code != 0 || stderr != "" || stdout != startDir+"\n" {
					t.Errorf("got code=%d stdout=%q stderr=%q, want code=0 stdout=%q", code, stdout, stderr, startDir+"\n")
				}
			})

			t.Run("no-arg non-zero exit does not cd and preserves exit code", func(t *testing.T) {
				stdout, stderr, code := runStub(t, "tui-fail-with-stdout", `set -eu; rc=0; worktui || rc=$?; printf '%d\n%s\n' "$rc" "$(pwd -P)"`)
				if code != 0 || stderr != "" || stdout != fmt.Sprintf("7\n%s\n", startDir) {
					t.Errorf("got code=%d stdout=%q stderr=%q, want rc=7 and cwd=%q", code, stdout, stderr, startDir)
				}
			})

			t.Run("new cds into created path with spaces and forwards args", func(t *testing.T) {
				stdout, stderr, code := runStub(t, "new-ok", `set -eu; worktui new feat/demo --base main; pwd -P`)
				if code != 0 || stderr != "" || stdout != newSpaced+"\n" {
					t.Errorf("got code=%d stdout=%q stderr=%q, want code=0 stdout=%q", code, stdout, stderr, newSpaced+"\n")
				}
				gotArgs, err := os.ReadFile(argsFile)
				if err != nil {
					t.Fatalf("read args file: %v", err)
				}
				if strings.TrimSpace(string(gotArgs)) != "new feat/demo --base main" {
					t.Errorf("forwarded args = %q, want %q", strings.TrimSpace(string(gotArgs)), "new feat/demo --base main")
				}
			})

			t.Run("new empty output does not cd", func(t *testing.T) {
				stdout, stderr, code := runStub(t, "new-empty", `set -eu; worktui new -h; pwd -P`)
				if code != 0 || stderr != "" || stdout != startDir+"\n" {
					t.Errorf("got code=%d stdout=%q stderr=%q, want code=0 stdout=%q", code, stdout, stderr, startDir+"\n")
				}
			})

			t.Run("new non-zero exit does not cd and preserves exit code", func(t *testing.T) {
				stdout, stderr, code := runStub(t, "new-fail", `rc=0; worktui new feat/fail || rc=$?; printf '%d\n%s\n' "$rc" "$(pwd -P)"`)
				if code != 0 || stdout != fmt.Sprintf("1\n%s\n", startDir) || !strings.Contains(stderr, "simulated new failure") {
					t.Errorf("got code=%d stdout=%q stderr=%q", code, stdout, stderr)
				}
			})

			t.Run("non-cd subcommand passes stdout through without cding", func(t *testing.T) {
				stdout, stderr, code := runStub(t, "other-prints-dir", `out="$(worktui rm feat/x)"; printf '%s\n%s\n' "$out" "$(pwd -P)"`)
				want := fmt.Sprintf("%s\n%s\n", targetSpaced, startDir)
				if code != 0 || stderr != "" || stdout != want {
					t.Errorf("got code=%d stdout=%q stderr=%q, want %q", code, stdout, stderr, want)
				}
			})
		})
	}
}
