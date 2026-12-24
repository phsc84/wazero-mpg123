#!/usr/bin/env bash
# Opens an issue for upstream-check.yml, unless one exists. This file is
# identical in all wazero-* forks (DeskSafe SPEC-thirdparty TP-1c).
#
# Usage:  open-issue.sh <title> <label> <state> <search> < body
#   No issue is opened when one in <state> (open or all) has <search> in its
#   title. Without that label in the repository, the issue gets none.
set -euo pipefail
title="$1" label="$2" state="$3" search="$4"
body="$(cat)"

if [ -n "$(gh issue list --state "$state" --search "in:title \"$search\"" --json number --jq '.[].number')" ]; then
  echo "issue exists: $title"
  exit 0
fi
gh issue create --title "$title" --label "$label" --body "$body" \
  || gh issue create --title "$title" --body "$body"
