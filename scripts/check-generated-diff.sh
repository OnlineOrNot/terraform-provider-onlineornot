#!/usr/bin/env bash
# Fail when tracked files differ from HEAD (e.g. after `make generate`),
# printing the actual patch so the failure can be fixed from the log alone.
set -euo pipefail

max_lines="${GENERATED_DIFF_MAX_LINES:-500}"

if git diff HEAD --quiet --exit-code; then
  echo "Generated files are up to date."
  exit 0
fi

git diff HEAD --compact-summary
echo
patch="$(mktemp)"
trap 'rm -f "$patch"' EXIT
git diff HEAD >"$patch"
total="$(wc -l <"$patch" | tr -d ' ')"
head -n "$max_lines" "$patch"
if [ "$total" -gt "$max_lines" ]; then
  echo
  echo "... diff truncated: showing $max_lines of $total lines (set GENERATED_DIFF_MAX_LINES to change)."
fi
echo
echo "Unexpected difference in directories after code generation. Run 'make generate' and commit."
exit 1
