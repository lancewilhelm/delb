#!/bin/bash
# Build the WebAssembly module and the static Linux commands from macOS:
#
#   build-cross.sh OUT_DIR BLOOD_DB ZIG MUSL_SYSROOT
#
# Apple's clang has no linker for either target, so Zig 0.17.1 supplies both. MUSL_SYSROOT is a copy
# of usr/include and usr/lib from Alpine (arm64) with the packages musl-dev and gcc installed.
# Blood 0.0.24 passes clang arguments that `zig cc` refuses, so the wrappers below translate them.
set -euo pipefail
cd "$(dirname "$0")/.."
out=$1 db=$2 zig=$3 sysroot=$4
wrap=$(mktemp -d)
trap 'rm -rf "$wrap"' EXIT
gcc=$(echo "$sysroot"/usr/lib/gcc/aarch64-alpine-linux-musl/*)

cat > "$wrap/wasm-cc" <<END
#!/bin/bash
a=(); for x in "\$@"; do case "\$x" in --) ;; --target=wasm32-unknown-unknown) a+=(-target wasm32-freestanding) ;; *) a+=("\$x") ;; esac; done
exec "$zig" cc "\${a[@]}"
END
printf '#!/bin/sh\nexec "%s" wasm-ld "$@"\n' "$zig" > "$wrap/wasm-ld"
printf '#!/bin/sh\nexec "%s" ld.lld "$@"\n' "$zig" > "$wrap/ld.lld"
cat > "$wrap/musl-cc" <<END
#!/bin/bash
case " \$* " in *" -c "*|*" --version "*|*" -print"*|*" -dump"*) exec /usr/bin/clang "\$@" ;; esac
exec /usr/bin/clang -fuse-ld="$wrap/ld.lld" -B"$gcc" -L"$gcc" -Wno-unused-command-line-argument "\$@"
END
chmod +x "$wrap"/*

(cd blood && BLOOD_CC=$wrap/wasm-cc BLOOD_WASM_LD=$wrap/wasm-ld \
  blood --db "$db" build delbport --emit cdylib --target wasm32-unknown-unknown -o "$out/delbport.wasm")
export BLOOD_CC=$wrap/musl-cc BLOOD_MUSL_SYSROOT=$sysroot
(cd blood && blood --db "$db" build --target aarch64-unknown-linux-musl -o "$out/blood-bench-linux")
(cd blood-api && blood --db "$db-api" build --target aarch64-unknown-linux-musl -o "$out/blood-api-linux")
rm -f blood/a.o # an empty file that the WebAssembly link leaves behind
