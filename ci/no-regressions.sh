#!/usr/bin/env bash
# Run an adapter against the vectors and fail if a vector recorded as
# passing in crosscheck/<name>.json fails now. Failures of other vectors are
# findings (FINDINGS.md) and are reported, not fatal.
#
# usage: ci/no-regressions.sh <name>   (runs ./bin/adapter-<name>)
set -euo pipefail
name=$1
got=$(mktemp)
status=0
./bin/m17harness run -adapter "./bin/adapter-$name" -json "harness-$name.json" -record "$got" || status=$?
# The harness exits 1 when a vector fails; anything else is an error.
if [ "$status" -ne 0 ] && [ "$status" -ne 1 ]; then
	echo "harness exited $status" >&2
	exit "$status"
fi
missing=$(comm -23 \
	<(jq -r '.matched[]' "crosscheck/$name.json" | sort) \
	<(jq -r '.matched[]' "$got" | sort))
if [ -n "$missing" ]; then
	echo "regressions: vectors recorded as passing in crosscheck/$name.json now fail:" >&2
	echo "$missing" >&2
	exit 1
fi
echo "no regressions against crosscheck/$name.json"
