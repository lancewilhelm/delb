#!/usr/bin/env bash
# Usage: drive.sh <run-name> <journey.mjs> [journey args...]
# Runs a journey script against this run's server with the run's URL,
# worktree, and evidence directory in the environment. Run doctor.sh first.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
source "$here/common.sh"
resolve_run "${1:-}"
script=${2:?usage: drive.sh <run-name> <journey.mjs> [args...]}
shift 2
[[ -f $state/url ]] || die "run $name is not launched; run launch.sh $name"
[[ -f $script ]] || script="$here/journeys/$script"
[[ -f $script ]] || die "no journey at $script"
DELB_VERIFY_URL=$(cat "$state/url") DELB_VERIFY_DIR=$wt DELB_VERIFY_EVIDENCE=$evidence \
  node "$script" "$@"
