#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
# SPDX-License-Identifier: GPL-3.0-only
"""Prepare the built docs site for Cloudflare Workers static assets.

- The 404 page ssg renders at 404/index.html is published only as the
  root 404.html, marked noindex: Workers serves it for any missing path
  (not_found_handling: 404-page), and the Worker gives /404 and /404/ a
  404 status too, so no URL serves it as a 200 page that search engines
  report as a soft 404. Its items leave the feeds and the news sitemap.
- The CNAME, a file only GitHub Pages reads, is removed.
- .assetsignore keeps ssg's caches out of the upload, and _headers adds
  the security headers a <meta> Content Security Policy cannot set.

Usage: publish_404.py <output-dir>
"""

from __future__ import annotations

import json
import re
import shutil
import sys
from pathlib import Path

NOT_FOUND = "404"
ROBOTS_META = re.compile(r'<meta name="robots" content="[^"]*">')
UNSERVED = (".meta", ".ssg-cache", ".ssg-plugin-cache.json")
# frame-ancestors is ignored in a <meta> policy (the browser logs an error
# on every page), so it is sent here; a second policy only narrows the first.
HEADERS = """/*
  Content-Security-Policy: frame-ancestors 'none'
  Strict-Transport-Security: max-age=63072000; includeSubDomains; preload
  X-Content-Type-Options: nosniff
  X-Frame-Options: DENY
  Referrer-Policy: strict-origin-when-cross-origin
  Permissions-Policy: camera=(), geolocation=(), microphone=()
"""
FEEDS = (
    ("rss.xml", "item", r"<link>([^<]+)</link>"),
    ("atom.xml", "entry", r'<link href="([^"]+)"'),
    ("news-sitemap.xml", "url", r"<loc>([^<]+)</loc>"),
)


def is_not_found(url: str) -> bool:
    """Whether a feed or sitemap URL points at the 404 page."""
    return url.rstrip("/").endswith("/" + NOT_FOUND)


def publish_not_found(out: Path) -> None:
    """Move 404/index.html to 404.html and mark it noindex."""
    source = out / NOT_FOUND / "index.html"
    if not source.is_file():
        sys.exit(
            f"publish_404: {source} is missing; is docs-site/content/404.md there?"
        )
    text, count = ROBOTS_META.subn(
        '<meta name="robots" content="noindex, follow">',
        source.read_text(encoding="utf-8"),
    )
    if count != 1:
        sys.exit(f"publish_404: expected one robots meta in {source}, found {count}")
    (out / "404.html").write_text(text, encoding="utf-8")
    shutil.rmtree(out / NOT_FOUND)


def prune_xml(path: Path, tag: str, link: str) -> None:
    """Remove every <tag> element whose link is the 404 page."""

    def keep(match: re.Match[str]) -> str:
        found = re.search(link, match.group(0))
        return "" if found and is_not_found(found.group(1)) else match.group(0)

    text = path.read_text(encoding="utf-8")
    path.write_text(
        re.sub(rf"\s*<{tag}>.*?</{tag}>", keep, text, flags=re.DOTALL), encoding="utf-8"
    )


def prune_feeds(out: Path) -> None:
    """Drop the 404 page from the RSS, Atom and JSON feeds and the news sitemap."""
    for name, tag, link in FEEDS:
        if (out / name).is_file():
            prune_xml(out / name, tag, link)
    feed_path = out / "feed.json"
    if feed_path.is_file():
        feed = json.loads(feed_path.read_text(encoding="utf-8"))
        feed["items"] = [
            i for i in feed.get("items", []) if not is_not_found(i.get("url", ""))
        ]
        feed_path.write_text(
            json.dumps(feed, indent=2, ensure_ascii=False) + "\n", encoding="utf-8"
        )


def write_host_files(out: Path) -> None:
    """Remove the CNAME; write .assetsignore and _headers."""
    (out / "CNAME").unlink(missing_ok=True)
    (out / ".assetsignore").write_text("\n".join(UNSERVED) + "\n", encoding="utf-8")
    (out / "_headers").write_text(HEADERS, encoding="utf-8")


def main(argv: list[str]) -> None:
    if len(argv) != 2:
        sys.exit(__doc__.strip().splitlines()[-1])
    out = Path(argv[1])
    publish_not_found(out)
    prune_feeds(out)
    write_host_files(out)
    print(
        "publish_404: 404 published as 404.html (noindex); CNAME removed; host files written"
    )


if __name__ == "__main__":
    main(sys.argv)
