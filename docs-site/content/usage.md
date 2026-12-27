---
author: "Sebastien Rousseau"
date: "2026-08-30"
language: "en-GB"
schema: "page"
changefreq: "weekly"
copyright_year: "2026"
locale_path: "/"
base_path: "/"
name: "corralctl"
short_name: "CO"
slug_install: "installation"
slug_usage: "usage"
slug_mcp: "mcp"
slug_ref: "reference"
nav_home: "Home"
nav_install: "Installation"
nav_usage: "Usage"
nav_mcp: "MCP Server"
nav_ref: "Reference"
label_skip: "Skip to main content"
label_menu: "Menu"
label_nav: "Main"
label_theme: "Theme"
label_theme_system: "System"
label_docs: "Documentation"
label_footer_nav: "Documentation"
label_docs_nav: "Documentation sections"
label_crumbs: "Breadcrumb"
label_pager: "Page"
label_prev: "Previous"
label_next: "Next"
label_toc: "On this page"
screenshot_alt: "corralctl: organise every repository you have."
footer_note: "corralctl clones and organises repositories from six forges into a Finder-friendly hierarchy. Published under GPL-3.0-only."
copyright: "© 2026 Sebastien Rousseau. Licensed under GPL-3.0-only."
translation_key: "usage"
title: "Usage — corralctl"
description: "Positional arguments, the full flag reference, smart syncing, mirroring the tree to other forges with sync, and running a command across every clone with exec mode."
keywords: "corralctl flags, corralctl sync, mirror to gitlab, exec mode, smart syncing, dry run"
eyebrow: "Reference"
headline: "Usage"
lead: "corralctl takes an owner and converges your local tree to match. Everything else is a flag, and every flag has a default that works."
cur_install: ""
cur_usage: ' aria-current="page"'
cur_mcp: ""
cur_ref: ""
toc_1: "First run"
toc_1_id: "first-run"
toc_2: "Layout"
toc_2_id: "layout"
toc_3: "Mirror to other forges"
toc_3_id: "mirror-to-other-forges"
prev_href: "/installation/"
prev_label: "Installation"
next_href: "/mcp/"
next_label: "MCP Server"
layout: "doc"
---

## First run

`corralctl init` checks which forges have a credential, proposes a workspace,
and shows what a first sync would clone:

```bash
corralctl init my-username
corralctl init my-username --yes
corralctl init my-group --forge gitlab --base-dir ~/src --yes
```

Without `--yes` nothing is created or cloned. It ends by printing the
`claude mcp add` command, and the JSON for other clients, for the workspace it
chose.

## Running it

```bash
corralctl clone <owner> [base_dir] [limit]
```

`clone` is the documented spelling; the bare form, `corralctl <owner>`, does
the same and keeps every existing script working. Every other operation is a
subcommand too: `sync`, `status`, `plan`, `prune`, `exec` and `mcp`.

`<owner>` is a GitHub username or organisation and is the only required
argument. `base_dir` defaults to `$HOME/Code`, and `limit` to 1000
repositories.

Authenticate first, either with the GitHub CLI or by setting `GITHUB_TOKEN`:

```bash
gh auth login
corralctl clone my-username
```

Nothing is written until you are happy with it: `--dry-run` prints what would
happen and stops.

```bash
corralctl clone my-username --dry-run
```

### Smart syncing

corralctl keeps a sidecar, `corral-state.json`, inside each repository's `.git`
directory and compares the remote `pushed_at` against it. If nothing has been
pushed since the last run, `git pull` is skipped rather than attempted, which
is where the 10x to 50x speed-up on repeat runs comes from.

Pass `--force-sync` to pull regardless, or `--no-sync` to skip updates
entirely.

### Every file, or files on demand

`--blobless` clones the full history but downloads the contents of a file when
something first reads it. It is faster and smaller, and needs the network
later. A later release makes it the default for new clones.

`--full-clone` downloads everything, which is what happens today. Pass it, or
set `"full-clone": true` under `"defaults"` in the configuration, if you work
offline and want that to stay so. The two together are refused.

