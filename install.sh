#!/bin/sh
# Installs redline in ~/.local/bin, and its actions in Rex when Rex is there.
#   install.sh           download the latest release
#   install.sh --build   build this checkout (needs Go)
set -eu

say() { echo "redline: $*" >&2; }

download() {
  case "$(uname -s)" in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) say "there is no download for $(uname -s)"; exit 1 ;;
  esac
  case "$(uname -m)" in
    arm64 | aarch64) arch=arm64 ;;
    x86_64 | amd64) arch=amd64 ;;
    *) say "there is no download for $(uname -m)"; exit 1 ;;
  esac
  # A shell running under Rosetta says x86_64 on an Apple chip.
  if [ "$os" = darwin ] && [ "$(sysctl -n hw.optional.arm64 2>/dev/null)" = 1 ]; then arch=arm64; fi

  from="${REDLINE_DOWNLOAD:-https://github.com/fouadmen/redline/releases/latest/download}"
  file="redline-$os-$arch.tar.gz"
  curl -fsSL -o "$tmp/$file" "$from/$file"
  curl -fsSL -o "$tmp/checksums.txt" "$from/checksums.txt"

  sum="sha256sum"
  command -v sha256sum >/dev/null || sum="shasum -a 256"
  want=$(awk -v f="$file" '$2 == f { print $1 }' "$tmp/checksums.txt")
  got=$($sum "$tmp/$file" | cut -d ' ' -f 1)
  if [ -z "$want" ] || [ "$want" != "$got" ]; then
    say "the download is damaged, so nothing was installed. Try again"
    exit 1
  fi
  tar -xzf "$tmp/$file" -C "$tmp"
}

add_to_rex() {
  if ! rex config check >/dev/null 2>&1; then
    say "the Rex actions were not added. Fix what \"rex config check\" reports, then run this again"
    exit 1
  fi
  conf="${XDG_CONFIG_HOME:-$HOME/.config}/rex"
  mkdir -p "$conf"
  cp "$tmp/redline.lua" "$conf/redline.lua"

  init="$conf/init.lua"
  touch "$init"
  if ! grep -q 'require("redline")' "$init"; then
    cp "$init" "$init.before-redline"
    cat >> "$init" <<'LUA'

require("redline")
rex.bind("ctrl+j>m", "redline")
rex.bind("ctrl+j>shift+m", "redline_latest")
LUA
    echo "Added the Rex actions to $init. The old file is $init.before-redline"
  fi

  rex config check
  rex config reload --autostart=false || echo "Rex isn't running. It loads the actions when it starts."
  echo "In Rex, press ctrl+j m."
}

# Everything runs from here, so a download that stops halfway runs nothing.
main() {
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT

  case "${1:-}" in
    "") download ;;
    --build)
      cd "$(dirname "$0")"
      go build -trimpath -ldflags "-s -w" -o "$tmp/redline" .
      cp rex/redline.lua "$tmp/redline.lua"
      ;;
    *) say "usage: install.sh [--build]"; exit 1 ;;
  esac

  bin="$HOME/.local/bin"
  mkdir -p "$bin"
  cp "$tmp/redline" "$bin/redline.new"
  chmod 755 "$bin/redline.new"
  mv "$bin/redline.new" "$bin/redline" # a running reviewer keeps its old file
  echo "Installed $bin/redline"
  case ":$PATH:" in
    *":$bin:"*) ;;
    *) echo "Add $bin to your PATH to run it from anywhere." ;;
  esac

  if command -v rex >/dev/null; then add_to_rex; fi
}

main "$@"
