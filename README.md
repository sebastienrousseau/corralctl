<!-- SPDX-License-Identifier: GPL-3.0-only -->

<p align="center">
  <img src="https://cloudcdn.pro/corral/v1/logos/corral.svg" alt="corralctl logo" width="128" />
</p>

<h1 align="center"><a id="corral"></a>corralctl</h1>

<p align="center">
  One index of every repository you have cloned, for you and your coding agent. Find a symbol, a string or a dependency across all of them, from local disk.
</p>

<p align="center">
  <a href="https://github.com/sebastienrousseau/corralctl/actions"><img src="https://img.shields.io/github/actions/workflow/status/sebastienrousseau/corralctl/ci.yml?style=for-the-badge&logo=github" alt="Build Status" /></a>
  <a href="https://pkg.go.dev/github.com/sebastienrousseau/corralctl"><img src="https://img.shields.io/badge/go.dev-reference-007d9c?style=for-the-badge&logo=go&logoColor=white" alt="Go Reference" /></a>
  <a href="https://golangci-lint.run/"><img src="https://img.shields.io/badge/lint-golangci--lint-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="golangci-lint" /></a>
  <a href="https://codecov.io/gh/sebastienrousseau/corralctl"><img src="https://img.shields.io/codecov/c/github/sebastienrousseau/corralctl?style=for-the-badge&logo=codecov" alt="Code Coverage" /></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/sebastienrousseau/corralctl"><img src="https://img.shields.io/ossf-scorecard/github.com/sebastienrousseau/corralctl?style=for-the-badge&label=OpenSSF%20Scorecard&logo=openssf" alt="OpenSSF Scorecard" /></a>
  <a href="https://www.bestpractices.dev/projects/13455"><img src="https://img.shields.io/cii/level/13455?style=for-the-badge&label=OpenSSF%20Best%20Practices&logo=openssf" alt="OpenSSF Best Practices" /></a>
  <a href="https://docs.corrallib.com"><img src="https://img.shields.io/badge/docs-docs.corrallib.com-brightgreen?style=for-the-badge&logo=github" alt="Documentation" /></a>
  <a href="https://github.com/sebastienrousseau/corralctl/releases/latest"><img src="https://img.shields.io/github/v/release/sebastienrousseau/corralctl?style=for-the-badge" alt="Release Version" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-GPL--3.0-blue?style=for-the-badge" alt="License" /></a>
  <a href="https://glama.ai/mcp/servers/sebastienrousseau/corralctl"><img src="https://glama.ai/mcp/servers/sebastienrousseau/corralctl/badges/score.svg" alt="Glama MCP server score" height="28" /></a>
</p>

<p align="center">
  <img src=".github/demo.gif" alt="corralctl Demo" width="100%" />
</p>

---

## Contents