### A list of the workspace for agents

`--workspace-manifest` writes `CORRAL.md` in the workspace: each repository's
path, host, language and visibility. If there is no `AGENTS.md` beside it, one
is created that points to it. Later runs keep the list current without the
flag. Neither file is written over one you made.

## Layout

The default layout is `{{.Collection}}/{{.Bucket}}/{{.Name}}`. Forks go to
`Forks`, and `.github.io` repositories to the `Web` bucket whatever their
language. A repository with no language goes to `Other`. Choose another with
`--layout`:

```bash
corralctl clone my-org --layout "{{.Owner}}/{{.Name}}"
```

| Placeholder | Value |
| --- | --- |
| `{{.Collection}}` | `Public`, `Private` or `Forks` |
| `{{.Bucket}}` | Ecosystem: `Go`, `Rust`, `Web` and so on |
| `{{.Name}}` | Repository name |
| `{{.Owner}}` | Owner name |
| `{{.Host}}` | Host name, such as `gitlab.com` |
| `{{.Namespace}}` | Everything between the host and the name, nested groups included |
| `{{.Path}}` | Namespace and name |
| `{{.Language}}` | Primary language, in lower case |
| `{{.Visibility}}` | Visibility, in lower case |

### More than one owner in a workspace

If you have an account and an organisation, give each a directory with the
built-in `by-owner` layout. Inside is the default layout:

```text
acme/Public/Go/tool
acme/Private/Rust/engine
my-account/Public/Go/tool
```

Move the clones you have, then clone the next owner as usual:

```bash
corralctl migrate --layout by-owner --dry-run
corralctl migrate --layout by-owner --yes
corralctl clone my-account
```

`clone`, `plan` and `profile` follow the workspace from then on, so nothing
has to be configured, unless your configuration already sets a `layout`: change
that one to `by-owner`. A profile with several owners uses it in a new
workspace. A run that would bring a second owner into a default workspace is
refused. To mix owners on purpose, pass
`--layout '{{.Collection}}/{{.Bucket}}/{{.Name}}'`. For `adopt --relocate`,
name the owner's directory in `--target-dir`.

An owner of the same name on two forges shares one directory here. Use
`by-forge` for that.

### More than one forge in a workspace

The default layout has no place for the host, so `acme/tool` on GitHub and on
GitLab would be one directory. corralctl refuses to bring a second forge into
such a workspace. The built-in `by-forge` layout keeps them apart:

```text
Public/Go/github.com/acme/tool
Public/Go/gitlab.com/acme/platform/tool
```

Move the clones you have, then use the layout from there on:

```bash
corralctl migrate --dry-run
corralctl migrate --yes
corralctl clone my-group --forge gitlab --layout by-forge
```

`migrate` contacts no forge. It checks every move before the first: if two
clones would share a directory, or a target exists, nothing moves. A clone
outside the layout, without a readable origin, or whose origin names an ssh
alias, stays where it is. A linked worktree filed among the clones moves
with its clone, and one elsewhere keeps working. Set `"layout": "by-forge"`
under `"defaults"` in the configuration, or pass `--layout` every time: a run with the default layout
moves the clones back.

## Forges

```bash
corralctl clone <owner>                                               # GitHub
corralctl clone <owner> --forge github --forge-url https://ghe.example.com
corralctl clone <group> --forge gitlab
corralctl clone <owner> --forge codeberg
corralctl clone <owner> --forge gitea --forge-url https://git.example.com
corralctl clone <workspace> --forge bitbucket
```

Gitea and Forgejo have no single public instance, so they need
`--forge-url`. GitLab and Codeberg default to theirs. `--forge-url` alone
is enough when the host is recognisable: `--forge-url
https://codeberg.org` implies Codeberg.

For GitHub, `--forge-url` names a GitHub Enterprise Server instance: the
listing goes to its `/api/v3` API, and a URL that is not http or https
with a host is refused rather than replaced with github.com. Its token
comes from `GH_ENTERPRISE_TOKEN` (or `GITHUB_ENTERPRISE_TOKEN`), then
`gh auth token --hostname <host>`, the same names the `gh` CLI uses. A
github.com token is never sent to an Enterprise Server.

