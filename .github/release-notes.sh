#!/usr/bin/env bash
# Prints the section of a version from CHANGELOG.md as the text of a GitHub release.
# Usage: .github/release-notes.sh v1.2.0 [owner/repository]
set -euo pipefail

tag=$1
repository=${2:-mobilarte/knx-exp}

cd "$(dirname "${BASH_SOURCE[0]}")/.."

# GitHub shows each line break in a release, so the wrapped lines are joined again. Links to files only work
# with the complete address.
notes=$(awk -v tag="$tag" '
	function flush() { if (text != "") print text; text = "" }
	/^## /                 { if (found) exit; if ($2 == tag) found = 1; next }
	!found                 { next }
	/^ *```/               { flush(); print; code = !code; next }
	code                   { print; next }
	/^$/                   { flush(); print; next }
	/^#/ || /^\|/          { flush(); print; next }
	/^ *([-*]|[0-9]+\.) /  { flush(); text = $0; next }
	                       { if (text == "") text = $0; else { sub(/^ +/, ""); text = text " " $0 } }
	END                    { flush() }
' CHANGELOG.md | sed -E "s#\]\(([A-Za-z0-9_./-]+\.md)\)#](https://github.com/$repository/blob/$tag/\1)#g")

if [[ -z ${notes//[[:space:]]/} ]]; then
	echo "CHANGELOG.md has no section \"## $tag\"" >&2
	exit 1
fi

printf '%s\n' "$notes"
