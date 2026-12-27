<!-- SPDX-License-Identifier: GPL-3.0-only -->

# Architecture

How corralctl works, for people changing it. For how to build and test it see
[DEVELOPMENT.md](../DEVELOPMENT.md); for the threat model see
[security-model.md](security-model.md).

## The shape of it

corralctl does two things that share one data model:

1. **Reconcile** a GitHub owner's repositories against a local directory
   tree: clone what is missing, sync what is stale, relocate what moved.
2. **Serve** that tree to AI coding agents over the Model Context Protocol,
   locally and without touching the network.

The second is why the first exists. GitHub's own MCP server already covers
the remote API; the dimension only corralctl can serve is a developer's
already-cloned local mirror.

## Package layout

```text
cmd/corralctl        main(); nothing but a call into cmd
cmd/                 cobra commands, flag validation, config file
internal/engine      the reconciliation loop: workers, layout, migration
internal/adopt       bring an untracked clone under management: relocate, create a remote, push
internal/forge       one adapter per forge: list an owner (Forge), hold a mirror (Target), resolve its token
internal/mirror      `corralctl sync`: walk the tree, guard, push in parallel
internal/github      GitHub API client, paging, retry, token resolution
internal/git         every `git` subprocess, credentials, remote identity
internal/discover    pruned walk that finds unmanaged and untracked clones
internal/tui         Bubble Tea progress view and interactive selector
internal/mcp         the MCP server: index, tools, resources, audit
internal/symbols     declaration extraction: where a symbol is defined
internal/search      text search inside a repository's source files
internal/graph       cross-repository package dependency graph
internal/safefs      opens files under a root without following symlinks
internal/sanitize    bounds and de-fangs untrusted strings
internal/syncguard   the pre-pull checks the CLI and the MCP server share
internal/diag        levelled diagnostics, always to stderr
internal/version     formats the build's version string for display
internal/workspace   reads the owner, collection and language from a clone's path
internal/leanvec     test support: replays what the Lean models in proofs/ answer
```

Internal imports, as `go list -f '{{.Imports}}'` reports them (test files
excluded):

| Package | Imports (under `internal/`) |
|---|---|
| `cmd` | adopt, diag, discover, engine, forge, git, github, graph, mcp, mirror, search, tui, version |
| `internal/engine` | diag, forge, git, github, sanitize, syncguard, tui, workspace |
| `internal/mcp` | adopt, diag, discover, forge, git, github, graph, safefs, sanitize, search, symbols, syncguard, workspace |
| `internal/tui` | discover, git, github, graph, version |
| `internal/adopt` | forge, git |
| `internal/mirror` | engine, forge, git |
| `internal/forge` | git, github |
| `internal/syncguard` | git, github |
| `internal/discover` | git |
| `internal/git` | diag |
| `internal/search` | safefs |
| `internal/symbols` | safefs |
| `internal/diag`, `internal/github`, `internal/graph`, `internal/leanvec`, `internal/safefs`, `internal/sanitize`, `internal/version`, `internal/workspace` | nothing internal |

`internal/mcp` does not reach `internal/engine` or `internal/tui`, so the
MCP server does not link the Bubble Tea stack.
`internal/mcp/import_boundary_test.go` fails if either edge, or any
`charmbracelet` import, appears anywhere in its in-module import graph.

`internal/github` imports nothing internal and stays a leaf deliberately; see
[ADR-0002](adr/0002-github-package-is-a-leaf.md).

## The reconciliation loop

`engine.RunE` is the whole flow. Reading it top to bottom is the fastest way
to understand corralctl.

```text
normalize options
  └─ one place a bad option becomes an error, so CLI, MCP and embedders
     all reject the same inputs for the same reasons

resolve repositories
  ├─ interactive?  TUI selector
  └─ otherwise     paginated GitHub fetch (5 pages in flight, ordered)

prepare workspace          (classic layout only, never on --dry-run)
  ├─ create collections    Public / Private / Work / Forks
  ├─ migrate legacy paths  identity-verified, never by name alone
  └─ normalise directory case for APFS/HFS+

execute jobs
  ├─ discover existing clones, keyed by canonical remote identity
  ├─ N workers, each: relocate → sync-or-clone → Finder tags
  ├─ one consumer drains results into the chosen output format
  └─ q or ctrl+c in the progress view cancels the run's ctx, which
     stops the workers and the git processes they started

report
  ├─ orphan detection (skipped when cancelled: the tree is mid-clone)
  ├─ aggregate JSON, or streamed NDJSON, or text
  └─ exit status: 0 clean, 1 failures, 130 cancelled
```

The same run as a flow, for one owner:

