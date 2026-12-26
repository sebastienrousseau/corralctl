<!-- SPDX-License-Identifier: GPL-3.0-only -->

# 0008: Keep the default layout, and give a second forge its own

**Status:** Accepted · **Date:** 2026-12-26

## Context

The default layout is `{{.Collection}}/{{.Bucket}}/{{.Name}}`. It was chosen
when corralctl listed from GitHub only, and has no place for the host. Since
six forges are supported, `acme/tool` on GitHub and on GitLab are one
directory. The second was refused as a target collision, one repository at a
time, and nothing said how to get out of it.

## Options considered

1. Keep the default. Refuse a second forge in one workspace, and offer a
   layout that names the host, with a command that moves existing clones.
2. Make the layout with the host the default.
3. Add the host only to the directories that collide.

## Decision

Option 1. `--layout by-forge` is
`{{.Collection}}/{{.Bucket}}/{{.Host}}/{{.Path}}`, and `corralctl migrate`
moves the clones. The collection and language stay first because the index,
`exec` and `doctor` read them there. The whole path is used and not the owner,
so nested groups holding a repository of the same name do not meet.

Option 2 would move every clone of every existing user, which the project
treats as breaking, for the sake of the few with two forges. Option 3 makes a
repository's path depend on what else is in the workspace, so cloning one
repository could move another.

## Consequences

A run that would mix forges in the default layout stops before it clones
anything. The evidence is the origin of the clones already there; a host that
cannot be identified, such as an ssh alias, is not counted.

`migrate` works from disk and contacts no forge. It plans every move first and
makes none if any two would meet. The layout then has to be set in the
configuration: a later run with the default would move the clones back.

## What would make this wrong

If most workspaces came to hold more than one forge, the default would be
refusing the common case, and should change in a release that says so.
