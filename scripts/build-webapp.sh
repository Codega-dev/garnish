#!/usr/bin/env bash
# build-webapp.sh — compile the garnish designer to WebAssembly and assemble the
# static web app (index.html + garnish.<hash>.wasm + .br + wasm_exec.js +
# projectfs.<hash>.js + voice-capture.<hash>.js + fonts/) into an output directory.
#
# The output is published through the omni MCP server with the `app_upload`
# and `app_publish` tools (the signed-in session is the caller; no API key is
# involved); it is no longer shipped inside the omni RPM.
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

# Budget: 110 MB (110000000 bytes), set 2026-12-28. Raise it only after
# finding what grew. The 2026-12-24 build was 86846546 bytes; the growth
# since was about half the Ebiten fork update, the rest mostly new features
# and other library updates (the 2026-12-25 build was 90932081 bytes).
# The Go 1.27 / x/tools v0.54.0 bump did not grow it: 91300352 bytes before
# the bump, 91300328 bytes after. The 2026-12-28 build was 99067937 bytes, 99.1%
# of the earlier 100 MB budget, so the owner raised it; what grew since
# 2026-12-25 was not measured.
SIZE_BUDGET_BYTES="${SIZE_BUDGET_BYTES:-110000000}"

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

# The browser's file system goes under a content-hashed name too: the server lets
# browsers cache every .js file for a year.
PROJECTFS_SRC="${REPO_ROOT}/web/projectfs.js"
PROJECTFS_HASH="$(sha256sum "${PROJECTFS_SRC}" | cut -c1-12)"
PROJECTFS_NAME="projectfs.${PROJECTFS_HASH}.js"

echo "==> Copying wasm_exec.js, ${PROJECTFS_NAME} + index.html (pointing at ${WASM_NAME})"
cp "${WASM_EXEC}" "${OUT_DIR}/wasm_exec.js"
cp "${PROJECTFS_SRC}" "${OUT_DIR}/${PROJECTFS_NAME}"
sed -e "s/garnish\.wasm/${WASM_NAME}/g" -e "s/projectfs\.js/${PROJECTFS_NAME}/g" \
    "${REPO_ROOT}/web/index.html" > "${OUT_DIR}/index.html"

# Copy the voice capture worklet under its content-hashed name, matching
# app/voice.captureWorkletPath. It must be a file of its own: the page's
# Content-Security-Policy refuses scripts from blob: URLs.
echo "==> Copying the voice capture worklet"
WORKLET_SRC="${REPO_ROOT}/app/voice/voice-capture.js"
WORKLET_HASH="$(sha256sum "${WORKLET_SRC}" | cut -c1-12)"
cp "${WORKLET_SRC}" "${OUT_DIR}/voice-capture.${WORKLET_HASH}.js"

# Copy the bundled design fonts under their on-demand asset names (base.hash.ttf)
# so the browser build can fetch each on first use. Hashes are the first 12 hex
# digits of the file's SHA-256, matching app/fonts.AssetPath.
echo "==> Copying bundled fonts to ${OUT_DIR}/fonts/"
mkdir -p "${OUT_DIR}/fonts"
for src in "${REPO_ROOT}/app/fonts"/*.ttf; do
    [ -e "${src}" ] || continue
    base="$(basename "${src}" .ttf)"
    hash="$(sha256sum "${src}" | cut -c1-12)"
    name="${base}.${hash}.ttf"
    cp "${src}" "${OUT_DIR}/fonts/${name}"
    if command -v brotli >/dev/null; then
        brotli -q "${BROTLI_QUALITY:-11}" -f -k -o "${OUT_DIR}/fonts/${name}.br" "${OUT_DIR}/fonts/${name}"
    fi
done

# Precompress the wasm with Brotli. omni serves <name>.wasm.br with
# Content-Encoding: br when the browser accepts it. Built once here, never
# on the fly. BROTLI_QUALITY=1 is for a build nobody downloads.
if command -v brotli >/dev/null; then
    echo "==> Brotli-compressing ${WASM_NAME} (-q ${BROTLI_QUALITY:-11})…"
    brotli -q "${BROTLI_QUALITY:-11}" -f -k -o "${OUT_DIR}/${WASM_NAME}.br" "${OUT_DIR}/${WASM_NAME}"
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
echo "==> Fonts:"
ls -la "${OUT_DIR}/fonts"
echo
echo "Next: publish the built app in ${OUT_DIR} through the omni MCP server:"
echo "  1. Call app_upload with the files under ${OUT_DIR}; it returns one upload address per file."
echo "  2. PUT each file to the address it returns."
echo "  3. Call app_publish to make the version live."