Credentials come from the environment, under the names each forge's own
tooling already uses: `GITLAB_TOKEN` (or `CI_JOB_TOKEN`), and
`GITEA_TOKEN` / `FORGEJO_TOKEN` / `CODEBERG_TOKEN`, and
`BITBUCKET_TOKEN`. A corral-specific
`CORRAL_GITLAB_TOKEN` or `CORRAL_FORGE_TOKEN` wins where both are set.
GitHub keeps its existing ladder: explicit token, then the environment,
then the `gh` CLI.

The same token authenticates HTTPS clones and pulls of private
repositories, on every forge, presented the way each forge expects it
(`oauth2` for GitLab, `x-token-auth` for Bitbucket, the token as the
password for the Gitea family). It is sent only to the forge's own HTTPS
origin, never over plain `http://`.

`--forge` applies to everything that talks to a hosting service:
`corralctl <owner>`, `plan`, `profile` and `prune`. Orphan detection and
`prune` compare against the forge you listed from, and scope by host: a
GitLab clone under the same owner name is never a GitHub orphan.

A profile can pin its own forge, so one config can cover owners on
several services:

```json
{
  "profiles": {
    "work":     { "owners": ["acme"],   "settings": { "forge": "gitlab" } },
    "personal": { "owners": ["me"] },
    "upstream": { "owners": ["forgejo"], "settings": { "forge": "codeberg" } }
  }
}
```

Reading was never host-specific. The index, the MCP server, symbol
lookup and content search work on clones, so a repository you cloned by
hand from anywhere has always been a first-class citizen.

## Interactive selection

`corralctl clone my-username --interactive` opens a list to choose from.

### Keybindings

- `[space]`: Toggle selection of the current repository.
- `[ctrl+a]`: Select all currently filtered repositories.
- `[ctrl+n]`: Deselect all currently filtered repositories.
- `[/]`: Enter command / filter mode.
- `[enter]`: Confirm selection and begin cloning/syncing.
- `[esc]`: Exit the application silently.

### In-Session Commands

Press `/` inside the TUI to enter Command Mode. Commands support prefix-based autocompletion (press `[tab]` or `[right-arrow]` to autocomplete):

- `/sort <field>`: Sort repositories. Fields:
  - `name`: Alphabetical sort by repository name.
  - `language` / `lang`: Alphabetical sort by language.
  - `visibility` / `vis`: Alphabetical sort by visibility (Private/Public).
  - `public`: Prioritize public repositories at the top.
  - `private`: Prioritize private repositories at the top.
- `/all`: Select all filtered repositories.
- `/none`: Deselect all filtered repositories.
- `/exit` / `/quit`: Cancel and exit silently.
- `/help`: Display the in-session help panel overlay.

## Flags

