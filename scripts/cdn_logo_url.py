#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
# SPDX-License-Identifier: GPL-3.0-only
"""Point the built plugin manifest's logo at cloudcdn.pro.

ssg writes .well-known/ai-plugin.json with logo_url set to the site's own
/favicon.ico. Images are served from cloudcdn.pro only, so the site no
longer publishes that file, and the manifest would name a 404.
"""

import json
import sys

LOGO_URL = "https://cloudcdn.pro/corral/v1/favicon.ico"


def main(path: str) -> None:
    """Rewrite logo_url in the manifest at path."""
    with open(path, encoding="utf-8") as f:
        manifest = json.load(f)
    manifest["logo_url"] = LOGO_URL
    with open(path, "w", encoding="utf-8") as f:
        json.dump(manifest, f, indent=2)
        f.write("\n")


if __name__ == "__main__":
    main(sys.argv[1])
