#!/usr/bin/env bash
# Checks that commit messages follow Conventional Commits, because release
# notes and version numbers are generated from them.
#
#   scripts/check-commits.sh --file <path>    one message (commit-msg hook)
#   scripts/check-commits.sh <git range>      every commit in a range (CI)
set -euo pipefail

types='feat|fix|perf|refactor|docs|test|build|ci|chore|style|revert'
pattern="^($types)(\([a-z0-9._/-]+\))?!?: [^ ].*$"

valid() {
  [[ $1 =~ $pattern ]] && return
  printf 'Not a conventional commit: %s\n' "$1" >&2
  return 1
}

if [[ ${1:-} == --file ]]; then
  subject=$(grep -v '^#' "$2" | sed '/./,$!d' | head -n 1)
  # Git writes these itself. CI still rejects fixup commits.
  [[ $subject =~ ^(Merge|fixup!|squash!|amend!)\  ]] && exit 0
  valid "$subject" && exit 0
  printf 'Expected: type(optional scope): summary\nTypes: %s\n' "${types//|/, }" >&2
  exit 1
fi

subjects=$(git log --no-merges --format=%s "${1:?usage: check-commits.sh <range>}")
failed=0
count=0
while IFS= read -r subject; do
  [[ -z $subject ]] && continue
  count=$((count + 1))
  valid "$subject" || failed=1
done <<<"$subjects"
echo "Checked $count commits"
exit "$failed"
