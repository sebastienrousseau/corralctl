# corralctl: Security Model & Assurance Case

**Status:** Living document. Last full review: 2026-12-26, for v0.0.68.
**Owner:** Sebastien Rousseau ([@sebastienrousseau](https://github.com/sebastienrousseau)).
**Scope:** the `corralctl` binary, the MCP server it ships, the release
pipeline that produces its artefacts, and the on-disk state it manages.

This document is corralctl's **assurance case**: a structured argument that the
project is secure to a stated level, with the evidence that backs each
claim. It is deliberately narrower and more explicit than a marketing-style
"security policy". Reviewers, packagers, and downstream users should be
able to read this document and understand *what corralctl protects*, *what it
does not protect*, *what could go wrong*, and *what compensating controls
exist*.

It maps onto the CII Best Practices Silver-tier `assurance_case` criterion
and the OSPS Baseline `SEC-*` controls; individual claims are tagged with
the specific criterion or control they satisfy.

---

## 1. What corralctl is

corralctl (`corralctl`) is a Go CLI that clones and organises a user's own
repositories (from GitHub, GitLab, Gitea, Forgejo, Codeberg or Bitbucket)
into a local directory tree grouped by visibility and
language. It also ships an MCP server that lets an LLM query the local
mirror without network access.

It is:

- A **read-only** tool toward the forge it clones from: `corralctl clone`
  lists repositories through the API, then clones and fetches.
- A **write** tool from the local-filesystem perspective (creates
  directories, `git clone`, `git pull`).
- A **write** tool toward a destination forge only when asked to be one:
  - `corralctl sync` creates repositories on the destination, pushes every
    local branch and tag with `--prune` (deleting destination branches and
    tags that do not exist locally, and force-updating tags), and on Gitea, Forgejo
    and Codeberg can repoint the destination's default branch. C6 and C7
    bound what it pushes and where its credentials go.
  - `corralctl adopt`, and the MCP `corral_adopt_repo` tool behind
    `--enable-mutations`, create one repository and push the current
    branch to it.
  - `corralctl deps apply --live` creates branches, merges and closes pull
    requests, and merges release pull requests it opened. C9 bounds it.
- **Never** a tool that force-pushes a branch, unless the user passes
  `corralctl sync --exact`, which asks for a destination that is a replica
  of the local clone (C6).

## 2. Trust boundaries

corralctl operates across four trust boundaries:

| # | Boundary                              | Direction     | What crosses it                                  |
|---|---------------------------------------|---------------|--------------------------------------------------|
| 1 | User's shell → `corralctl` process    | in            | CLI flags, environment (`GITHUB_TOKEN`), stdin   |
| 2 | `corralctl` → forge API               | out           | REST requests with that forge's token            |
| 3 | `corralctl` → local filesystem        | out           | `git clone`/`git pull` writes under target dir   |
| 4 | MCP client (LLM host) → MCP server    | in            | JSON-RPC calls; gated mutations may write locally |

Boundary 2 also includes git traffic to the same forge, over HTTPS or SSH. A
self-hosted instance is contacted only when the operator names it.

Boundary 4 is a pipe by default: the client launches the server as a
subprocess and nothing else can reach it. `--transport streamable-http` or
`--transport sse` (and the older `--http`) turns it into a socket.
The server supports a bearer token (`--token-file` or `CORRAL_MCP_TOKEN`;
`--token` is deprecated because argv is visible through `ps`). A missing or
wrong token is answered `401` with a `WWW-Authenticate` challenge. It also
validates `Host` and `Origin` headers to protect against CSRF and DNS
rebinding attacks. `Host` must name loopback or an `--allowed-origins`
entry. A request that carries an `Origin` (which every browser request
does) is refused unless that origin is listed in `--allowed-origins`; a
loopback origin is not trusted by default, because any local dev server is
one. Every response carries `Vary: Origin`.

A routable bind, for a transport or for `--metrics-addr`, is refused unless
the operator passes `--allow-remote` and sets a token; `--allow-remote`
without a token is refused too. The server has no TLS listener: on a
routable address the token and every response travel in clear text unless
a TLS-terminating proxy sits in front, and the server prints that warning
when it starts. There is no OAuth resource-server mode. Anyone who holds
the token, or can reach a loopback socket that has none, has the server's
capability according to configured flags.

The token is compared in constant time. A session of the `2025-11-25`
revision is a transport convenience, not a credential: its id authorises
nothing, every request still needs the token, and one idle for an hour is
closed. Several sessions can reach one clone at once, so syncs and
deletions of a clone are serialised by a lock per clone.

## 3. Security properties (claims)

We claim the following properties. Each is followed by the evidence.

### C1. corralctl does not persist or log resolved GitHub credentials

**Argument.** corralctl resolves credentials from `GITHUB_TOKEN`, `GH_TOKEN`,
or `gh auth token`. HTTPS Git authentication is injected through process
environment configuration, not command arguments or repository config. Clone
URLs accepted by the opt-in MCP mutation API may target other hosts, but their
userinfo and query strings are redacted before audit logging.

**Evidence.**

- `internal/git/git.go` supplies the GitHub authorization header through
  `GIT_CONFIG_*` environment variables scoped to `https://github.com/`.
- Mutation tests assert credential-bearing URLs are redacted in audit records.
- No telemetry / analytics dependency. `go list -deps ./...` includes no
  analytics SDK.
- `--dry-run` prints the exact operations without executing them, so an
  auditor can inspect intended I/O.

### C2. corralctl cannot write outside the user-specified target directory

**Argument.** Engine layout results reject absolute paths and traversal.
MCP paths are canonicalised against the workspace, while file resources are
additionally confined to the selected repository. Every read of a repository
file (the file resource, `corral_search_code`, the symbol index) goes through
`internal/safefs`, which refuses a symlink at any component of the path and
checks that the file opened is the file checked, so neither a link out of the
workspace nor a link to a refused name (`readme.md -> .env`) is followed.
Mutation targets are checked with the same root sandbox before any filesystem
operation.

A layout may be built from a clone's remote URL (`by-forge`, `by-owner`,
`{{.Host}}`, `{{.Path}}`), and that URL comes from a config file anybody may have written.
A URL with a part that is empty, `.`, `..` or `.git`, or that holds a
separator or control character, is refused rather than used as a path.

The workspace manifest is the one file written beside the clones rather than
in one, and only on request. It replaces nothing corralctl did not generate,
and an existing `AGENTS.md` is never opened. Because agents read it, names in
it are sanitised and rendered as code, and remote URLs appear as host and
path, without any credential they carry.

**Evidence.**

- Preflight (`cmd/preflight.go`) prints the absolute target path before
  any network call and requires a TTY confirmation when the directory
  doesn't exist and `--yes`/`--dry-run` isn't set.
- Engine tests assert no writes occur when `--dry-run` is passed.
- `internal/git/git.go` invokes `git` with `-C <targetDir>` and never
  interpolates untrusted input into shell.
- `internal/mcp/sandbox_fuzz_test.go` fuzzes `Index.SafePath` and
  `Index.SafeMutationPath` against the invariant that an accepted path always
  resolves inside the configured root, comparing whole path segments rather
  than string prefixes. Run continuously in CI (`.github/workflows/fuzz.yml`)
  with the largest budget of the seven fuzz targets.
- `internal/safefs/safefs_test.go` asserts the symlink, non-regular-file,
  traversal and check-then-swap refusals; `symlink_test.go` in
  `internal/search`, `internal/symbols` and `internal/mcp` asserts that a
  committed link is never followed by search, symbols or the file resource
  (GHSA-7pgr-hvf8-xxfg, GHSA-2mm5-xrpm-cv2p).
- `TestManifestNeverWritesToAnothersFile` and `TestManifestRowsAreData` in
  `internal/engine/manifest_test.go`; `TestMigrateLayoutRefusesBeforeMoving`
  in `internal/engine/migrate_layout_test.go`.

### C3. The release artefacts you download are the artefacts we built

**Argument.** Every release is:

1. Built by a GitHub-hosted runner from a semantic-version tag whose commit is
   verified as reachable from `main`.
2. Signed keylessly with cosign (Sigstore/Fulcio/Rekor).
3. Accompanied by an SLSA v1.0 provenance attestation produced by
   `actions/attest-build-provenance`.
4. Published together to the same GitHub Release under the tag. Since v0.0.26
   the provenance bundle is attached as a release asset,
   `checksums.txt.intoto.jsonl`, as well as being recorded in GitHub's
   attestation store, so provenance is verifiable by anyone holding the
   artefact, without knowing the attestation API exists.

Users can verify with:

```bash
gh attestation verify corralctl_*_linux_amd64.tar.gz \
  --owner sebastienrousseau
cosign verify \
  --certificate-identity-regexp='https://github.com/sebastienrousseau/corralctl/.github/workflows/release.yml@refs/tags/.*' \
  --certificate-oidc-issuer=https://token.actions.githubusercontent.com \
  ghcr.io/sebastienrousseau/corralctl:VERSION
```

**Evidence.**

- `.github/workflows/release.yml` shows the full pipeline; every action
  is SHA-pinned per OpenSSF Scorecard `Pinned-Dependencies`.
- The release workflow runs `go test ./...` before GoReleaser and attests the
  generated checksum manifest; OCI images are signed separately with cosign.

### C4. MCP mutations require explicit capability gates and durable audit intent

**Argument.** The default server registers only read operations. Clone and sync
require `--enable-mutations`; deletion additionally requires
`--enable-destructive-mutations`. A mutation refuses to start unless its intent
record is durably appended. Completion or failure is linked by operation ID.
Deletion refuses dirty or unpublished state across every branch, stashes,
local-only or divergent tags, gitignored content, and submodules holding
unpublished commits; it refuses a target that is not a git repository, and the
workspace root itself. It fails closed when verification is unavailable.

Unpublished state includes the checkouts made from a clone. Uncommitted work
in any linked worktree counts, and a clone is never removed while a shared
clone (`--isolation shared`) borrows its objects. Before v0.0.68 uncommitted
work in a linked worktree was not seen, so `prune` and `corral_delete_repo`
could remove a clone together with it. Worktrees are looked for inside the
clone and not only where Git recorded them, because Git records absolute
paths and a deletion renames the clone before its second checks. Gitignored
files count too, in the clone and in the worktrees inside it. Before v0.0.68
`prune` did not look for them.

What is deleted is what was checked. The clone's parent directory is held open
from before the first check, reached without following a link, and the
rename, restore and removal go through that handle. Path and handle are
compared before and after the second pass of the checks. The checks are git
processes and take a path, so one window remains: a swap made and undone
between those comparisons, by a process that can already write to the
workspace.

Those refusals bound *mistakes*, not intent: an agent that has been talked
into deleting the one clone holding no unpublished work passes every one of
them, because the request is well-formed and the checks all succeed. So the
capability gate, decided once at startup, is not the only authority a
deletion needs. Each individual deletion is put to a person over MCP
elicitation before it runs, which is access control at the execution layer
rather than in prompt text. A client that cannot ask its user anything cannot
delete; the confirmation fails closed when it cannot be obtained.
`--no-confirm-deletes` removes this, and is documented as appropriate only
for an unattended workspace the operator is willing to lose.

A clone or a sync that runs as an MCP task passes the same gates, refusals and
audit records, because it runs the same handler. A task id carries at least
128 random bits, no method lists tasks, and over HTTP each request for one
needs the bearer token like any other. There is one token, so whoever holds it
and learns an id can read or cancel that task. Stopping the server stops its
tasks and waits for their audit records.

**Evidence.**

- `internal/mcp/tasks_test.go` covers tasks over HTTP: who is offered one, a
  cancelled clone, a refused one, an unknown id and a full store.
  `proofs/Corralctl/Tasks.lean` proves that a finished clone is never reported
  as cancelled.
- `internal/mcp/mutations_test.go` covers capability gates, audit failures,
  credential redaction, and delete refusal paths.
- `internal/mcp/confirm_test.go` covers the confirmation: approval, refusal,
  a dismissed prompt, a client that cannot be asked, and a client that fails
  while answering; each asserted against whether the directory still exists,
  and driven over a real client session rather than a direct handler call.
  It also asserts that a deletion the refusal cascade would decline never
  reaches a person, so the prompt does not become something people learn to
  click through.
- `internal/mcp/coverage_paths_test.go` covers the audit-failure arm of every
  refusal and of every completed mutation, so an unloggable mutation cannot
  proceed quietly.
- `internal/git/git_test.go` covers non-current branches, stashes, tags, and
  linked worktrees.
- `internal/mcp/delete_pin_test.go` swaps a parent directory at each step of a
  deletion and asserts nothing outside the checked clone is touched.
- `internal/git/worktree_work_test.go`, `moved_worktree_test.go` and
  `shared_clone_test.go` cover work
  held in linked worktrees and in shared clones, including the cases where it
  cannot be read.
- `internal/git/submodule_test.go` covers the submodule guard against real
  repositories with real submodules, and the ignored-content guard.
- The mutation audit log rotates at 8 MiB keeping three generations
  (`internal/mcp/audit.go`), so audit retention cannot be defeated by filling
  the disk.

### C5. corralctl fails closed on empty or hostile upstream state

**Argument.** For repositories with no commits, corralctl detects the
condition with `git rev-parse --verify -q HEAD^{commit}` (`internal/git`)
and marks the repo `SKIP` instead of running `git pull` (which would
error with "couldn't find remote ref HEAD"). No further work is
attempted on that repo.

**Evidence.**

- `internal/engine/engine_empty_test.go` asserts SKIP + no pull.

### C6. `corralctl sync` rewrites a branch only under `--exact`, and never pushes a clone onto its own forge

**Argument.** Every function that pushes lives in `internal/git/mirror.go`:
`git.PushMirror`, `git.PushRef` and `git.PushBranch`, none of which passes a
force flag, and `git.PushMirrorExact`, which forces branches and is reached
only from `sync --exact`; `git.EnsureRemote` beside them only configures
the remote. `--exact` is opt-in per run. Before it pushes, it refuses a
clone with any branch behind its upstream (`git.StaleBranches`), the case
in which forcing would rewind the destination to an older state than the
source holds, and it reports every ref it overwrote as `old...new`
(`TestPushMirrorExactRewindsAndReports`, `TestExactRefusesAStaleClone`).
`git.PushRef` pushes one branch ahead of the mirror push, when a destination's
default branch is about to be pruned and must first be repointed at the local
default (a forge rejects a push that deletes its default branch). The mirror
push is a single
`git push --prune --no-verify <remote> refs/heads/*:refs/heads/*
+refs/tags/*:refs/tags/*`: branches carry no force marker, so a
non-fast-forward is refused by git and surfaced as an error, while tags are
forced because the local tag namespace is authoritative for a mirror. The
claim is about rewriting, not deleting: `--prune` deletes every destination
branch and tag with no local counterpart, and "local" is the clone's
`refs/heads`, so an upstream branch the clone holds only as
`refs/remotes/origin/<name>` is neither pushed nor kept on the destination
(`TestPushMirrorCarriesOnlyLocalBranches`). Before
any push, `internal/mirror` compares the destination's host with every host
`origin` may reach: as written, as git rewrites it (`insteadOf`), as ssh
resolves it (`ssh -G`), and with a forge's port-443 SSH host folded to the
forge. It skips the pair when any matches, so a clone taken *from* a forge is
never pruned against that forge. A destination repository
that already exists with the other visibility is refused rather than reused.
A destination is created public only when the visibility the source forge
reported at the last `corralctl clone` (recorded in the clone's state
sidecar) is public and the clone's directory says public; a clone with no
record is private wherever it sits.

**Evidence.** `internal/git/mirror_test.go` pushes to a real bare repository
and asserts all three properties; `internal/mirror/mirror_test.go` covers the
origin guard in real and dry runs and the visibility refusal;
`internal/mirror/visibility_test.go` and `internal/engine/visibility_test.go`
cover the recorded visibility;
`internal/mirror/origin_guard_test.go` covers `insteadOf`, ssh aliases and
`ssh.github.com` (GHSA-mmpx-r9vh-gjxv).

### C7. `corralctl sync` presents each credential to exactly one forge

**Argument.** A destination's token reaches git as an
`http.<scheme>://<host>/.extraheader` config entry in the process
environment, scoped to that destination's origin, and is never written to
`.git/config` or placed in a URL. The push path deliberately does not use
the helper that attaches the clone credential to every clone and pull, so a
push to GitLab carries the GitLab credential and nothing else.

**Evidence.** `pushAuthEnv` in `internal/git/mirror.go`, and
`TestPushMirrorScopesTheCredential`.

### C8. corralctl disarms git hooks and dangerous external protocols during execution

**Argument.** Automated operations (clone, pull, mirror, submodule updates) run
with explicit configuration disarming git hooks (`-c core.hooksPath=/dev/null`)
and any fsmonitor command a clone's config names (`-c core.fsmonitor=false`),
disallowing external protocol helper execution (`-c protocol.ext.allow=never`),
and refusing local-path submodule URLs (`-c protocol.file.allow=user`,
CVE-2022-39253), whatever the user's or the repository's config says.
Signing and signature checks are off (`commit.gpgSign`, `push.gpgSign`,
`log.showSignature`), so a `gpg.program` a clone names never runs.

Some keys cannot be disarmed that way without discarding the user's own
global settings: a filter driver (`filter.<name>.clean` runs on an ordinary
`git status`), a credential helper, `core.sshCommand`, a diff or merge
driver, an include. Before running git in an existing clone, corralctl
reads that clone's local and worktree config files itself, which runs
nothing, and refuses when they set one of those keys, naming the keys and
never their values. The user opts a clone back in from their global config
only (`git config --global --add corral.trustLocalConfig <path>`, or `*`
for all), as git's own `safe.directory` works, so a clone cannot trust
itself. The child environment also drops `GIT_DIR`,
`GIT_WORK_TREE`, `GIT_INDEX_FILE` and the other variables that would point git
at a different repository than the one named with `-C`.

**Evidence.** `hardeningArgs` and `childEnv` in `internal/git/env.go`,
`checkLocalConfig` in `internal/git/trust.go` with
`TestRiskyKeysHidesNothingGitReads`, which compares it with real git,
`proofs/Corralctl/Config.lean`,
`TestLocalConfigProgramDoesNotRun` and `TestRunnersRefuseUntrustedConfig`
in `internal/git/trust_test.go`,
`TestGitHooksAreDisarmedDuringOperations` in `internal/git/hardening_test.go`,
and `TestFsmonitorHookIsDisarmed`, `TestFileProtocolSubmodulesStayRefused` and
`TestChildEnvIgnoresRepositoryRedirects` in `internal/git/env_test.go`.

### C9. `corralctl deps apply` changes nothing without `--live`, and merges only what it can account for

**Argument.** Without `--live` it prints each step and makes no change. With
it, `--signoff` is required, since the merge commits carry the maintainer's
DCO. Dependabot updates are merged into a release branch, never into the
default branch, and only those tiered as safe to fold; the rest are left to a
person. An update shared by several repositories goes to one first, and the
others wait for its checks. Three failures in a row stop the run.

It later merges a release pull request only if the pull request carries its
label, its checks pass, and every commit is a Dependabot change, a fold, an
update from the base, or a `chore(release):` commit.

**Limits.** That last test reads commit subjects and author logins. Someone
who can already push to the release branch can write a `chore(release):`
commit holding anything, so branch protection and required review on the
default branch remain the control against a hostile collaborator. The merge is
also not pinned to the commit whose checks were read: a push between the two
is caught only by the repository's own required checks.

**Evidence.** `cmd/deps_apply_test.go` (`TestDepsApplyDryRunChangesNothing`,
`TestDepsApplyLiveNeedsASignoff`, `TestDepsApplyHoldsTheSiblingsWhenTheCanaryDoesNotPass`,
`TestDepsApplyStopsAfterThreeFailuresInARow`) and
`internal/deps/settle_test.go`.

### C10. A shared clone keeps an agent's hooks, config and refs out of the developer's clone

**Argument.** A linked worktree shares its repository's hooks, configuration,
branches and stash, so an agent working in one can leave a hook that the
developer's next commit runs. `--isolation shared` makes a clone with its own
of all four. Its `origin` is the repository's own origin, so a push cannot
land in the developer's clone.

**Limits.** This separates git state; it is not a sandbox. The agent runs as
the same user and can write anywhere that user can. Worktrees remain the
default because they are faster. A shared clone reads objects from its parent,
which keeps refs to those it had when the clone was made. Objects the parent
gains later and then deletes are not kept for it.

**Evidence.** `TestSharedCloneIsIsolated` makes the same changes in both kinds
of checkout and asserts what reaches the parent;
`TestParentWithSharedCloneIsNotDeletable` and `TestRemoveSharedCloneRefusesWork`
cover deletion. All are in `internal/git/shared_clone_test.go`.

## 4. Threats considered and out of scope

### In scope

- **Malicious CLI arg**: mitigated by preflight banner + confirm (C2).
- **Token leakage in logs**: tokens are never logged, and `corralctl init`
  reports only whether one was found (`TestInitCredentials`).
- **Supply chain against release**: mitigated by SHA-pinned actions +
  cosign + SLSA (C3).
- **Dependency compromise**: mitigated by Dependabot on `go.mod` and by
  `govulncheck` in CI; `go.sum` locks transitive hashes.
- **Execution of untrusted git hooks or external helpers**: mitigated by
  enforcing `-c core.hooksPath=/dev/null`, `-c core.fsmonitor=false`,
  `-c protocol.ext.allow=never` and `-c protocol.file.allow=user` on all
  automated git subprocess invocations, and by refusing to run git in a
  clone whose own config names a program (a filter, credential helper,
  `core.sshCommand`) unless the user's global config trusts it (C8).
- **Cross-origin attacks and unauthorized MCP access**: mitigated by
  bearer-token authentication (required for any routable bind), an `Origin`
  allowlist that trusts nothing by default, and loopback binding
  enforcement (Boundary 4). Transport encryption is not: a remote listener
  needs a TLS-terminating proxy.

### Out of scope

- **Compromise of the maintainer's laptop or GitHub account.** The
  maintainer's account is the root of trust; if it is compromised, a
  malicious release could be signed and shipped. Sigstore's Rekor
  transparency log makes such a release publicly auditable after the
  fact but does not prevent it. Users concerned about this scenario
  should pin to a specific release tag+digest.
- **Attacks against a forge itself.** corralctl trusts the forge it lists
  from as authoritative for repository state.
- **Denial of service via GitHub rate limits.** corralctl respects
  `X-RateLimit-*` headers and backs off, but cannot prevent a mistuned
  cron job from exhausting the user's own rate budget.

## 5. Assumptions

- The user's `GITHUB_TOKEN` has only the scopes corralctl needs
  (`repo`, `read:user`). corralctl does not need `write:*` scopes. `repo`
  already grants write access, which `adopt` (creating a remote) and
  `deps` (merging) use.
- A mirror target's token (`GITEA_TOKEN`, `GITLAB_TOKEN` and the others
  the usage guide lists) carries that forge's write scope, since `sync` creates
  repositories and pushes there. It is sent only to that forge's origin.