```mermaid
graph TD
    A[User Shell] --> B{corralctl}
    B --> C[Pre-flight: exec.LookPath git]
    C -- Missing --> Z1[Exit: git not found on PATH]
    C -- OK --> D[Resolve auto/token/gh auth]
    D --> E[Forge API: list repos]
    E --> E1["First page<br/>+ resp.LastPage"]
    E1 --> E2{LastPage > 1?}
    E2 -- Yes --> E3["Concurrent fetch<br/>pages 2..N (max 5)"]
    E2 -- No --> F
    E3 --> F[Filtered repository set]
    F --> F1{TUI selector?}
    F1 -- "--select" --> F2[Interactive TUI<br/>/sort, /all, /none, search]
    F1 -- No --> G
    F2 --> G[Layout template render<br/>Collection/Bucket/Name]
    G --> H["Worker pool<br/>(--concurrency)"]
    H --> I{Already cloned?}
    I -- No --> J["git clone (+ blobless/<br/>depth/single-branch)"]
    I -- "Yes (--no-sync)" --> K[SKIP]
    I -- Yes --> L{Smart sync:<br/>pushed_at advanced?}
    L -- No --> M[SKIP up-to-date]
    L -- "Yes (or --force-sync)" --> LG{"Operation in progress,<br/>local commits ahead,<br/>or no upstream?"}
    LG -- Yes --> LR[ERROR: pull refused]
    LG -- No --> N[git pull --rebase --autostash]
    N --> N1["+ optional submodule update<br/>(--ignore-submodule-failures)"]
    J & N1 --> O[Stamp .git/corral-state.json]
    O & K & M & LR --> P{All workers done?}
    P -- No --> H
    P -- Yes --> Q[Cleanup empty legacy dirs]
    Q --> R{--orphans?}
    R -- Yes --> S[Walk baseDir<br/>parse .git/config]
    R -- No --> T[Print summary]
    S --> T
```

Three invariants hold throughout:

- **Every send and receive is guarded by `ctx`.** A cancelled run unwinds
  rather than blocking on a full channel, and `summary.Canceled` tells a
  scripted consumer the result set is partial.
- **Only `--output json` keeps the results.** It is the one format that
  writes an aggregate at the end; text and NDJSON stream each result as it
  arrives, so a streamed run does not hold one record per repository.
- **No error escapes `processRepo`.** Every outcome is a `RepoResult`, so
  one repository failing never aborts the run.

## Identity

The single most load-bearing concept. `git.CanonicalRemote` normalises any
remote URL to `host/path`:

```text
https://github.com/acme/api.git       ─┐
git@github.com:acme/api.git           ─┼─► github.com/acme/api
https://github.com/acme/api           ─┘

https://gitlab.com/group/sub/api.git  ───► gitlab.com/group/sub/api
```

That value decides whether two clones are the same repository, and
therefore gates every destructive operation:

| Operation | Refuses when |
|---|---|
| `migrateLegacy` | the directory's origin is not this repository's |
| `processExistingClone` | the target's origin is not what we mean to sync |
| `prune` | the local remote does not resolve under this owner |
| `corral_delete_repo` | anything unpublished exists in the clone |

Comparing remote URLs with `strings.Contains` instead is how a `gitlab.com`
clone gets counted as a GitHub orphan.

## Layout

The on-disk shape is a Go text template, defaulting to:

```text
{{.Collection}}/{{.Bucket}}/{{.Name}}     →  Public/Go/corral
```

`Collection` is Forks / Private / Public; `Bucket` is the canonicalised
language. The template is validated at flag-parse time so a typo fails
before a paginated fetch, and the rendered path is rejected if it escapes
the base directory.

`by-owner`, `{{.Owner}}/` before the default, gives each user or organisation
a directory. A run without `--layout` follows whichever of the two the
workspace has, and is refused when it would bring a second owner into the
default. `internal/workspace` reads a clone's owner, collection and language
back from its path. See [ADR-0010](adr/0010-by-owner-layout.md).

`by-forge` is the third built-in layout,
`{{.Collection}}/{{.Bucket}}/{{.Host}}/{{.Path}}`, for a workspace that holds
more than one forge. The default has no place for the host, so a run that
would bring a second forge into it is refused before anything is cloned.
`corralctl migrate` moves existing clones to another layout: it plans every
move, refuses the whole set if two would meet, and only then makes the first.
See [ADR-0008](adr/0008-by-forge-layout.md).

## Separate checkouts

`corralctl worktree create` gives an agent a checkout of its own, as a linked
worktree in `.git/corral-worktrees` or, with `--isolation shared`, as a clone
in `.git/corral-clones` that borrows the repository's objects. Both live inside
the clone so that every deletion path meets them: `git.HasUnpublishedWork`
looks into each linked worktree, and refuses while any shared clone exists.
See [ADR-0009](adr/0009-isolation-for-agents.md).

## The MCP server

JSON-RPC over stdio by default, or over Streamable HTTP or the legacy
HTTP+SSE transport ([ADR-0007](adr/0007-three-transports-one-command-line.md)).
Eleven read tools and seven write tools. The write tools are registered
only with `--enable-mutations`, and `corral_delete_repo` only when
`--enable-destructive-mutations` is also set.

```text
Scan(root)  ──►  Index{ Repos []RepoEntry }   cached for scanTTL
                    │
                    ├─ tools:     list_repos, find_repo, get_repo_metadata,
                    │             status_summary, workspace_index, doctor,
                    │             graph_dependencies, discover_repos
                    ├─ symbols:   find_symbol, repo_overview
                    ├─ search:    search_code
                    ├─ resources: workspace index, repo state, tree, file
                    └─ mutations: sync_repo, clone_repo, adopt_repo,
                                  create_worktree, release_worktree,
                                  prune_worktrees, delete_repo
                                  (audited, gated)
```

