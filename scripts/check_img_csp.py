#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
# SPDX-License-Identifier: GPL-3.0-only
"""Fail when a built page loads an image its own CSP blocks.

The images moved to cloudcdn.pro while the theme's <meta> policy still
said img-src 'self' data:, so every page built green and the browser
blocked the logo and favicon. This reads each page's policy and checks
every <img src> and <link rel=icon> against its img-src.
"""

import pathlib
import re
import sys
from urllib.parse import urlsplit

CSP_META = re.compile(r'http-equiv="Content-Security-Policy"\s+content="([^"]*)"', re.S)
IMG_SRC = re.compile(r"<img\b[^>]*\bsrc=\"([^\"]+)\"", re.S)
ICON = re.compile(r"<link\b[^>]*\brel=\"[^\"]*icon[^\"]*\"[^>]*\bhref=\"([^\"]+)\"", re.S)


def img_sources(html):
    """The img-src sources of the page's meta policy, or None without one."""
    m = CSP_META.search(html)
    if not m:
        return None
    for directive in m.group(1).split(";"):
        parts = directive.split()
        if parts and parts[0] == "img-src":
            return parts[1:]
    return None


def allowed(url, sources):
    """Whether sources permit url (scheme-and-host sources and 'self')."""
    parts = urlsplit(url)
    if not parts.netloc:
        return "'self'" in sources or (parts.scheme == "data" and "data:" in sources)
    origin = f"{parts.scheme}://{parts.netloc}"
    return origin in sources or f"{parts.scheme}:" in sources


def main(root):
    """Check every page under root; exit 1 listing each blocked image."""
    blocked = []
    for page in sorted(pathlib.Path(root).rglob("*.html")):
        html = page.read_text(encoding="utf-8", errors="replace")
        sources = img_sources(html)
        if sources is None:
            continue
        for url in IMG_SRC.findall(html) + ICON.findall(html):
            if not allowed(url, sources):
                blocked.append(f"{page}: {url} (img-src {' '.join(sources)})")
    for line in blocked:
        print(f"blocked by CSP: {line}", file=sys.stderr)
    print(f"img-src: {len(blocked)} blocked image(s)")
    return 1 if blocked else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1]))
