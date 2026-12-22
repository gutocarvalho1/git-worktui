package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

const posixShellInit = `gwt() {
  local dir="" rc=0
  if [ $# -eq 0 ]; then
    dir="$(command git wt)" || rc=$?
    if [ "$rc" -eq 0 ] && [ -n "$dir" ]; then
      cd -- "$dir"
      return $?
    fi
    return "$rc"
  fi
  case "$1" in
    new|path)
      dir="$(command git wt "$@")" || rc=$?
      if [ "$rc" -eq 0 ] && [ -n "$dir" ]; then
        cd -- "$dir"
        return $?
      fi
      return "$rc"
      ;;
    *)
      command git wt "$@"
      ;;
  esac
}
`

const fishShellInit = `function gwt
    if test (count $argv) -eq 0
        set -l dir (command git wt)
        set -l rc $status
        if test $rc -eq 0; and test -n "$dir"
            cd -- $dir
            return $status
        end
        return $rc
    end

    switch -- $argv[1]
        case new path
            set -l dir (command git wt $argv)
            set -l rc $status
            if test $rc -eq 0; and test -n "$dir"
                cd -- $dir
                return $status
            end
            return $rc
        case '*'
            command git wt $argv
    end
end
`

const pwshShellInit = "function gwt {\n" +
	"    if ($args.Count -eq 0 -or $args[0] -ceq 'new' -or $args[0] -ceq 'path') {\n" +
	"        $dir = (& git wt @args | Out-String).TrimEnd(\"`r\", \"`n\")\n" +
	"        if ($LASTEXITCODE -eq 0 -and -not [string]::IsNullOrEmpty($dir)) {\n" +
	"            Set-Location -LiteralPath $dir\n" +
	"        }\n" +
	"        return\n" +
	"    }\n" +
	"    & git wt @args\n" +
	"}\n"

func runShellInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("git-wt shell-init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: git wt shell-init <bash|zsh|fish|pwsh>")
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}

	if fs.NArg() != 1 {
		if fs.NArg() == 0 {
			fmt.Fprintln(stderr, "git-wt shell-init: missing shell argument")
		} else {
			fmt.Fprintf(stderr, "git-wt shell-init: unexpected arguments: %s\n", strings.Join(fs.Args()[1:], " "))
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
		fmt.Fprintf(stderr, "git-wt shell-init: unsupported shell %q (supported: bash, zsh, fish, pwsh)\n", fs.Arg(0))
		fs.Usage()
		return ExitUsage
	}

	if _, err := io.WriteString(stdout, script); err != nil {
		fmt.Fprintf(stderr, "git-wt: %v\n", err)
		return ExitError
	}

	return ExitOK
}
