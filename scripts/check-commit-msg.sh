#!/bin/sh
# commit-msg hook: the subject must be a conventional commit, such as
#   feat(api): list links with cursor paging
#   fix: keep the session cookie on logout
# Merge, revert, fixup! and squash! commits pass as git writes them.
set -eu

subject=$(sed -n '/^[^#]/{p;q;}' "$1")

case $subject in
  "Merge "* | "Revert "* | "fixup! "* | "squash! "* | "amend! "*) exit 0 ;;
esac

types='feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert'
if ! printf '%s' "$subject" | grep -Eq "^($types)(\([a-z0-9/_-]+\))?!?: [^ ].*"; then
  echo "commit-msg: \"$subject\"" >&2
  echo "  is not a conventional commit. Use: <type>(<scope>)?: <summary>" >&2
  echo "  types: $(echo "$types" | tr '|' ' ')" >&2
  exit 1
fi

if [ "${#subject}" -gt 72 ]; then
  echo "commit-msg: the subject is ${#subject} characters; keep it to 72" >&2
  exit 1
fi