- `git` is installed and version ≥ 2.31. Credentials reach git as
  `GIT_CONFIG_COUNT`/`GIT_CONFIG_KEY_0` environment entries
  (`internal/git/clone_pull.go`, `internal/git/mirror.go`), which git
  reads from 2.31.0 on; an older git ignores them, so a clone or push
  that needs the token runs without it. git 2.31 to 2.35
  read `core.fsmonitor=false` as a hook named `false`, which runs the
  `false` command and disarms a repository's own fsmonitor all the same.
- The user's clock is roughly correct (needed for TLS validation and
  Rekor entry timestamps).
- The user runs a supported OS: recent Linux, macOS ≥ 14, or Windows 11.
- The filesystem under the target directory is not simultaneously
  written to by another corralctl process.

## 6. Compensating controls (bus factor + solo maintainer)

corralctl has a single maintainer. This is a real risk to sustained
security response. Mitigations:

- **Public assurance case (this doc)**: a successor maintainer or
  reviewing packager can pick up where the current maintainer left off
  without back-channel context.
- **Documented signing keys**: `GOVERNANCE.md` records the SSH signing
  key fingerprint; a successor can publish a new key and users can
  reason about the transition.
- **Documented external services**: `MAINTAINERS.md` catalogues every
  external account (Homebrew tap, AUR, ghcr.io, DNS) so continuity is
  auditable rather than tribal.
- **Fork-and-continue is explicit**: GPL-3.0 licensing + the six-month
  unresponsive-maintainer clause in `GOVERNANCE.md` normalise the
  community-fork path.

## 7. Review and update

The 2026-12-26 review re-read every claim against the code and covered what
had arrived since 2026-07-01: the HTTP transports and their sessions, per-call
approval of deletions, mirroring and `--exact`, `deps apply --live`, the
refusal of clones whose config names a program, the pinned delete, shared
clones, the workspace manifest and the new layouts. It added C9 and C10.
It was made with an AI coding assistant, and is not an independent audit.

This document is re-reviewed on every release that touches:

- Any file in `internal/git/`, `internal/github/`, `internal/engine/`.
- Any file in `.github/workflows/`.
- Any `.bestpractices.json` entry.
- Any new outbound-network dependency.

Otherwise it is re-reviewed annually.

If you have questions or believe a claim above is not adequately
supported by the linked evidence, please file a security advisory per
[SECURITY.md](../SECURITY.md).
