#!/usr/bin/env bash
# Usage: launch.sh <run-name> [port]
# Creates a disposable worktree from HEAD plus the source checkout's uncommitted
# and untracked (non-ignored) changes, builds it, creates the synthetic demo
# database, and starts bin/delb on loopback in the background.
# Prints the URL, worktree, and evidence paths when the app is usable.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
source "$here/common.sh"
resolve_run "${1:-}"
port=${2:-${DELB_VERIFY_PORT:-}}

[[ -e $wt ]] && die "$wt already exists. Run doctor.sh $name to reuse it, or cleanup.sh $name first."
command -v pnpm >/dev/null || die "pnpm is not on PATH"
command -v go >/dev/null || die "go is not on PATH"

echo "==> worktree $wt (from $(git -C "$src" rev-parse --short HEAD))"
git -C "$src" worktree add --detach "$wt" HEAD >/dev/null
mkdir -p "$state" "$evidence"
echo "$src" >"$state/source"
git -C "$src" rev-parse HEAD >"$state/source-commit"

# Overlay the work in progress so the run verifies what the agent is changing.
git -C "$src" diff --binary HEAD >"$state/overlay.patch"
if [[ -s $state/overlay.patch ]]; then
  git -C "$wt" apply --binary "$state/overlay.patch"
  echo "==> applied uncommitted changes ($(git -C "$wt" diff --stat HEAD | tail -1))"
fi
git -C "$src" ls-files --others --exclude-standard -z >"$state/untracked.list"
if [[ -s $state/untracked.list ]]; then
  (cd "$src" && rsync -a --from0 --files-from="$state/untracked.list" ./ "$wt/")
  echo "==> copied $(tr -cd '\0' <"$state/untracked.list" | wc -c | tr -d ' ') untracked files"
fi
shasum -a 256 "$state/overlay.patch" | cut -d' ' -f1 >"$state/overlay.sha"

cd "$wt"
echo "==> pnpm install"
pnpm install --frozen-lockfile --prefer-offline >"$state/install.log" 2>&1 || die "pnpm install failed; see $state/install.log"
echo "==> pnpm build (web app and bin/delb)"
pnpm build >"$state/build.log" 2>&1 || die "pnpm build failed; see $state/build.log"
echo "==> synthetic demo database"
node review/setup-demo.mjs >"$state/setup.log" 2>&1 || die "demo setup failed; see $state/setup.log"

if [[ -z $port ]]; then
  port=$(node -e "const s=require('net').createServer();s.listen(0,'127.0.0.1',()=>{console.log(s.address().port);s.close()})")
fi
[[ $(http_code "http://127.0.0.1:$port/") == 000 ]] || die "port $port is already in use"
echo "$port" >"$state/port"

echo "==> starting bin/delb on 127.0.0.1:$port"
DELB_REVIEW_PORT=$port nohup node review/start-demo.mjs >"$state/server.log" 2>&1 </dev/null &
echo $! >"$state/launcher.pid"

base="http://127.0.0.1:$port"
for _ in $(seq 1 150); do
  if ! kill -0 "$(cat "$state/launcher.pid")" 2>/dev/null; then
    cat "$state/server.log" >&2
    die "server exited during startup"
  fi
  # Usable means the API answers guests with 401 and the SPA shell is served.
  if [[ $(http_code "$base/api/books") == 401 ]] && curl -s -m 2 "$base/" | grep -q 'id="app"'; then
    pgrep -P "$(cat "$state/launcher.pid")" >"$state/server.pid" || true
    echo "$base" >"$state/url"
    echo
    echo "READY $base"
    echo "worktree: $wt"
    echo "evidence: $evidence"
    exit 0
  fi
  sleep 0.2
done
die "server did not become ready within 30s; see $state/server.log"
