#!/usr/bin/env bash
# Copyright 2026 Ibrahim Karakira
# SPDX-License-Identifier: Apache-2.0
#
# Wording audit: fails when Markdown claims more than an attestation can prove.
#
#   scripts/overclaim-check.sh          audit every Markdown file in the repo
#                                       (testdata/ excluded) and check that the
#                                       threat model and SECURITY.md are complete
#   scripts/overclaim-check.sh FILE...  audit only the given files
#
# Prints each finding as file:line:text. Exit 0 clean, 1 findings, 2 usage error.
set -euo pipefail
cd "$(dirname "$0")/.."

banned='tamper-proof|guarantees|ensures compliance|AI-generated proof'

full=0
if [ "$#" -eq 0 ]; then
	full=1
	files=()
	while IFS= read -r f; do
		[ -n "$f" ] && files+=("$f")
	done < <(git ls-files --cached --others --exclude-standard -- '*.md' ':!:testdata/**')
	set -- "${files[@]}"
fi
[ "$#" -gt 0 ] || { echo "overclaim-check: no Markdown files to audit" >&2; exit 2; }
for f in "$@"; do
	[ -r "$f" ] || { echo "overclaim-check: cannot read $f" >&2; exit 2; }
done

status=0
rc=0
grep -HniwE -- "$banned" "$@" || rc=$?
case "$rc" in
0) status=1 ;;
1) ;;
*) echo "overclaim-check: grep failed" >&2; exit 2 ;;
esac

if [ "$full" -eq 1 ]; then
	tm=docs/threat-model.md
	for n in 1 2 3 4 5 6 7 8 9 10; do
		if ! grep -qE "^### NP$n\. " "$tm" 2>/dev/null; then
			echo "$tm: non-proof NP$n is missing" >&2
			status=1
		fi
	done
	if ! grep -q 'security/advisories/new' SECURITY.md 2>/dev/null; then
		echo "SECURITY.md: no private reporting channel (security/advisories/new link)" >&2
		status=1
	fi
	if ! grep -q 'docs/threat-model.md' README.md 2>/dev/null; then
		echo "README.md: does not link to docs/threat-model.md" >&2
		status=1
	fi
fi

exit "$status"