- [Overview](#overview): what it does, and why
- [Install](#install)
- [Quick Start](#quick-start): from nothing to a connected agent
- [MCP Server](#mcp-server-for-ai-agents): tools, clients and safety
- [Keeping the workspace in step](#keeping-the-workspace-in-step): clone, sync, prune, mirror
- [Architecture](#architecture)
- [When not to use corralctl](#when-not-to-use-corralctl)
- [Requirements](#requirements)
- [Stability guarantees](#stability-guarantees)
- [Security & hardening](#security--hardening)
- [Documentation](#documentation)
- [License](#license)

## Overview

A coding agent can say where something is defined in the repository it has
open. corralctl answers across every clone on the machine:

```jsonc
// corral_find_symbol { "name": "CanonicalRemote" }
{
  "total_matched": 1,
  "symbols": [
    {
      "repo": "Public/Go/corralctl",
      "symbol": "CanonicalRemote",
      "kind": "func",
      "file": "internal/git/git.go",
      "line": 266
    }
  ]
}
```

- **One index over every clone.** Symbols, file contents, package
  dependencies and repository state, through an
  [MCP server](#mcp-server-for-ai-agents) or the `search`, `graph` and
  `status` commands.
- **Local and read-only by default.** The server reads what is on disk, makes
  no network call and never contacts a forge API. Tools that change anything
  are off until you [turn them on](#safety).
- **It fills and maintains the workspace too.** `corralctl clone` brings in an
  owner's repositories from GitHub, GitLab, Gitea, Forgejo, Codeberg or
  Bitbucket, files them as `Public/Go/name`, and
  [keeps them in step](#keeping-the-workspace-in-step).
- **It refuses rather than guesses.** Nothing holding uncommitted, unpushed,
  stashed or gitignored work is removed. See the
  [security model](docs/security-model.md).

How fast it is, and on which machine, is in
[docs/performance.md](docs/performance.md). How often its lookups are right is
measured in CI and published with each release as `eval-report.json`.

## Install

| Channel | Command |
| :--- | :--- |
| **mise** (macOS, Linux) | `mise use -g github:sebastienrousseau/corralctl` |
| **Homebrew** (macOS) | `brew install sebastienrousseau/tap/corralctl` |
| **Arch Linux** (AUR) | `yay -S corralctl-bin` |
| **Nix** | `nix profile install github:sebastienrousseau/corralctl` |
| **Go** | `go install github.com/sebastienrousseau/corralctl/cmd/corralctl@latest` |
| **Docker** | `ghcr.io/sebastienrousseau/corralctl:latest` |

Homebrew here is a cask, which Linux refuses: use mise, or the `.deb` and
`.rpm` packages and tarballs on each
[release](https://github.com/sebastienrousseau/corralctl/releases/latest).
A `go install` build reports its version as `dev`.

To build from source:

```bash
git clone https://github.com/sebastienrousseau/corralctl.git
cd corralctl
make install            # installs ~/.local/bin/corralctl
```

Go 1.27.0 to 1.27.2 carry a `crypto/x509` advisory that corralctl reaches; see
the [minimum toolchain policy](docs/packaging.md#minimum-toolchain-policy).
[Verifying a download](pkg/VERIFY.md) covers signatures and provenance.

## Quick Start

```bash
gh auth login                    # or set GITHUB_TOKEN; not needed for clones you already have
corralctl init my-username       # check credentials, preview the first sync
corralctl init my-username --yes # create the workspace and clone into it
```

`init` changes nothing without `--yes`. It ends by printing the command that
connects an agent to the workspace it chose, for Claude Code:

```bash
claude mcp add corral -- corralctl mcp --root ~/Code
```

and the equivalent JSON for clients configured by file. The workspace then
looks like this:

```text
~/Code/
├── Public/
│   ├── Go/corralctl/
│   └── Web/project.github.io/
├── Private/
│   └── Python/internal-tool/
└── Forks/
    └── Rust/upstream-project/
```

Already have a directory full of clones? Point `corralctl mcp --root` at it,
or read the guide for coming from [ghq](docs/migrating/from-ghq.md),
[a script](docs/migrating/from-a-script.md),
[a code index](docs/migrating/from-a-code-index.md) or
[an unsorted `~/src`](docs/migrating/from-an-unsorted-directory.md).

## MCP Server (for AI agents)

`corralctl mcp` serves the workspace to any client that speaks the Model
Context Protocol, over stdio by default. GitHub's own MCP server covers issues,
pull requests and remote search; this one covers the clones on your disk.

| Tool | Answers |
| :--- | :--- |
| `corral_find_symbol` | Where is this declared, in any clone? |
| `corral_search_code` | Where does this text appear, in any clone? |
| `corral_repo_overview` | What is this repository, in one call? |
| `corral_graph_dependencies` | Which of my repositories depend on this one? |
| `corral_list_repos`, `corral_find_repo` | Which clones do I have? Which one is this name? |
| `corral_get_repo_metadata`, `corral_status_summary`, `corral_workspace_index` | What state are they in? |
| `corral_doctor`, `corral_discover_repos` | What needs attention? What is not managed yet? |

Symbols are indexed for Go, Python, TypeScript, JavaScript, Rust, C, C++, Java,
Kotlin, Swift and Protocol Buffers. A symbol is a name, a kind and a location:
corralctl tells an agent which file to open, and does not resolve types or find
references.

[The MCP guide](https://docs.corrallib.com/mcp/) covers client configuration,
Docker, resources, prompts, the HTTP transports and every write tool.

### Safety

- **Writing is opt-in, and deleting twice.** `--enable-mutations` adds clone,
  sync, adopt and worktree tools. Deleting a clone also needs
  `--enable-destructive-mutations`, and a person approves each deletion.
- **Every change is audited.** The intent is recorded before anything happens;
  a change whose intent cannot be recorded does not run.
- **Paths and files are confined.** Requests outside the root are refused, no
  symlink in a repository is followed, and credential files are never served.
- **No open port unless you ask.** The HTTP transports bind to loopback; a
  routable address needs `--allow-remote` and a bearer token.

The argument and the tests behind each of these are in the
[security model](docs/security-model.md).

## Keeping the workspace in step

| Command | Does |
| :--- | :--- |
| `corralctl clone <owner>` | Clone what is missing and pull what is stale |
| `corralctl plan <owner>` | Show what `clone` would do |
| `corralctl status`, `corralctl doctor` | Report the state and health of every clone |
| `corralctl search`, `corralctl graph` | Search code, or map dependencies, from the shell |
| `corralctl exec "<cmd>"` | Run a command in every clone |
| `corralctl worktree`, `corralctl branch` | Give an agent its own checkout; branch many repositories at once |
| `corralctl migrate` | Move the clones to another layout |
| `corralctl prune <owner>` | Remove clones deleted upstream, refusing any with unpublished work |
| `corralctl adopt [path]` | Bring untracked local repositories under management |
| `corralctl sync --to <forge>` | Mirror the workspace to another forge |
| `corralctl deps` | Triage Dependabot pull requests across an owner |

- **Repeat runs are cheap.** The last push seen is recorded in
  `.git/corral-state.json`, and a clone with nothing new is not pulled.
- **Results go to stdout, diagnostics to stderr**, so `--output json` stays
  parseable.
- **A second owner or forge needs its own layout.** The default has no place
  for either, so it is refused until `corralctl migrate --layout by-owner`, or
  `by-forge`, has made room for it.

[The usage guide](https://docs.corrallib.com/usage/) explains each command,
and `corralctl <command> --help` or its man page lists every flag. The
[examples](examples/README.md) call the packages from Go.

## Architecture

corralctl reconciles a forge's list of repositories against a directory tree,
then serves that tree. Both halves share one notion of identity, the canonical
remote of a clone, which decides every sync, move and deletion.
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) has the flow diagram, the package
layout and the invariants; the [decision records](docs/adr/README.md) say why.

## When not to use corralctl

- **You want a backup.** These are working copies. Use `git clone --mirror`
  for a complete one.
- **You need a forge that is not listed above.** Clones from anywhere are
  indexed, but `corralctl clone` lists owners on those six services only.
- **You need type-aware navigation.** A language server resolves types and
  references, one project at a time. corralctl tells you which project.
- **Your repositories cannot move.** `clone` files them by its layout. Set
  `--layout` to match your tree, or use the MCP server alone.
- **You use Windows without WSL.** Binaries are published, but it is tested
  less than macOS and Linux.

## Requirements

| | |
| :--- | :--- |
| **git** | 2.31 or newer, on `PATH` |
| **Go** | To build only: the `go` directive in [`go.mod`](go.mod), and [when it may rise](docs/packaging.md#minimum-toolchain-policy) |
| **gh** | Optional: supplies the GitHub token when `GITHUB_TOKEN` is not set |

## Stability guarantees

corralctl is before 1.0 and follows SemVer, with the patch digit moving for
everything until then. What counts as breaking is behaviour: the default
layout, the `--output json` shape beyond added fields, an exit code, an MCP
tool, or a refusal that becomes permissive.

**Deprecation window.** A deprecated flag or tool keeps working for at least
one minor release after the one that announces it, and warns on stderr.

**Announced:** a later release makes `--blobless` the default for new clones,
which downloads file contents when they are first needed. Pass `--full-clone`,
or set `"full-clone": true` under `"defaults"` in the configuration, to keep every file local.

## Security & hardening

Report a vulnerability through the private process in
[SECURITY.md](SECURITY.md), not a public issue.

- Credentials never reach `argv` or `.git/config`, and go only to the forge
  they belong to.
- A clone's own configuration cannot run a program: hooks are disarmed, and a
  clone that names a filter or credential helper is refused until you trust it.
- Releases are signed with keyless cosign, carry SLSA provenance and an SBOM,
  and are reproducible from the commit.

Each claim is argued, with its tests, in
[docs/security-model.md](docs/security-model.md).

## Documentation

| Resource | Where |
| :--- | :--- |
| **User manual** | <https://docs.corrallib.com>, or `man corralctl` offline |
| **API reference** | <https://pkg.go.dev/github.com/sebastienrousseau/corralctl> |
| **Contributing** | [CONTRIBUTING.md](CONTRIBUTING.md) and [DEVELOPMENT.md](DEVELOPMENT.md) |
| **Packaging** | [docs/packaging.md](docs/packaging.md) |
| **Support** | [SUPPORT.md](SUPPORT.md) |

**THE ARCHITECT** ᛫ [Sebastien Rousseau](https://sebastienrousseau.com)  
**THE ENGINE** ᛞ [EUXIS](https://euxis.co) ᛫ Enterprise Unified Execution Intelligence System

## License

Licensed under the **[GNU General Public License v3.0](LICENSE)**.

<p align="right"><a href="#corral">Back to Top</a></p>
