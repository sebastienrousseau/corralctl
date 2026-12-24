#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
# SPDX-License-Identifier: GPL-3.0-only
#
# Prints how many workers gremlins may use: MUTATION_WORKERS if set, else
# four on CI and two elsewhere. Each worker compiles and tests its own copy
# of the module, which four at once make too much for a laptop with 8 GB
# of memory.
set -euo pipefail

workers="${MUTATION_WORKERS:-}"
if [[ -z "$workers" ]]; then
  if [[ "${CI:-}" == "true" ]]; then workers=4; else workers=2; fi
fi
# gremlins reads 0 as one worker per CPU, so it is refused too.
if [[ ! "$workers" =~ ^[1-9][0-9]*$ ]]; then
  echo "MUTATION_WORKERS must be a whole number of at least 1, not '$workers'" >&2
  exit 2
fi
echo "$workers"