`clone_repo` and `sync_repo` last as long as the network does. A client that
declares the extension `io.modelcontextprotocol/tasks` gets a task from them
at once, polls it with `tasks/get` and stops it with `tasks/cancel`
(`internal/mcp/tasks.go`). The Go SDK has no support for the extension, so the
methods are registered as custom ones, and the task runs the same middleware
and handler as a direct call. Tasks are held in memory: at most 64, for an
hour after they end, and none across a restart. The audit log is the lasting
record.

## The symbol index

`corral_find_symbol` is the one thing this server can do that a
single-repository code index cannot: resolve a declaration across every
clone on the machine at once.

```text
RepoEntry.Path ──► symbols.ExtractRepo ──► []Symbol   cached, 2-minute TTL
                     │                                 bounded to 24 repos
                     ├─ walk:    serial, skips vendor/node_modules/generated
                     └─ parse:   concurrent, GOMAXPROCS workers
```

Three properties are load-bearing:

- **Definitions only.** A symbol is a name, a kind and a location. The agent
  reads the file; this tells it which file and which line. A call graph
  would be an order of magnitude more to build and to keep correct.
- **No tree-sitter.** Its Go binding is CGO, and corral builds
  `CGO_ENABLED=0`: three of four release targets fail to cross-compile
  with it. See [ADR-0006](adr/0006-symbol-extraction-without-cgo.md). Go
  is parsed with `go/ast`. Python, TypeScript and JavaScript, Rust, C,
  C++, Java, Kotlin, Swift and Protocol Buffers each have a line scanner
  that runs over source with comment and string contents blanked. Each
  language is one `Extractor` registered in `internal/symbols`.
- **Truncation is reported, never silent.** A repository that exceeds the
  file or symbol cap is named in the response, because a caller cannot
  otherwise tell a missing symbol from an absent one.

Three rules govern everything the server returns:

1. **Sandbox.** `SafePath` canonicalises symlinks on *both* sides and
   compares path segments, not string prefixes, so a repository legitimately
   named `..foo` is inside the root while `../../etc` is not.
   `SafeMutationPath` additionally refuses the workspace root itself.
   Repository files are read through `internal/safefs`, which refuses a
   symlink at any path component, so a committed link is never followed.
2. **Untrusted output.** Repository names, branch names, paths and origin
   URLs are chosen by whoever owns the repository. `RepoEntry.Redacted()`
   bounds and de-fangs them at every output site, never at construction,
   because `Path` is what git is handed. See
   [ADR-0003](adr/0003-sanitize-on-output-not-construction.md).
3. **Allowlisted files.** The file resource serves recognised source,
   documentation and non-secret configuration, with a credential denylist
   behind the allowlist. See
   [ADR-0004](adr/0004-file-resource-allowlist.md).

## Concurrency

| Site | Bound | Why |
|---|---|---|
| Repository workers | `--concurrency`, default from CPU count | Each is a `git` subprocess; more is not faster past network limits |
| GitHub page fetches | 5 in flight | Keeps a large org responsive without tripping secondary rate limits |
| `exec` | `--concurrency`, default 4 | One shell per repository |
| MCP scan enrichment | a pool that grows with the queue, capped by `scanWorkers()` | The walk is serial; reading each clone's state is not |

The MCP workspace scan walks the tree serially and hands each repository it
finds to a worker pool (`newScanPool` in `internal/mcp/index.go`), which
starts small and grows while work queues. `BenchmarkScan` measures it: on
2026-12-08, a 1,000-repository synthetic workspace scanned uncached in
about 8 ms on a 24-thread machine (`go test ./internal/mcp -bench
BenchmarkScan`). Real clones cost more per repository than the benchmark's
minimal ones, so treat that as the floor of the walk, not a workspace
promise.

## Output discipline

**Stdout carries the selected output format. Diagnostics go to stderr.**

This is not stylistic. It is what makes `--output json` pipeable, and on the
MCP path stdout *is* the JSON-RPC stream, so a stray `fmt.Println` there
corrupts the protocol. `internal/diag` exists so there is a levelled,
stderr-only channel with no temptation to reach for `fmt`.

## Where state lives

| State | Location | Notes |
|---|---|---|
| Sync sidecar | `<repo>/.git/corral-state.json` | Inside the git dir so it never shows in `git status` |
| Workspace manifest | `<base-dir>/CORRAL.md` | Written with `--workspace-manifest`, refreshed after; never replaces a file corralctl did not generate |
| Config | `$XDG_CONFIG_HOME/corral/config.json` | Keyed by flag name |
| MCP audit log | `$XDG_STATE_HOME/corral/mutations.log` | JSONL, `0600`, size-rotated |

The sidecar is an optimisation only: a missing or corrupt one falls back to
always pulling, so it can never cause a stale working tree.
