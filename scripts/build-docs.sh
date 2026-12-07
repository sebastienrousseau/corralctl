#!/usr/bin/env bash

# SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
# SPDX-License-Identifier: GPL-3.0-only

set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

# Builds https://docs.corrallib.com.
#
# Three steps, in this order and for a reason:
#
#   1. generate_docs.go walks the module and writes docs-site/content/
#      reference.md. It is generated on every build rather than committed,
#      so the published reference cannot drift from the source.
#   2. ssg renders the content through the vendored Lucid theme.
#   3. the theme's own assets are copied in. ssg renders templates; it does
#      not copy the stylesheet and scripts that sit beside them, so a site
#      that skips this step builds cleanly and serves unstyled HTML.
#
# The site is served by Cloudflare Workers static assets (wrangler.jsonc):
# publish_404.py makes the 404 page the root 404.html and writes the host
# files, and removes the CNAME ssg writes, which only GitHub Pages read.

OUT="public"

if ! command -v ssg >/dev/null 2>&1; then
  echo "error: no 'ssg' binary on PATH — install with: cargo binstall ssg" >&2
  exit 1
fi

echo "==> generating the package reference"
go run scripts/generate_docs.go

echo "==> building the site"
rm -rf "${OUT}" public.build-tmp
ssg build -f docs-site/ssg.toml

echo "==> copying theme assets"
for asset in styles.css main.js theme-init.js; do
  cp -f "docs-site/_layouts/${asset}" "${OUT}/${asset}"
done
# Images are served from cloudcdn.pro only, never from this site. ssg
# hard-codes the plugin manifest's logo to /favicon.ico, so point it there.
echo "==> pointing the plugin manifest at cloudcdn.pro"
python3 scripts/cdn_logo_url.py "${OUT}/.well-known/ai-plugin.json"

echo "==> publishing the 404 page and host files"
python3 scripts/publish_404.py "${OUT}"

# ssg emits no heading ids, so every "On this page" link would point at
# nothing. This adds them and fails the build on a dangling fragment.
echo "==> anchoring headings"
python3 scripts/anchor_headings.py "${OUT}"

# The stylesheet says every colour pair it renders is asserted at AAA. It said
# so while scripts/contrast.py did not exist, which is the same class of
# untrue claim as the zero-byte favicon: something a reader would rely on,
# with nothing behind it. It exists now, and runs here.
# Images come from cloudcdn.pro, so each page's own CSP must allow it: a
# policy left at img-src 'self' built green and blocked every image.
echo "==> checking images against each page's CSP"
python3 scripts/check_img_csp.py "${OUT}"

echo "==> checking contrast"
python3 scripts/contrast.py

# A page that references a stylesheet which is not there builds green and
# serves unstyled, which is how this was missed the first time.
#
# -s, not -f. The favicon shipped as a zero-byte file at both
# docs-site/assets/favicon.ico and docs-site/_layouts/favicon.ico, and this
# loop waved it through for months because the file existed. An empty asset
# is exactly as broken as a missing one and harder to notice — the browser
# just falls back to a blank page icon.
missing=0
for f in styles.css main.js theme-init.js 404.html _headers; do
  [[ -s "${OUT}/${f}" ]] || { echo "missing or empty ${OUT}/${f}" >&2; missing=1; }
done
pages=$(find "${OUT}" -name index.html | wc -l | tr -d ' ')
[[ "${pages}" -ge 5 ]] || { echo "expected at least 5 pages, found ${pages}" >&2; missing=1; }
# An image in the tree means one is served from this origin again.
images=$(find "${OUT}" -type f \( -iname '*.svg' -o -iname '*.png' -o -iname '*.ico' -o -iname '*.jp*g' -o -iname '*.gif' -o -iname '*.webp' \))
[[ -z "${images}" ]] || { echo "images must come from cloudcdn.pro, found: ${images}" >&2; missing=1; }
[[ "${missing}" -eq 0 ]] || exit 1

echo "==> ${pages} pages, assets present, 404 page published"
