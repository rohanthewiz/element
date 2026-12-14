#!/bin/sh
# Regenerates the yaegi stdlib symbol extracts in this directory.
# Keep the package list in sync with what element, serr, and the tutorial
# lessons need — every package here grows the wasm binary.
#
# A package the interpreted element/components sources import but that is
# missing here does not fail any build: `go build` compiles the real library
# natively, and yaegi only reports `unable to find source related to: "<pkg>"`
# at run time, on every snippet. After changing an import in the library, run
# each snippet through the native runner (see playground/README.md).
#
#   html — element.go / builder_funcs.go (TE, text escaping) and
#          components/multi_checkbox.go
#   io   — Builder.WriteTo(w io.Writer), and user programs writing to a Writer
set -eu
cd "$(dirname "$0")"

for pkg in bytes errors fmt html io math math/rand path/filepath regexp runtime \
	sort strconv strings sync sync/atomic time unicode unicode/utf8 \
	encoding/base64 encoding/json; do
	go run github.com/traefik/yaegi/cmd/yaegi extract "$pkg"
done
