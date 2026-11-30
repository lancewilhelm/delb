# Shared paths for the verify-delb helpers. Source this file; do not run it.
# Every run has a name (lowercase letters, digits, and dashes). The name sets:
#   worktree  <parent of source checkout>/delb-verify-<name>   (disposable, removed by cleanup)
#   evidence  <parent of source checkout>/delb-verify-evidence/<name>   (kept after cleanup)
# Override the roots with DELB_VERIFY_ROOT and DELB_VERIFY_EVIDENCE.

die() {
  echo "verify-delb: $*" >&2
  exit 1
}

resolve_run() {
  name=${1:-}
  [[ $name =~ ^[a-z0-9][a-z0-9-]*$ ]] || die "run name must match [a-z0-9-]+ (got '${name}')"
  src=$(git rev-parse --show-toplevel 2>/dev/null) || die "run this from inside a Delb checkout"
  [[ -f $src/cmd/delb/main.go || -d $src/cmd/delb ]] || die "$src is not a Delb checkout"
  # A run started from a verification worktree must still resolve to its source checkout.
  if [[ -f $src/.verify/source ]]; then src=$(cat "$src/.verify/source"); fi
  parent=$(dirname "$src")
  wt="${DELB_VERIFY_ROOT:-$parent}/delb-verify-$name"
  evidence="${DELB_VERIFY_EVIDENCE:-$parent/delb-verify-evidence}/$name"
  state="$wt/.verify"
}

http_code() {
  curl -s -o /dev/null -m 2 -w '%{http_code}' "$1" 2>/dev/null || true
}
