#!/usr/bin/env bash
# Writes THIRD_PARTY_NOTICES.md: the license of every Go module compiled into
# the whatsapp-bridge binary, copied verbatim. Rerun after changing go.mod.
set -euo pipefail
cd "$(dirname "$0")/../whatsapp-bridge"
out=../THIRD_PARTY_NOTICES.md
{
  echo "# Third-party notices"
  echo
  echo "The \`whatsapp-bridge\` binary is built from this repository's source plus the Go modules below."
  echo "Each module's license text is reproduced as shipped in that module."
  echo
  echo "\`go.mau.fi/libsignal\` is licensed under GPL-3.0, so a compiled \`whatsapp-bridge\` binary is a"
  echo "combined work distributed under the GNU General Public License v3.0 (see LICENSES/GPL-3.0.txt)."
  echo "The corresponding source is the tagged source of this repository plus the"
  echo "\`*-source-with-deps.tar.gz\` file attached to each release, which vendors every module listed here."
  echo
  echo "\`github.com/mattn/go-sqlite3\` also embeds the SQLite amalgamation, which is in the public domain."
  echo
  go list -deps -f '{{if .Module}}{{.Module.Path}}{{end}}' . | sort -u | grep -v '^whatsapp-client$' |
  while read -r mod; do
    ver=$(go list -m -f '{{.Version}}' "$mod")
    dir=$(go list -m -f '{{.Dir}}' "$mod")
    lic=$(find "$dir" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'COPYING*' -o -iname 'LICENCE*' \) | sort | head -1)
    echo "## $mod $ver"
    echo
    if [ -n "$lic" ]; then
      echo '```'
      cat "$lic"
      echo '```'
    elif [ -f "../LICENSES/MIT-${mod//\//-}.txt" ]; then
      # Some old tags predate the project's LICENSE file; we keep a copy of the upstream one.
      echo "This version ships no license file. The project's repository licenses it as follows:"
      echo
      echo '```'
      cat "../LICENSES/MIT-${mod//\//-}.txt"
      echo '```'
    else
      echo "ERROR: no license found for $mod" >&2
      exit 1
    fi
    echo
  done
} > "$out"
echo "wrote $(cd .. && pwd)/THIRD_PARTY_NOTICES.md"