| Option | Short | Default | Description |
| --- | --- | --- | --- |
| `--base-dir` | | `$HOME/Code` | Root directory for cloned repositories |
| `--limit` | `-l` | `1000` | Maximum repositories to fetch |
| `--concurrency` | `-c` | from the CPU count | Concurrent workers |
| `--dry-run` | `-n` | off | Preview actions without making changes |
| `--orphans` | `-o` | off | Detect local repositories no longer on GitHub |
| `--protocol` | `-p` | `https` | Clone protocol: `ssh` or `https` |
| `--no-sync` | | off | Skip pulling changes for existing clones |
| `--force-sync` | | off | Pull regardless of cached state |
| `--layout` | | see [Layout](#layout) | `by-owner`, `by-forge`, or a template |
| `--finder-tags` | | on (macOS) | Apply managed native Finder tags |
| `--interactive` | `-i` | off | Launch the selector TUI |
| `--recurse-submodules` | | off | Initialise submodules on clone and sync |
| `--output` | | `text` | Output format: `text`, `json`, `ndjson` |
| `--auth` | | `auto` | Auth mode: `auto`, `token`, `gh` |
| `--visibility` | | `all` | Filter: `all`, `public`, `private` |
| `--include-forks` | | on | Include forks under `Forks/` |
| `--include-archived` | | on | Include archived repositories, tagged On Hold |
| `--languages` | | | Comma-separated language filter |
| `--exclude-languages` | | | Comma-separated exclude list |
| `--clone-depth` | | `0` | Shallow clone depth; `0` disables |
| `--blobless` | | off | Download file contents when first read |
| `--full-clone` | | off | Download every file now, whatever the default becomes |
| `--workspace-manifest` | | off | Write `CORRAL.md`, and an `AGENTS.md` if there is none |
| `--forge` | | `github` | Hosting service to list from |
| `--forge-url` | | | Base URL of a self-hosted instance |
| `--api-request-timeout` | | `30s` | Deadline for one API request |
| `--api-total-timeout` | | `10m` | Deadline for the whole listing |
| `--log-level` | | `info` | Verbosity on stderr: `error`, `warn`, `info`, `debug` |

Results go to stdout in whichever format `--output` selects. Diagnostics go to
stderr, so `--output json` stays machine-readable when you redirect it.
`CORRAL_LOG_LEVEL` sets `--log-level` for a whole shell session.

```bash
# Why did that repository not migrate? Turn the detail up.
corralctl sebastienrousseau --log-level debug

# Machine-readable results, quiet stderr, both at once.
corralctl sebastienrousseau --output json --log-level error > repos.json

# For a bug report: full detail, everything captured.
CORRAL_LOG_LEVEL=debug corralctl sebastienrousseau > out.json 2> diagnostics.log
```


## Exec mode

`exec` runs a shell command across every clone that matches your filters,
concurrently:

```bash
corralctl exec "git status -s" --languages go,rust --visibility private
```

The command line is interpreted by `/bin/sh -c` on Unix and `cmd.exe /C` on
Windows, whatever `$SHELL` names, so it means the same thing for everyone. To
use another shell, name it in the command: `corralctl exec "fish -c '...'"`.

`--timeout 2m` gives each repository its own deadline (the default, `0`,
means none). A command that overruns is killed with the processes it started,
reported as timed out and counted as failed; the rest carry on.

`--output ndjson` writes one record per repository as it finishes, and
`--output json` one document with every record and a summary, in the same
shapes `sync` uses. A record carries `repo` (the path under the base
directory), `exit_code`, `duration_ms`, `stdout`, `stderr`, `timed_out` and,
when the command failed, `error`:

```bash
corralctl exec "git status --porcelain" --output ndjson | jq -r 'select(.stdout != "") | .repo'
```

The same filtering flags apply, so you can scope a command to one ecosystem,
one collection, or both. `--visibility` takes `all` or any top-level
collection of the layout: `public`, `private`, `work` or `forks`. `--dry-run` works here too, and lists the
repositories a command would run against without running it.

## Mirror to other forges

`corralctl sync` pushes the organised tree out to other forges, creating each
destination repository when it is missing and bringing its branches and tags
to parity with the local clone. Branches are never forced unless `--exact`
asks for a replica, and `--verify` checks every branch and tag on the
destination afterwards. `--check` pushes nothing: it confirms each
destination authenticates and that git can reach it. `--dry-run` creates and
pushes nothing either, but reads each destination repository and makes the
real run's checks, so whatever the real run would refuse, such as an existing
repository with the wrong visibility, is reported as an error.

```bash
export GITLAB_TOKEN=glpat-…
export GITEA_TOKEN=…

corralctl sync --to gitlab --to gitea@https://git.example.com --dry-run
corralctl sync --to gitlab --to gitea@https://git.example.com
```

A destination is `<forge>[:<owner>][@<url>]`: `gitlab`, `gitlab:my-group`,
`github:my-org`, `codeberg`, `bitbucket:workspace`, or
`gitea@https://git.example.com` for a self-hosted instance. The token for each
forge comes from the environment variable its own tooling uses, and over
HTTPS it authenticates the push too; pass `--protocol ssh` to use your keys.

| Option | Default | Description |
| --- | --- | --- |
| `--to` | | Destination; repeatable, at least one required |
| `--protocol` | `https` | Push transport: `https` or `ssh` |
| `--concurrency` | 4–8 | Repositories mirrored at once |
| `--timeout` | `5m` | Deadline for one repository on one destination |
| `--output` | `text` | `text`, `json` or `ndjson` |
| `--dry-run` | off | Report what would happen without creating or pushing |

### What a mirror contains

Every local branch and tag exists on the destination afterwards, and nothing
else does. Branches are never forced: a destination that has moved on is
refused and reported, not overwritten. Tags follow the local namespace.

Two flags turn a parity push into a replica you can rely on:

- `--exact` forces branches as well as tags, so a branch rewritten at the
  source, or moved on the destination, ends up where the local clone has it.
  Every overwritten ref is reported as `old...new`, and the destination's
  default branch follows the local one. It is meant for a tree kept fresh
  from the source forge (for instance, clones refreshed with
  `git fetch --prune origin '+refs/heads/*:refs/heads/*' '+refs/tags/*:refs/tags/*'`):
  a clone with a branch behind its upstream is refused, because forcing it
  would rewind the destination.
- `--verify` lists every branch and tag on the destination after the push
  and fails the repository on any difference (missing, different or extra
  refs, each named) so exit 0 means parity was observed, not assumed.

```bash
corralctl sync ~/mirror --to gitea@https://git.example.com --exact --verify
```

`--check` pushes nothing. For each destination it confirms the token
authenticates, then that git can reach the forge, with a read-only
`ls-remote` of the URL a clone already records for it. A forge can answer its
API while its git transport is down, as when it advertises an SSH port its
host no longer listens on; `--check` names that before a run does. A
destination no clone has been mirrored to yet is reported as untested.

```bash
corralctl sync ~/mirror --to gitea@https://git.example.com --check
```

"Local" means the clone's own branches (`refs/heads/*`), so a destination
mirrors your clone, not its origin. A clone made by `corralctl clone` or
`git clone` holds only the default branch locally; every other upstream
branch exists only as a remote-tracking ref (`origin/<name>`) and is not
pushed. Because the push prunes, such a branch is also deleted from a
destination that already has it, as is any branch created directly on the
destination. To carry a branch, check it out locally (`git switch <name>`)
before running `sync`.

A new destination is created public only when two things agree: the source
forge reported the repository as public the last time `corralctl clone`
listed it (the answer is recorded in the clone's state sidecar), and the
clone sits under a `Public/` directory. Anything else is created private,
including a clone corral did not make and one cloned before 0.0.54. The
directory name alone is a guess, and a repository made private upstream can
still sit under `Public/`. Run `corralctl clone` for the owner before `sync`
so the record is current; `--dry-run` shows the visibility each destination
would get.

### What is refused

Three refusals are built in. Two local repositories with the same name (a
fork kept beside its original) would land on one destination path, so both
are reported and neither is pushed while the rest of the tree proceeds. A
repository is never pushed to the forge its `origin` lives on: corral clones from six forges, so the tree can hold a
clone whose origin *is* a destination, and pruning against your own upstream
is not a mirror. And a destination that already holds a same-named
repository with the other visibility is an error, never a silent reuse.

A destination that cannot be reached stops being dialled. The credential is
checked once before any push; after five consecutive connection failures
(refused, unreachable, unresolvable, an unknown host key) the run reports the
cause once for that destination and marks its remaining repositories *not
attempted*, rather than repeating one error for every repository. A forge
that advertises an SSH port its host no longer listens on is the usual
cause; `--protocol https` sidesteps it.


One destination setting is changed. When a GitHub, Gitea, Forgejo or Codeberg
repository's default branch no longer exists locally (deleted upstream, say),
the push would prune it, and the forge would reject the whole push. sync first
pushes the local default branch (origin's default, else the checked-out
branch), makes it the destination's default, and reports
`default branch <old> -> <new>`. A default that still exists locally is left
alone. GitLab and Bitbucket destinations are pushed as before: Bitbucket
Cloud's API cannot change a repository's main branch, and GitLab protects
its default branch, so repointing it would not let the prune through.
Change the default in the forge's settings when sync reports the rejection.

## Worktree management

`corralctl worktree` creates, lists, removes, and prunes linked Git worktrees
for repository clones across your workspace:

```bash
# List all linked worktrees across workspace repositories
corralctl worktree list

# Create an isolated worktree for a feature branch
corralctl worktree create my-repo feature-branch

# Remove a worktree
corralctl worktree remove my-repo /path/to/worktree

# Prune stale and temporary worktrees
corralctl worktree prune --dry-run
corralctl worktree prune --temp-only
```

| Option | Default | Description |
| --- | --- | --- |
| `--repo` | | Filter operation to a specific repository |
| `--dry-run` | off | Preview pruning without deleting files |
| `--temp-only` | off | Only prune ephemeral scratchpad worktrees |
| `--force` | off | Force removal even if uncommitted changes exist |
| `--output` | `text` | Output format: `text` or `json` |

`prune` touches two kinds of linked worktree: one whose path no longer
exists, whose registration it drops, and one in a temporary location such
as `/tmp` or a scratchpad, which it removes. Any other linked worktree is a
checkout in use and is left alone. Without `--force`, git refuses to remove
a worktree with uncommitted or untracked changes; each refusal is reported
with git's reason, and the command then exits non-zero.

### A checkout with its own hooks and config

A linked worktree shares its repository's hooks, configuration, branches and
stash. To keep an agent's out of yours, ask for a shared clone:

```bash
corralctl worktree create my-repo agent/task --isolation shared
corralctl worktree remove my-repo /path/it/printed
```

It borrows the repository's objects, so it is quick to make and small, and it
pushes to the repository's own origin. Three things to know:

- `worktree prune` leaves shared clones alone. Remove each one when its work is
  pushed; removal refuses one that still holds work, unless you pass `--force`.
- The repository cannot be pruned or deleted while a shared clone of it exists.
- Its objects are the repository's, which keeps refs under
  `refs/corral-clones/` so that `git gc` does not remove them.

It separates Git state only. The agent still runs as you.

## Multi-repository branching

`corralctl branch` coordinates Git branching operations across multiple
workspace repositories matching your criteria:

```bash
# List branches across repositories
corralctl branch list --language go --visibility public

# Create a feature branch across all Go repositories
corralctl branch create feat/new-api --language go --dry-run
corralctl branch create feat/new-api --language go

# Switch to the branch across all matching repositories
corralctl branch switch feat/new-api --language go
```

| Option | Default | Description |
| --- | --- | --- |
| `--repo` | | Target a specific repository |
| `--language` | | Filter repositories by language |
| `--visibility` | | Filter repositories by visibility |
| `--start-point` | HEAD | Starting point for new branch |
| `--dry-run` | off | Simulate operations without modifying repositories |
| `--all` | off | List remote branches as well as local branches |
| `--output` | `text` | Output format: `text` or `json` |

## Workspace health audits

`corralctl doctor` audits all clones in your workspace for uncommitted changes,
unpushed commits, detached heads, disk budget, cache integrity, and stale linked worktrees:

```bash
# Run workspace health audit
corralctl doctor

# Refresh macOS Finder tags across all clones
corralctl doctor --refresh-tags

# Automatically prune stale and ephemeral linked worktrees
corralctl doctor --prune-worktrees

# Exclude large third-party trees or specific repositories
corralctl doctor --exclude "winget-pkgs,vendor"

# Set a per-repository audit deadline
corralctl doctor --timeout 30s

# Output as JSON for automated pipelines
corralctl doctor --output json
```

Custom rule thresholds can be declared in `.corral.json` at your workspace root
to configure warnings and limits for unpushed work, dirty working trees, disk usage,
and stale worktrees.

| Option | Default | Description |
| --- | --- | --- |
| `--refresh-tags` | off | Refresh macOS Finder tags for all workspace repositories |
| `--prune-worktrees` | off | Automatically prune stale and temporary linked worktrees |
| `--exclude` | | Comma-separated repository names or path patterns to exclude from audit |
| `--timeout` | `30s` | Deadline per repository check (0 to disable) |
| `--config` | | Path to custom `.corral.json` configuration file |
| `--output` | `text` | Output format: `text` or `json` |


## Adopting local repositories

`corralctl adopt` discovers untracked or unmanaged repositories on your filesystem,
optionally relocates them into your structured corral layout, provisions the remote
repository on your target forge (GitHub, GitLab, Gitea, Forgejo, Codeberg, Bitbucket),
and links the local repository's origin remote:

```bash
# Discover untracked repositories and run interactive selection
corralctl adopt ~/Projects --interactive

# Adopt into your workspace and provision on GitHub
corralctl adopt ~/Projects --forge github --owner sebastienrousseau --relocate --target-dir ~/Code

# Dry run adoption preview
corralctl adopt ~/Projects --dry-run
```

| Option | Default | Description |
| --- | --- | --- |
| `--forge` | | Target remote forge (github, gitlab, gitea, forgejo, codeberg, bitbucket) |
| `--forge-url` | | Base URL for self-hosted instances |
| `--owner` | | Remote namespace or user |
| `--visibility` | `private` | Visibility of created remote repo (`private`, `public`) |
| `--relocate` | off | Relocate local repository into structured corral workspace layout |
| `--collection` | | Target collection directory (`Public`, `Private`, `Forks`, `Work`) |
| `--target-dir` | | Destination root directory for relocation |
| `--max-depth` | `0` | Maximum traversal depth to discover repositories (0 for unlimited) |
| `--protocol` | `https` | Git transfer protocol (`https`, `ssh`) |
| `--interactive`, `-i` | off | Enable interactive Bubble Tea candidate selection wizard |
| `--untracked-only` | `true` | Only inspect untracked repositories |
| `--finder-tags` | on (macOS) | Apply managed macOS Finder Tags (`New Repo`) |
| `--tag-only` | off | Flag untracked repositories in macOS Finder without moving files |
| `--dry-run` | off | Simulate operations without modifying local disk or remotes |
| `--output` | `text` | Output format: `text`, `json`, or `ndjson` |

## macOS Finder tags

On macOS, corralctl writes at most one Finder tag on a repository folder, and only when the repository needs a look. A clean, synced repository carries no tag. The tags have no colour: Finder's seven colours are left to your own tags, and corralctl clears the folder colour label earlier releases set.

| Tag | Applied when |
| --- | --- |
| `Needs Fix` | A sync failed, or the repository has a merge conflict or a diverged tracking branch. |
| `In-Flight` | Uncommitted changes, unpushed commits, or stashes exist. |
| `Worktree` | The repository has linked worktrees. |
| `On Hold` | The remote repository is archived. |
| `Experiment` | The repository is a fork, template, or mirror. |
| `Dormant` | Clean, with no commits for over 60 days. |
| `New Repo` | `corralctl adopt` found a local repository with no remote yet. |

Visibility, collection and ecosystem are the folder path (`~/Code/Public/Go/repo`), so they are not tags. The tags earlier releases wrote (`GitHub`, `Visibility: …`, `Collection: …`, `Ecosystem: …`, `Owner: …`, `Pristine` and others) are removed by the next sync or `corralctl doctor --refresh-tags`.

### Searching in Finder

Search `tag:"In-Flight"`, `tag:"Needs Fix"` or `tag:"New Repo"` in Finder or Spotlight, or click the tag in the Finder sidebar. Your own tags, and their colours, are always kept.

## Troubleshooting

| Message | Cause | What to do |
| --- | --- | --- |
| `git not found on PATH` | Git is missing | Install it with your package manager |
| `failed to resolve GitHub token` | No `GITHUB_TOKEN`, and `gh` is missing or signed out | Run `gh auth login`, or set `GITHUB_TOKEN` |
| `FAILED: owner/repo` | A clone or pull failed | Read the reason beside it; `--log-level debug` says more |

Runs never prompt for a credential, so they are safe in cron and systemd
timers. A repository deleted upstream is reported by `--orphans` and removed
only by `corralctl prune --yes`.
