#!/bin/sh
# Build the comparison commands: build.sh OUT_DIR BLOOD_DB. Needs blood 0.0.24 on PATH.
set -eu
cd "$(dirname "$0")/.."
go build -trimpath -ldflags="-s -w" -o "$1/go-bench" ./go/bench
(cd blood && blood --db "$2" build -o "$1/blood-bench")
go build -trimpath -ldflags="-s -w" -o "$1/go-api" ./go/api
go build -trimpath -ldflags="-s -w" -o "$1/go-boundary" ./go/boundary
(cd blood-api && blood --db "$2-api" build -o "$1/blood-api")
