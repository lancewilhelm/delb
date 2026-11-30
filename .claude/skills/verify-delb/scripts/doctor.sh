#!/usr/bin/env bash
# Usage: doctor.sh <run-name>
# Read-only. Exits 0 only when this run's instance is worth driving.
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
source "$here/common.sh"
resolve_run "${1:-}"

fail=0
ok() { echo "ok    $*"; }
bad() {
  echo "FAIL  $*"
  fail=1
}

[[ -d $wt ]] && ok "worktree $wt" || {
  bad "no worktree at $wt (run launch.sh $name)"
  exit 1
}
[[ $(cat "$wt/review/demo/.synthetic-review" 2>/dev/null) == synthetic-delb-review ]] &&
  ok "synthetic demo marker present" || bad "synthetic demo marker missing: this is not a disposable demo"
[[ -f $state/port && -f $state/launcher.pid ]] || {
  bad "no launch state in $state"
  exit 1
}
port=$(cat "$state/port")
base="http://127.0.0.1:$port"
lpid=$(cat "$state/launcher.pid")
spid=$(cat "$state/server.pid" 2>/dev/null || true)

kill -0 "$lpid" 2>/dev/null && ok "launcher pid $lpid alive" || bad "launcher pid $lpid is not running"
if [[ -n $spid ]] && kill -0 "$spid" 2>/dev/null; then
  ok "server pid $spid alive ($(ps -o command= -p "$spid" | cut -c1-80))"
else
  bad "server pid '${spid}' is not running"
fi
listener=$(lsof -nP -iTCP:"$port" -sTCP:LISTEN -t 2>/dev/null | head -1)
[[ -n $spid && $listener == "$spid" ]] && ok "port $port is owned by this run's server" ||
  bad "port $port listener is '${listener}', expected server pid '${spid}'"
[[ $(http_code "$base/api/books") == 401 ]] && ok "GET /api/books as guest returns 401" || bad "GET /api/books as guest did not return 401"
curl -s -m 2 "$base/" | grep -q 'id="app"' && ok "GET / serves the app shell" || bad "GET / does not serve the app shell"

# Is the build current with the source checkout?
src_now=$(git -C "$src" rev-parse HEAD)
overlay_now=$(git -C "$src" diff --binary HEAD | shasum -a 256 | cut -d' ' -f1)
if [[ $src_now == "$(cat "$state/source-commit")" && $overlay_now == "$(cat "$state/overlay.sha")" ]]; then
  ok "build matches source HEAD $(git -C "$src" rev-parse --short HEAD) and its uncommitted changes"
else
  echo "STALE source changed since launch (HEAD or uncommitted diff). Clean up and relaunch to verify the new code."
  fail=1
fi
echo "url:      $base"
echo "evidence: $evidence"
exit $fail
