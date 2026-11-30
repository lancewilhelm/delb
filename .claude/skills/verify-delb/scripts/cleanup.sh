#!/usr/bin/env bash
# Usage: cleanup.sh <run-name>
# Stops the processes this run started (by recorded pid, never by name) and
# removes its disposable worktree. The evidence directory is kept.
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
source "$here/common.sh"
resolve_run "${1:-}"

if [[ ! -d $wt ]]; then
  echo "no worktree at $wt"
else
  # Refuse anything that is not a verification worktree.
  [[ $(basename "$wt") == delb-verify-* ]] || die "refusing to remove $wt"
  [[ -f $state/source ]] || die "$wt has no .verify/source; not created by launch.sh"
  for f in launcher.pid server.pid; do
    pid=$(cat "$state/$f" 2>/dev/null || true)
    [[ -n $pid ]] && kill -0 "$pid" 2>/dev/null && kill -TERM "$pid" && echo "sent SIGTERM to $f $pid"
  done
  for _ in $(seq 1 50); do
    alive=0
    for f in launcher.pid server.pid; do
      pid=$(cat "$state/$f" 2>/dev/null || true)
      [[ -n $pid ]] && kill -0 "$pid" 2>/dev/null && alive=1
    done
    [[ $alive == 0 ]] && break
    sleep 0.2
  done
  [[ $alive == 0 ]] || die "recorded processes still running after 10s; inspect $state/*.pid"
  port=$(cat "$state/port" 2>/dev/null || true)
  [[ -z $port || -z $(lsof -nP -iTCP:"$port" -sTCP:LISTEN -t 2>/dev/null) ]] || echo "warning: port $port still has a listener"
  # Keep the server log with the evidence before the worktree goes away.
  mkdir -p "$evidence"
  cp "$state/server.log" "$evidence/server.log" 2>/dev/null || true
  git -C "$(cat "$state/source")" worktree remove --force "$wt" && echo "removed $wt"
  git -C "$src" worktree prune
fi

if [[ -d $evidence ]]; then
  echo "evidence kept at $evidence:"
  ls -1 "$evidence" | sed 's/^/  /'
else
  echo "no evidence directory at $evidence"
fi
