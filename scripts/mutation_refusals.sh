#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
# SPDX-License-Identifier: GPL-3.0-only
#
# Mutation-tests the code behind the refusals (AGENTS.md, "Refusals are the
# product"): prune, corral_delete_repo, migrateLegacy, and the git evidence
# they decide on. Each package run mutates only the files named for it;
# gremlins can exclude files but not select them, so every other source
# file of the package is excluded. Read the LIVED lines, as for
# `make mutation`.
set -euo pipefail

GREMLINS="github.com/go-gremlins/gremlins/cmd/gremlins@${GREMLINS_VERSION:-v0.8.0}"

# The share of covered mutants the tests must kill; 0 only reports.
THRESHOLD="${MUTATION_THRESHOLD:-0}"
WORKERS="$("${BASH_SOURCE[0]%/*}/mutation_workers.sh")"

# package, then the files in it to mutate.
TARGETS=(
  "internal/mcp mutations_delete.go delete_pin.go mutations_worktree.go index_path.go"
  "internal/engine migration.go migrate_layout.go layout_forge.go layout_owner.go manifest.go"
  "internal/git status.go git.go shared_clone.go worktree_work.go"
  "cmd worktree.go"
)

run_one() { # pkg file...
  local pkg="$1" f base keep
  shift
  local -a exclude=()
  for f in "$pkg"/*.go; do
    base="${f##*/}"
    [[ "$base" == *_test.go ]] && continue
    for keep in "$@"; do [[ "$base" == "$keep" ]] && continue 2; done
    exclude+=(-E "${base//./\\.}\$")
  done
  echo "=== $pkg: $*"
  "${BASH_SOURCE[0]%/*}/mutation_limit.sh" go run "$GREMLINS" unleash --workers "$WORKERS" \
    --threshold-efficacy "$THRESHOLD" --test-selection "${exclude[@]}" "./$pkg"
}

for target in "${TARGETS[@]}"; do
  # shellcheck disable=SC2086 # the target is a word list by design
  run_one $target
done
