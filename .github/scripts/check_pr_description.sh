#!/usr/bin/env bash
set -euo pipefail

description_html=$(jq -er '.body_html // ""')
if grep -Eq '<h[1-6]([[:space:]]|>)' <<< "$description_html"; then
  echo '::error::PR descriptions cannot contain Markdown headings. Keep the description to one or two short paragraphs. Use bullet lists if you need to add more detail.'
  exit 1
fi
