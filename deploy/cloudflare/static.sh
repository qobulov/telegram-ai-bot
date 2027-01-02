#!/bin/bash
# Uploads the card art, scripts and styles of a commit (HEAD by default) to
# the Cloudflare Worker maria-art, the copy ART_URL names. Run it before a
# push to main, which Render deploys: what the copy does not hold as the
# commit has it, the bot serves itself, at the cost of its 5 GB a month.
#
#   deploy/cloudflare/static.sh [commit]
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"
commit=${1:-HEAD}
work=$(mktemp -d)
site=$work/site
mkdir -p "$site"
echo '{"name":"maria-art","private":true,"version":"1.0.0"}' > "$work/package.json"

git ls-tree -r -z --name-only "$commit" public |
	grep -zE '^public/(kartalar/art/.*|.*\.(js|css))$' |
	xargs -0 git archive "$commit" -- |
	tar -x -C "$site" --strip-components=1

cat > "$site/_headers" <<'HEADERS'
/*
  Access-Control-Allow-Origin: *
/kartalar/art/*
  Cache-Control: public, max-age=2592000, stale-while-revalidate=86400
/*.js
  Cache-Control: public, max-age=86400, stale-while-revalidate=3600
/*.css
  Cache-Control: public, max-age=86400, stale-while-revalidate=3600
/files.json
  Cache-Control: no-cache
HEADERS

# the listing the bot compares its own files with (cmd/bot/statics.go)
(cd "$site" && find . -type f ! -name _headers ! -name files.json -print0 | xargs -0 shasum -a 256) |
	awk 'BEGIN { printf "{" } { sum = $1; sub(/^[^ ]+ +\./, ""); printf "%s\"%s\":\"%s\"", (NR > 1 ? ",\n" : ""), $0, sum } END { print "}" }' > "$work/files.json"
mv "$work/files.json" "$site/files.json"

echo "$(find "$site" -type f | wc -l | tr -d ' ') files in $site"
cd "$work"
cf deploy ./site ${DRY_RUN:+--dry-run}
