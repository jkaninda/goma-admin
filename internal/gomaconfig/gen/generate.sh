#!/usr/bin/env bash
# Regenerates internal/gomaconfig/schema.json from a Goma Gateway release.
#
#   internal/gomaconfig/gen/generate.sh /path/to/goma-gateway [tag]
#
# The tag (default: the checkout's latest tag) is exported with `git archive`
# into a temporary directory, so the gateway checkout itself is never modified.
set -euo pipefail

src=${1:?usage: generate.sh /path/to/goma-gateway [tag]}
tag=${2:-$(git -C "$src" describe --tags --abbrev=0)}
here=$(cd "$(dirname "$0")" && pwd)
out="$here/../schema.json"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

git -C "$src" archive "$tag" | tar -x -C "$tmp"
# The ignore build tag keeps the template out of Goma Admin's own build; drop
# it in the overlaid copy so the gateway's test run compiles it.
sed '/^\/\/go:build ignore$/d' "$here/dump_schema_test.go.tmpl" > "$tmp/zz_dump_schema_test.go"
printf '{"Replace":{"%s":"%s"}}' "$tmp/internal/zz_dump_schema_test.go" "$tmp/zz_dump_schema_test.go" > "$tmp/overlay.json"

(cd "$tmp" && GOMA_VERSION="$tag" SCHEMA_OUT="$out" \
	go test -overlay "$tmp/overlay.json" ./internal -run '^TestDumpSchema$' -count=1)
echo "wrote $out from goma-gateway $tag"
