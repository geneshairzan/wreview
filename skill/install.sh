#!/usr/bin/env bash
# Installs the wreview skills for every project on this machine:
# symlinks in ~/.claude/skills and a private config file (mode 600) holding URL and token.
# Usage: WREVIEW_URL=https://... WREVIEW_TOKEN=wr_... skill/install.sh
set -euo pipefail

src="$(cd "$(dirname "$0")" && pwd)"
cfg="$HOME/.config/wreview/env"
mkdir -p "$HOME/.claude/skills" "$(dirname "$cfg")"

# Replace the old single "wreview" link if it points at this repo.
old="$HOME/.claude/skills/wreview"
[ -L "$old" ] && rm "$old"

for s in wreview-read wreview-write; do
  ln -sfn "$src/$s" "$HOME/.claude/skills/$s"
  echo "skill: $HOME/.claude/skills/$s -> $src/$s"
done

if [ -n "${WREVIEW_URL:-}" ] && [ -n "${WREVIEW_TOKEN:-}" ]; then
  (umask 077; printf "WREVIEW_URL='%s'\nWREVIEW_TOKEN='%s'\n" "${WREVIEW_URL%/}" "$WREVIEW_TOKEN" > "$cfg")
  chmod 600 "$cfg"
  echo "config: $cfg"
elif [ ! -f "$cfg" ]; then
  echo "no config yet: run again with WREVIEW_URL and WREVIEW_TOKEN set to write $cfg"
fi
