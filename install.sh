#!/bin/sh
# Builds redline and adds it to Rex. Safe to run again after a change.
set -eu
cd "$(dirname "$0")"

bin="$HOME/.local/bin"
conf="${XDG_CONFIG_HOME:-$HOME/.config}/rex"
mkdir -p "$bin" "$conf"

go build -o "$bin/redline.new" .
mv "$bin/redline.new" "$bin/redline" # a running reviewer keeps its old file
cp rex/redline.lua "$conf/redline.lua"

init="$conf/init.lua"
touch "$init"
if ! grep -q 'require("redline")' "$init"; then
  cp "$init" "$init.before-redline"
  cat >> "$init" <<'LUA'

-- Markdown review. The actions are in redline.lua.
require("redline")
rex.bind("ctrl+j>m", "redline")
rex.bind("ctrl+j>shift+m", "redline_latest")
LUA
  echo "Added to $init. The old file is $init.before-redline"
fi

rex config check
rex config reload
echo "Ready. Press ctrl+j m in Rex, or run: redline FILE"
