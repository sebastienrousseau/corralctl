<!-- SPDX-License-Identifier: GPL-3.0-only -->

# 0009: Worktrees by default, shared clones when asked

**Status:** Accepted · **Date:** 2026-12-26

## Context

An agent needs a checkout that is not the developer's. `worktree create` and
`corral_create_worktree` made a linked worktree, which shares the repository's
hooks, configuration, branches and stash. An agent in one can install a hook
that the developer's next commit runs.

## Options considered

1. Linked worktrees only, with the sharing documented.
2. Shared clones only: a clone that borrows the repository's objects and has
   hooks, configuration, branches and a stash of its own.
3. Worktrees by default, and shared clones with `--isolation shared`.
4. A container or virtual machine for each agent.

## Decision

Option 3. A worktree is the faster of the two and is what existing users and
agents already have. The choice is one flag on the command and one field on
the MCP tool.

Option 4 is a sandbox, which neither of these is, but it needs a runtime the
user may not have, and running agents is not what corralctl does.

## Consequences

A shared clone lives in `.git/corral-clones`, inside the repository it borrows
from, so whatever would delete the objects meets the borrower first. While one
exists the repository cannot be pruned or deleted.

Its `origin` is the repository's origin and not the repository, so a push
cannot land in the developer's clone. Its path to the objects is relative, so
moving the repository does not break it.

While it exists the parent keeps refs under `refs/corral-clones/` to what it
borrowed, so `git gc` there does not remove an object it needs. Objects the
parent gains later are not covered: commits fetched into the parent after the
clone was made, used by the clone, and then deleted from the parent.
`worktree prune` leaves shared clones alone, so they are removed by name.

## What would make this wrong

If agents came to share hooks or configuration by accident often enough to do
damage, the isolated choice should be the default and the fast one the flag.
If Git gained worktrees with their own hooks and refs, shared clones would
have no reason to exist.
