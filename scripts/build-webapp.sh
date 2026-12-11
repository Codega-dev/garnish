#!/usr/bin/env bash
# build-webapp.sh — compile the garnish designer to WebAssembly and assemble the
# static web app (index.html + garnish.<hash>.wasm + .br + wasm_exec.js) into an
# output directory.
#
# The output is meant to be copied into the omni repo's webapp/ before
# `rpmbuild`, so the omni RPM ships the app at /usr/share/omni/webapp and serves
# it (OMNI_WEBAPP_DIR) at app.<domain>.
#
# Usage:
#   scripts/build-webapp.sh [OUT_DIR]        # default OUT_DIR: ./web/dist
#
# Toolchain: standard Go (GOOS=js GOARCH=wasm), NOT TinyGo, by choice.
# Upstream Ebiten cannot run under TinyGo — its builtin shader is generated
# with text/template, whose function calls (e.g. {{eq ...}}) require
# reflect.Value.Call, which TinyGo does not implement (it panics on the first
# frame, before the canvas appears) — but the fork garnish builds against
# (see the replace line in go.mod) builds that shader source without
# text/template, so that is not the reason. Standard Go is kept because
# TinyGo compiles the whole program in one pass with no incremental cache,
# which takes many minutes for garnish, and its size-optimised code runs
# slowly. The build uses -trimpath, so the content hash in the file name does
# not depend on the builder's directories or user name. The script prints the
# raw and Brotli sizes after each build and enforces SIZE_BUDGET_BYTES below,
# so the numbers live in the output and not in this comment. The build flags
# live in scripts/webapp.goflags (one list, also read by the conformance
# guard conformance/browser_link_test.go).
set -euo pipefail

# Budget: the 2026-11-25 build was 79020293 bytes; budget = that + 5%,
# rounded up to a whole MiB. Raise it only after finding what grew.
# This is the ceiling for the raw wasm in bytes; the check exists so growth
# is a decision someone makes.
SIZE_BUDGET_BYTES="${SIZE_BUDGET_BYTES:-83886080}"

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT_DIR="${1:-${REPO_ROOT}/web/dist}"

GOROOT="$(go env GOROOT)"
WASM_EXEC="${GOROOT}/lib/wasm/wasm_exec.js"
[ -f "${WASM_EXEC}" ] || WASM_EXEC="${GOROOT}/misc/wasm/wasm_exec.js"
[ -f "${WASM_EXEC}" ] || { echo "FATAL: wasm_exec.js not found under ${GOROOT}" >&2; exit 1; }

rm -rf "${OUT_DIR}"
mkdir -p "${OUT_DIR}"

# One go build argument per line of webapp.goflags; blank and # lines skipped.
GO_FLAGS=()
while IFS= read -r line || [ -n "${line}" ]; do
    case "${line}" in
        ''|'#'*) continue ;;
    esac
    GO_FLAGS+=("${line}")
done < "${REPO_ROOT}/scripts/webapp.goflags"

echo "==> Building garnish.wasm with standard Go (GOOS=js GOARCH=wasm), flags from scripts/webapp.goflags:"
printf '      %s\n' "${GO_FLAGS[@]}"
CGO_ENABLED=0 GOOS=js GOARCH=wasm go build "${GO_FLAGS[@]}" -o "${OUT_DIR}/garnish.wasm" "${REPO_ROOT}/cmd/garnish"

RAW_SIZE="$(wc -c < "${OUT_DIR}/garnish.wasm")"
RAW_SIZE="${RAW_SIZE//[[:space:]]/}"
RAW_MIB="$(awk "BEGIN {printf \"%.1f\", ${RAW_SIZE} / 1048576}")"
echo "==> garnish.wasm raw size: ${RAW_SIZE} bytes (${RAW_MIB} MiB)"
BUDGET_PCT="$(awk "BEGIN {printf \"%.1f\", ${RAW_SIZE} * 100 / ${SIZE_BUDGET_BYTES}}")"
echo "==> ${BUDGET_PCT}% of the ${SIZE_BUDGET_BYTES}-byte budget, $((SIZE_BUDGET_BYTES - RAW_SIZE)) bytes of headroom"
if [ "${RAW_SIZE}" -gt "${SIZE_BUDGET_BYTES}" ]; then
    OVER_BY="$((RAW_SIZE - SIZE_BUDGET_BYTES))"
    {
        echo "ERROR: the raw wasm is ${RAW_SIZE} bytes, the budget is ${SIZE_BUDGET_BYTES} bytes, so it is over by ${OVER_BY} bytes."
        echo "The budget is the SIZE_BUDGET_BYTES variable at the top of scripts/build-webapp.sh; find what grew before raising it."
    } >&2
    rm -f "${OUT_DIR}/garnish.wasm"
    exit 1
fi

# Content-fingerprint the wasm so index.html (served no-cache) can point at an
# immutable, long-cached URL. A redeploy with new bytes yields a new filename,
# which the browser must fetch — no stale-cache problem, no ETag round-trip.
HASH="$(sha256sum "${OUT_DIR}/garnish.wasm" | cut -c1-12)"
WASM_NAME="garnish.${HASH}.wasm"
mv "${OUT_DIR}/garnish.wasm" "${OUT_DIR}/${WASM_NAME}"
echo "==> Fingerprinted wasm: ${WASM_NAME}"

echo "==> Copying wasm_exec.js + index.html (pointing at ${WASM_NAME})"
cp "${WASM_EXEC}" "${OUT_DIR}/wasm_exec.js"
sed "s/garnish\.wasm/${WASM_NAME}/g" "${REPO_ROOT}/web/index.html" > "${OUT_DIR}/index.html"

# Precompress the wasm with Brotli. omni serves <name>.wasm.br with
# Content-Encoding: br when the browser accepts it. Built once here, never
# on the fly. -q 11 is max ratio.
if command -v brotli >/dev/null; then
    echo "==> Brotli-compressing ${WASM_NAME} (-q 11)…"
    brotli -q 11 -f -k -o "${OUT_DIR}/${WASM_NAME}.br" "${OUT_DIR}/${WASM_NAME}"
    BR_SIZE="$(wc -c < "${OUT_DIR}/${WASM_NAME}.br")"
    BR_SIZE="${BR_SIZE//[[:space:]]/}"
    BR_MIB="$(awk "BEGIN {printf \"%.1f\", ${BR_SIZE} / 1048576}")"
    BR_PCT="$((BR_SIZE * 100 / RAW_SIZE))"
    echo "==> Brotli size: ${BR_SIZE} bytes (${BR_MIB} MiB, ${BR_PCT}% of raw)"
else
    echo "==> brotli not found; skipping precompression (omni serves the raw wasm)" >&2
fi

echo "==> Web app assembled in ${OUT_DIR}:"
ls -la "${OUT_DIR}"
echo
echo "Next: copy these into the omni repo's webapp/ and rebuild the RPM, e.g."
echo "  cp -a ${OUT_DIR}/. ../omni/webapp/"
