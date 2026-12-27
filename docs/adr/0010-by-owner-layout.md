<!-- SPDX-License-Identifier: GPL-3.0-only -->

# 0010: Give each owner a directory when a workspace has several

**Status:** Accepted · **Date:** 2026-12-27

## Context

Many people have an account and one or more organisations. The default layout
has no place for the owner, so their repositories were filed side by side, and
two of one name could not both be cloned. The index, `exec`, `doctor` and the
manifest took the first directory for the visibility, so a layout that began
with the owner made them report the owner instead.

## Options considered

1. Put the owner first in the default layout.
2. Offer a `by-owner` layout and leave it to the user to set.
3. Offer it, and have a run without `--layout` follow the workspace.

## Decision

Option 3. `by-owner` is `{{.Owner}}/` followed by the default layout, so each
owner has the same `Public`, `Private` and `Forks` inside.

A run without `--layout` uses it when most of that owner's clones are filed
that way, or most clones of the workspace if the owner has none there. It is
also used in a new workspace for a profile with several owners. A run that
would bring a second owner into a default workspace is refused, and names
`corralctl migrate --layout by-owner`.

Option 1 would move every clone of every user with one owner. Option 2 leaves
a trap: one run that forgets the flag moves every clone back.

`internal/workspace` now reads a path for every command, so that they agree.

## Consequences

A workspace that already mixes owners keeps working, with a note on how to
separate them. Naming the default template in `--layout` mixes them on purpose.

One owner's name on two forges is one directory here. Two repositories that
meet there are refused one at a time; `by-forge` is the layout for that case.

GitLab groups nested more than three deep are filed, but lie below the depth
the index scans. `by-forge` has no such limit until six.

## What would make this wrong

If people often keep clones of others' repositories in the default layout by
hand, the first run for their own account would be refused for no good reason.
