#!/usr/bin/env bash
# Fail closed on high-confidence credential material in repository files.
# Placeholder values such as <token> and ordinary test fixtures are allowed.
set -euo pipefail

root=$(git rev-parse --show-toplevel)
cd "$root"

pattern='(AKIA[0-9A-Z]{16}|ASIA[0-9A-Z]{16}|gh[pousr]_[A-Za-z0-9_]{20,}|github_pat_[A-Za-z0-9_]{20,}|xox[baprs]-[A-Za-z0-9-]{20,}|-----BEGIN [A-Z ]*PRIVATE KEY-----)'
found=0

# Include tracked and non-ignored files so this check is useful before the first
# commit as well as in CI. Binary files are skipped by grep -I.
while IFS= read -r -d '' file; do
  if grep -nI -E "$pattern" "$file"; then
    found=1
  fi
done < <(git ls-files -co --exclude-standard -z)

if ((found)); then
  printf '%s\n' 'secret-safety check failed: high-confidence credential material found' >&2
  exit 1
fi

printf '%s\n' 'secret-safety check passed'
