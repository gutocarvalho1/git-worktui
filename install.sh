#!/bin/sh
# Installs git-worktui from GitHub Releases on Linux and macOS, without sudo.
#
#   curl -fsSL https://raw.githubusercontent.com/gutocarvalho1/git-worktui/main/install.sh | sh
#
# Optional environment variables:
#   GIT_WORKTUI_VERSION      version to install, such as 0.1.0 (default: latest)
#   GIT_WORKTUI_INSTALL_DIR  target directory (default: ~/.local/bin)

set -eu

releases="https://github.com/gutocarvalho1/git-worktui/releases"

fail() {
  echo "git-worktui install: $*" >&2
  exit 1
}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -d ' ' -f 1
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | cut -d ' ' -f 1
  else
    fail "sha256sum or shasum is required to verify the download"
  fi
}

# Everything runs from main, so a partly downloaded script does nothing.
main() {
  for tool in curl tar; do
    command -v "$tool" >/dev/null 2>&1 || fail "$tool is required"
  done

  case "$(uname -s)" in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) fail "unsupported system $(uname -s); see $releases" ;;
  esac
  case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) fail "unsupported architecture $(uname -m); see $releases" ;;
  esac

  version="${GIT_WORKTUI_VERSION:-}"
  if [ -z "$version" ]; then
    # /releases/latest redirects to /releases/tag/v<version>.
    latest="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "$releases/latest")" ||
      fail "could not find the latest release"
    version="${latest##*/}"
  fi
  version="${version#v}"

  if [ -n "${GIT_WORKTUI_INSTALL_DIR:-}" ]; then
    dir="$GIT_WORKTUI_INSTALL_DIR"
  else
    dir="${HOME:?HOME is not set}/.local/bin"
  fi

  tmp="$(mktemp -d)"
  trap 'rm -rf "${tmp:?}"' EXIT
  trap 'exit 1' HUP INT TERM

  archive="git-worktui_${version}_${os}_${arch}.tar.gz"
  echo "Downloading git-worktui $version ($os/$arch)..."
  curl -fsSL -o "$tmp/$archive" "$releases/download/v$version/$archive" ||
    fail "could not download $archive"
  curl -fsSL -o "$tmp/checksums.txt" "$releases/download/v$version/checksums.txt" ||
    fail "could not download checksums.txt"

  expected="$(awk -v name="$archive" '$2 == name { print $1 }' "$tmp/checksums.txt")"
  [ -n "$expected" ] || fail "no checksum listed for $archive"
  actual="$(sha256 "$tmp/$archive")"
  [ "$actual" = "$expected" ] || fail "checksum mismatch for $archive; nothing was installed"

  tar -xzf "$tmp/$archive" -C "$tmp" git-worktui
  mkdir -p "$dir" || fail "could not create $dir"
  # Copy then rename, so an existing binary is replaced in one step.
  cp "$tmp/git-worktui" "$dir/.git-worktui.new" || fail "could not write to $dir"
  chmod 755 "$dir/.git-worktui.new"
  mv -f "$dir/.git-worktui.new" "$dir/git-worktui"
  echo "Installed $("$dir/git-worktui" --version) to $dir/git-worktui"

  case ":$PATH:" in
    *":$dir:"*) echo "Run 'git worktui' inside a Git repository to start." ;;
    *) echo "Add $dir to your PATH, then run 'git worktui' inside a Git repository." ;;
  esac
}

main "$@"
