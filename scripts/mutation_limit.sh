#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
# SPDX-License-Identifier: GPL-3.0-only
#
# Runs a command with each of its processes held to MUTATION_MEMORY_KB of
# address space, 3 GiB unless set. A mutant can turn a loop endless, and one
# that allocates as it goes takes all the memory of the machine in under a
# minute: the first run on GitHub lost its runner that way. Held, the test
# process fails instead, and the mutant counts as killed. macOS cannot set
# this limit, so there the command runs without it.
set -euo pipefail

limit="${MUTATION_MEMORY_KB:-3145728}"
ulimit -v "$limit" 2>/dev/null || echo "mutation: no memory limit on this system" >&2
exec "$@"
