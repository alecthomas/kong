#!/usr/bin/env bash
set -euo pipefail

validator="$(dirname "$0")/check_pr_description.sh"

bash "$validator" <<< '{"body_html":null}'
bash "$validator" <<< '{"body_html":"<p>Summary.</p><ul><li>Detail.</li></ul>"}'
bash "$validator" <<< '{"body_html":"<pre><code># Example\n&lt;h1&gt;Example&lt;/h1&gt;</code></pre>"}'

for heading in '<h1>Summary</h1>' '<blockquote><h6 id="detail">Detail</h6></blockquote>'; do
  payload=$(jq -n --arg html "$heading" '{body_html: $html}')
  status=0
  output=$(bash "$validator" <<< "$payload") || status=$?
  if [[ $status != 1 || $output != '::error::PR descriptions cannot contain Markdown headings.'* ]]; then
    printf 'Expected a heading error for %s, got exit status %s and output %s\n' "$heading" "$status" "$output" >&2
    exit 1
  fi
done
