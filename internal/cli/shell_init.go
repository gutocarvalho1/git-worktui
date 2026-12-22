package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

const posixShellInit = `worktui() {
  local dir="" rc=0
  if [ $# -eq 0 ]; then
    dir="$(command git worktui)" || rc=$?
    if [ "$rc" -eq 0 ] && [ -n "$dir" ]; then
      cd -- "$dir"
      return $?
    fi
    return "$rc"
  fi
  case "$1" in
    new|path)
      dir="$(command git worktui "$@")" || rc=$?
      if [ "$rc" -eq 0 ] && [ -n "$dir" ]; then
        cd -- "$dir"
        return $?
      fi
      return "$rc"
      ;;
    *)
      command git worktui "$@"
      ;;
  esac
}
`

const fishShellInit = `function worktui
    if test (count $argv) -eq 0
        set -l dir (command git worktui)
        set -l rc $status
        if test $rc -eq 0; and test -n "$dir"
            cd -- $dir
            return $status
        end
        return $rc
    end

    switch -- $argv[1]
        case new path
            set -l dir (command git worktui $argv)
            set -l rc $status
            if test $rc -eq 0; and test -n "$dir"
                cd -- $dir
                return $status
            end
            return $rc
        case '*'
            command git worktui $argv
    end
end
`

const pwshShellInit = "function worktui {\n" +
	"    if ($args.Count -eq 0 -or $args[0] -ceq 'new' -or $args[0] -ceq 'path') {\n" +
	"        $dir = (& git worktui @args | Out-String).TrimEnd(\"`r\", \"`n\")\n" +
	"        if ($LASTEXITCODE -eq 0 -and -not [string]::IsNullOrEmpty($dir)) {\n" +
	"            Set-Location -LiteralPath $dir\n" +
	"        }\n" +
	"        return\n" +
	"    }\n" +
	"    & git worktui @args\n" +
	"}\n"

func runShellInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("git-worktui shell-init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: git worktui shell-init <bash|zsh|fish|pwsh>")
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}

	if fs.NArg() != 1 {
		if fs.NArg() == 0 {
			fmt.Fprintln(stderr, "git-worktui shell-init: missing shell argument")
		} else {
			fmt.Fprintf(stderr, "git-worktui shell-init: unexpected arguments: %s\n", strings.Join(fs.Args()[1:], " "))
		}
		fs.Usage()
		return ExitUsage
	}

	var script string
	switch fs.Arg(0) {
	case "bash", "zsh":
		script = posixShellInit
	case "fish":
		script = fishShellInit
	case "pwsh":
		script = pwshShellInit
	default:
		fmt.Fprintf(stderr, "git-worktui shell-init: unsupported shell %q (supported: bash, zsh, fish, pwsh)\n", fs.Arg(0))
		fs.Usage()
		return ExitUsage
	}

	if _, err := io.WriteString(stdout, script); err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}

	return ExitOK
}
