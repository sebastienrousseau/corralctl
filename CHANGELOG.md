# Changelog

All notable changes to this project are documented here.
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Fixed

- `make mutation` and `make mutation-refusals` hold each process to 3 GiB of
  memory. A mutant whose loop never ended could take all of a machine's.

## [0.0.68] - 2026-12-27

### Added

- `corralctl init [owner]` checks which forges have a credential, proposes a
  workspace, previews the owner's first sync, and prints how to connect an
  agent to it. Without `--yes` it creates and clones nothing.
- `corralctl migrate` moves the clones in a workspace to another layout. It
  contacts no forge, checks every move before the first, and needs `--yes`.
  Linked worktrees filed among the clones move with their clone, and those
  elsewhere keep working.
- `--layout by-owner` gives each user or organisation a directory with the
  default layout inside, such as `acme/Public/Go/tool`. `corralctl migrate
  --layout by-owner` moves existing clones there. Runs without `--layout`
  then follow it, and a profile with several owners starts with it.
- `--layout by-forge` files clones as `Collection/Language/Host/Path`, so
  repositories of one name on two forges stay apart. Layout templates gain
  `{{.Host}}`, `{{.Namespace}}` and `{{.Path}}`.
- `corralctl worktree create --isolation shared`, and `isolation` on the MCP
  tool `corral_create_worktree`, make a checkout with its own hooks,
  configuration, branches and stash. Linked worktrees remain the default.
- `--workspace-manifest` writes `CORRAL.md`, a list of the workspace's
  repositories for agents, and an `AGENTS.md` that points to it if there is
  none. Later runs keep the list current.
- `--full-clone` downloads every file of every commit, as happens today. It is
  here ahead of the change announced below.
- Each release publishes `eval-report.json`, which says how often symbol
  lookup and search found the right thing on a fixed set of questions, and
  `docs/performance.md` records what the common operations cost.

- `proofs/` holds Lean 4 proofs about the decisions that protect a user's work:
  what may be deleted, pulled, published or shown to an agent, and where a
  clone may go. Go tests replay what the proved models answer against the real
  functions. `proofs/README.md` says what this covers and what it does not.
- `corralctl mcp` supports MCP Tasks (protocol 2026-07-28, extension
  `io.modelcontextprotocol/tasks`). A client that declares it gets a task from
  `corral_clone_repo` and `corral_sync_repo` at once, to poll and to cancel,
  instead of waiting for git. Other clients see no change.

### Changed

- A run that would bring a second forge into a workspace with the default
  layout is refused before it clones anything, and names `corralctl migrate`.
  It used to fail one repository at a time as a target collision.
- A run that would bring a second owner into a workspace with the default
  layout is refused, and names `corralctl migrate --layout by-owner`. A
  workspace that already mixes owners keeps working. Pass
  `--layout '{{.Collection}}/{{.Bucket}}/{{.Name}}'` to mix them on purpose.
- `--help` is styled, with examples and flags grouped. Errors keep their plain
  text.
- The README leads with the cross-repository index and is under 300 lines. The
  detail moved to <https://docs.corrallib.com>.
- The security model was reviewed in full. It gains claims for `deps apply`
  and shared clones, and states their limits.
- `make mutation` and `make mutation-refusals` use two workers instead of
  four, to spare a developer's machine; four where `CI=true`. Set
  `MUTATION_WORKERS` to choose another number.

### Deprecated

- Downloading every file by default. A later release makes `--blobless` the
  default for new clones. Pass `--full-clone`, or set `"full-clone": true`
  under `"defaults"` in the configuration, to keep every file local.

### Fixed

- Cancelling a clone or a sync could wait for as long as the server stayed
  silent, and left a half-made clone that the next attempt refused to
  overwrite. git is now asked to stop, removes what it made, and is given five
  seconds. On Windows the partial clone still has to be removed by hand.
- `deps` called a date version, such as 20240101 to 20250101, a commit digest
  and so low risk. It is a major move. A group whose name also says "major" is
  no longer low risk because it says "minor".
- In a layout that starts with the owner, the index, `exec`, `doctor` and the
  workspace manifest took the owner for the visibility and the visibility for
  the language, so `exec --visibility` and `--language` matched nothing.
- `prune` and `corral_delete_repo` see uncommitted work in a clone's linked
  worktrees. They looked only at the main checkout, so a clone could be
  removed together with an agent's unsaved work in `.git/corral-worktrees`.
- `prune` refuses a clone that holds gitignored files, such as a `.env`, as
  its documentation said it did. It never looked for them.
- Both also find that work after the clone has been renamed or moved, which
  leaves Git's record of each worktree pointing at the old path, and count
  gitignored files in the worktrees inside the clone.
- `corral_delete_repo` cannot be sent to another directory by swapping a
  parent for a symbolic link after its checks. It works through a handle on
  the parent, opened before the first check.
- `--orphans` and `prune` no longer overlook a deleted repository in a nested
  group because another group has one of the same name.
- The MCP index finds repositories in nested groups under a host directory.
- The documentation names the sync sidecar where it is,
  `.git/corral-state.json`, and no longer says that symbol lookup uses
  Universal Ctags.
- The tests pass on a machine whose global Git configuration signs commits or
  sets a hooks path.

### Security

- The check that stops a program named in a clone's own git config could be
  got past. It read the file line by line, and git does not: a comment or a
  value ending in a backslash, a byte-order mark, or a second section header
  on one line hid the entry after it, so git would have run it. It now follows
  git's rules, and a test compares the two on generated configs. A plain
  `git clone` never copies that file, so an attacker needed another way to
  write it, such as an archive or a shared directory. Versions 0.0.61 to
  0.0.67 are affected, and earlier ones have no such check, so every version
  before 0.0.68 should be upgraded. See
  [GHSA-32mg-jg66-g5f7](https://github.com/sebastienrousseau/corralctl/security/advisories/GHSA-32mg-jg66-g5f7).
- `corralctl mcp` over HTTP refused every foreign `Host` header except one with a
  port and no name, when `--allowed-origins` listed a bare host. That one is
  refused too.

## [0.0.67] - 2026-12-20

### Fixed

- A linked Git worktree is no longer taken for a second clone. Workspace
  discovery counted a worktree kept next to its clone (`site-v0.0.2`,
  `.worktrees/site-topic`) as another clone of the same repository, so
  every repository with one was refused with "duplicate clone locations"
  and never synced: 94 of 95 errors in one nightly run. Discovery now
  skips a directory whose `.git` file names a worktree of another
  repository; a submodule still counts as a repository.
- Moving a clone into the layout no longer breaks its linked worktrees.
  Both the identity-matched relocation and the legacy-layout migration
  renamed the clone without telling its worktrees, whose `.git` files
  kept naming the old path. corralctl now runs `git worktree repair`
  after the move, and says how to finish by hand if that fails.
- Repairing directory case no longer breaks worktrees either. On a
  case-sensitive filesystem the layout renames `public` to `Public` and
  `rust` to `Rust`, which moves every clone and worktree beneath at once;
  each clone is now told where its worktrees went, and a worktree whose
  clone lives elsewhere repairs the clone's record of it.

### Security

- Raise the Go floor in `go.mod` and CI workflows from `1.26.10` to `1.26.12` to clear standard-library `net/http` advisories (`GO-2026-7049`, `GO-2026-7051`, and HTTP/2 writeChunk).
- Update container base image to `alpine:3.25` by digest, `github.com/modelcontextprotocol/go-sdk` to `v1.9.1`, `golang.org/x/sys` to `v0.51.0`, and `github/codeql-action/upload-sarif` to `v4.39.6`.

## [0.0.66] - 2026-12-09

### Fixed

- `corralctl sync --dry-run` no longer predicts a clean run it cannot
  have. It never contacted the destination and skipped the `--exact`
  stale-branch check, so against a Gitea instance it reported 0 errors
  where the real run then refused 11 repositories over visibility. A dry
  run now reads each destination repository without creating anything,
  refuses a stale branch under `--exact`, and reports the real run's
  visibility error word for word; it says "would create" or "would ...
  into the existing" otherwise.
- The MCP tool `corral_prune_worktrees` counts only linked worktrees in
  `total_checked`, as `corralctl worktree prune` does; it counted each
  repository's main checkout too.

## [0.0.65] - 2026-12-09

### Fixed

- `corralctl sync` no longer skips a repository whose `HEAD` names a
  branch the forge renamed away. Emptiness was decided from `HEAD` alone,
  so a clone that had followed a `master` to `main` rename upstream, with
  every other branch and tag in place, was reported as "empty repository
  (no commits yet)" and left out: its destination fell behind while the
  run, `--verify` included, exited 0. A repository is now empty only when
  `HEAD` does not resolve and it has no branch or tag.
- A cancelled `corralctl sync` no longer starts work on another
  repository. The dispatch loop could still hand a repository to an idle
  worker after cancellation, which then contacted the forge and counted
  an error.

### Added

- `make mutation-refusals` mutation-tests the code behind the `prune`,
  `corral_delete_repo` and `migrateLegacy` refusals and the git evidence
  they decide on. The tests it led to include the "never delete the
  workspace root" refusal under a symlinked workspace root.

## [0.0.64] - 2026-12-09

### Fixed

- The MCP tool `corral_prune_worktrees` no longer removes ordinary linked
  worktrees. Run without `temp_only`, it called `git worktree remove` on
  every linked worktree that still existed, so a clean checkout made with
  `git worktree add` was deleted along with its ignored files, though the
  tool is documented to prune stale or temporary worktrees only. It now
  touches only worktrees whose path is gone or that sit in a temporary
  location, as `corralctl worktree prune` always did.
- `corralctl worktree prune` reports only what it does. It listed every
  linked worktree as "would prune" or "Pruned", though it never touches one
  outside a temporary location; on a real workspace it claimed 39 of 39
  where 24 were removable. A removal git refuses (uncommitted changes,
  without `--force`) was also reported as "Pruned". Each refusal is now
  reported with git's reason, counted in `total_refused` in the JSON
  output, and makes the command exit non-zero. A missing worktree is
  counted as pruned only once `git worktree prune` succeeds, in both the
  CLI and the MCP tool.

### Changed

- `corralctl worktree prune --temp-only` now limits pruning to temporary
  locations, as documented and as the MCP tool's `temp_only` already did;
  a missing worktree elsewhere is left for a plain `prune`.

## [0.0.63] - 2026-12-08

### Fixed

- A corrupt search index no longer crashes corralctl. `OpenIndex` sized
  its path list from the file count in the cached index's header before
  counting the paths, so one flipped byte asked for tens of gigabytes
  and the process died with `fatal error: out of memory`. The count is
  now bounded by the path block it describes, the open fails as a wrong
  format, and the index is rebuilt.

### Changed

- No function is over a complexity ceiling any more. The last 99
  (cyclomatic over 10, cognitive over 15, over 60 lines or Halstead
  difficulty over 30) were split without changing behaviour: each was
  compared with its old version over real repositories or generated
  inputs, with no difference found. `scripts/complexity_baseline.tsv`
  is now empty, so any new offender fails `make complexity-check`.

## [0.0.62] - 2026-12-08

### Added

- `corralctl sync --check` checks each destination without pushing: that
  the token authenticates, and that git can reach the forge, with a
  read-only `ls-remote` of the URL a clone already records for it. The API
  answering does not show the second: the Gitea that advertised SSH port 22
  after its host moved to 2222 passed authentication and failed every
  push. A destination no clone has been mirrored to yet is reported as
  untested rather than passed. Exit status is non-zero when any check
  fails.
- `make mutation PKG=./internal/<pkg>` runs gremlins (pinned) over one
  package and lists the mutants no test kills. It is a by-hand check, not
  a CI gate. Its first run on `internal/mirror` found six untested
  boundaries, now tested: 87 of 91 viable mutants are killed, and the
  four that live cannot change behaviour.
- Release pull requests run the release workflow's dry run in CI
  (Release Snapshot): every archive, package, the multi-arch image and
  the cask are built, with nothing published or signed, so a packaging
  break fails the pull request rather than the tag.

### Fixed

- Java symbol search no longer reports calls as declarations. The Java
  scanner read every line with a parenthesis as a method, so a call in a
  method body (`return compute(x);`, `assertEquals(...)`) was indexed as
  a declaration of what it called, and a class that had closed went on
  owning the method bodies after it. Across the maintainer's workspace
  that was 7,922 of 12,084 Java symbols; none of the 4,162 that remain
  is new. A method is now recorded only when written directly in a type
  body. Methods of anonymous classes, which have no type name to look
  them up by, are no longer recorded either.
- Kotlin and Swift symbol search no longer reports local variables as
  declarations. A `val`, `var` or `let` inside a function body was
  indexed as a top-level constant, or credited to a type that had
  already closed (a local in a function after `struct S` became `S.y`).
  Only the file's top level and a type's own body are read for
  declarations now. On every Kotlin source on the maintainer's disk,
  3,749 symbols became 2,346; on the workspace's Swift, 2,609 became
  1,583. Kotlin extension functions are named for themselves and belong
  to the type they extend: `fun String.shout()` is `String.shout`, where
  it was indexed as a function called `String`.
- TypeScript and JavaScript symbol search no longer reports locals as
  declarations. Every `const`, `let`, `var` and nested `function`
  inside a function body was indexed as if declared at module level:
  React hooks, callbacks and helpers made up 179,079 of the 233,148
  symbols in the maintainer's workspace (9,436 files). A declaration is
  now recorded when it is exported or starts in the first column; brace
  depth does not decide, because it drifts on JavaScript the scanner
  cannot fully read, and none of the dropped lines is exported or
  unindented. A class that has closed no longer owns calls written
  after it, `namespace` and `module` blocks are recorded, and a class
  method called `type` is a method rather than a type alias.

## [0.0.61] - 2026-12-08

### Added

- `corralctl sync --exact` makes each destination a replica of the local
  clone: branches are forced as well as tags, every overwritten ref is
  reported as `old...new`, and the destination's default branch follows
  the local one. A clone with a branch behind its upstream is refused,
  since forcing it would rewind the destination.
- `corralctl sync --verify` lists every branch and tag on the destination
  after the push and fails the repository on any missing, different or
  extra ref. Together they cover what the maintainer's nightly Gitea
  mirror needed a separate script for (align, force, verify); its retry
  loop is left to the scheduler.
- Three fuzz targets, run in CI: remote identity (every spelling of one
  repository's remote names the same identity), the clone-config reader
  (nothing earlier in a file can hide a risky key) and push output parsing.
  The last found a whitespace-only ref name being reported as a forced
  update before `--exact` shipped.

### Fixed

- `corralctl sync` stops dialling a destination it cannot reach. A Gitea
  that kept advertising SSH port 22 after its host moved SSH to 2222 cost
  307 identical "Connection refused" errors over eleven minutes. After five
  consecutive connection failures to one destination the run now reports
  the cause once, with a hint to use `--protocol https` over SSH, and marks
  that destination's remaining repositories *not attempted*. Any successful
  push resets the count, and an error about one repository (the wrong
  visibility, say) does not count. The exit code is still non-zero.

### Security

- corralctl no longer runs a program named in a clone's own git config.
  A clean filter in `.git/config` ran on the ordinary `git status` that
  `status`, `prune`'s safety check and the MCP index run in every clone,
  and the four `-c` hardening flags could not stop it. corralctl now
  reads a clone's local and worktree config itself before running git
  there, and refuses when it names a filter driver, credential helper,
  `core.sshCommand`, diff or merge driver, `submodule.<name>.update`
  command or include. The refusal names the keys, never their values.
  Trust a clone from your global config with
  `git config --global --add corral.trustLocalConfig <path>`, or `*`
  for all. None of the 241 clones in the maintainer's workspace is
  refused. Signing and signature checks are also forced off, so a
  `gpg.program` a clone names never runs.

## [0.0.60] - 2026-12-08

### Fixed

- The docs site's logo and favicon display again. They moved to
  cloudcdn.pro in 0.0.59, but each page's own Content-Security-Policy
  still allowed images from the site only (`img-src 'self' data:`), so
  the browser blocked them. The policy now allows cloudcdn.pro and
  nothing else, and the build fails when a page loads an image its
  policy would block.
- The Homebrew cask publishes again, for real this time. The release
  job passed its GraphQL query with `-f query=` alongside `--input`,
  and `gh` drops `-f` fields when `--input` is given, so GitHub received
  no query and v0.0.59's cask job failed (the cask was published by
  hand). The query now goes in the JSON body, a re-run reuses the tap
  branch an earlier attempt created, and `make release-preflight` fails
  on the old pattern.

### Changed

- The docs Worker no longer takes the doc.corrallib.com route. The
  zone's redirect sends that host to docs.corrallib.com before any
  Worker runs, so the route was never reached.

### Security

- The release job, which signs artefacts and can write packages, no
  longer restores the shared Go build cache that another workflow
  could have written (zizmor cache-poisoning).
- The fuzzing workflow no longer leaves the checkout token in
  `.git/config` (zizmor artipacked).

## [0.0.59] - 2026-12-07

### Changed

- The documentation moves to docs.corrallib.com. doc.corrallib.com
  answers with a 301 to the same path there, so existing links keep
  working; docs.corrallib.com used to redirect the other way. The
  README, `server.json`, `glama.json`, `CITATION.cff`, `SUPPORT.md` and
  the generated manpages point at the new host.
- The docs site's logo, favicon and social card, and the README's logo,
  come from cloudcdn.pro. The card used to be a 160x160 image the pages
  declared as 1500x1000; it is now a real 1500x1000 card. The build
  fails if an image lands in the published tree again.

### Fixed

- The Homebrew cask publishes again. The tap's main branch requires
  verified signatures, and the release job pushed an unsigned commit
  and tried to merge before the tap's checks had run, so v0.0.58's tap
  pull request was refused. The job now writes the cask with GraphQL
  `createCommitOnBranch`, which GitHub signs, and waits for the tap's
  checks before it merges.

## [0.0.58] - 2026-12-06

### Fixed

- The required "Label PR" check reports again. GitHub now blocks
  `pull_request_target` on public repositories by default, so the
  labeler ended in `startup_failure` on every pull request since
  2026-12-03 and the check never ran; it runs on `pull_request`, and is
  skipped (which satisfies the check) for forks and Dependabot, whose
  tokens cannot write labels.
- The package reference on doc.corrallib.com keeps its heading order:
  `#` headings inside doc comments were published as `<h1>` under an
  `<h3>` package, which axe reports as heading-order; they are now one
  level below the heading they sit under.
- Every docs page logged a console error: the theme's `<meta>` policy
  carried `frame-ancestors`, which browsers ignore there. It is sent as
  a response header instead.
- The AUR publish step now passes `GH_TOKEN` to `scripts/publish_aur.sh`.
  Its `gh release download` ran anonymously and shared the runner IP's
  rate limit, so the v0.0.57 publish failed with HTTP 403 and needed a
  re-run.

### Changed

- Finder tags no longer clash with your own. A repository folder now gets
  at most one tag, without a colour, and only when it needs attention
  (`Needs Fix`, `In-Flight`, `Worktree`, `On Hold`, `Experiment`,
  `Dormant`, `New Repo`); a clean repository gets none. Finder has seven
  colours, and corralctl used all of them for repository state, so Blue
  or Green on a repository meant something other than on the rest of the
  disk. The `GitHub`, `Visibility:`, `Collection:`, `Ecosystem:`,
  `Owner:`, `Archived`, `Fork`, `Template`, `Mirror`, `Active` and
  `Pristine` tags repeated the folder path or the state tag, and filled
  Finder's tag list with about twenty names. The next sync or
  `corralctl doctor --refresh-tags` removes them and the colour labels
  earlier releases set; tags and colours you added yourself are kept.
  `engine.ApplyCandidateFinderTags` loses its `ecosystem` argument.
- doc.corrallib.com is served by Cloudflare Workers static assets
  (`docs-site/wrangler.jsonc`) instead of GitHub Pages. main deploys
  production, a pushed `feat/**` branch a workers.dev preview, and a
  pull request dry-runs both. A missing page now gets a `noindex` 404
  page with a 404 status, and every page gets HSTS, `nosniff`,
  `X-Frame-Options` and referrer and permissions policies. ssg moves to
  0.0.77, installed from its release archive against a SHA-256 pinned
  in `.github/ssg-sha256`.
- Dependencies move up (Dependabot #203 to #207): bubbletea 1.3.11,
  bubbles 1.0.1, lipgloss 1.1.1, the MCP go-sdk 1.9.0, and the
  github-actions group (pipelines b73a5af, cargo-binstall 1.29.0).
- `corralctl mcp` starts when its root does not exist. It used to exit
  before the handshake with `root "$HOME/Code" is not accessible`, so a
  client launched on a machine with no workspace yet (a registry's build
  check, a fresh laptop) saw a dead process. Now `initialize` and
  `tools/list` answer, and each tool call returns a tool error naming the
  missing directory and how to set it (`--root`, `--base-dir`, or
  `"base-dir"` in the config file's `"defaults"` block). Creating the
  directory is enough; no restart. A root that exists but is a file, or
  cannot be read, still stops the server at start-up, and nothing changes
  when the root exists.
- `ossf/scorecard-action` moves from v2.5.0 to v2.6.0. The hold in 0.0.56
  was for ossf/scorecard-action#1752, v2.6.0's image index referencing
  platform manifests that returned 404; the issue is closed and the
  index and both its manifests now resolve on ghcr.io.
- Workflow actions move up (Dependabot #202): cargo-binstall 1.28.0,
  codeql-action/upload-sarif 4.39.5, markdownlint-cli2-action 25.1.0,
  sbom-action/download-syft 0.24.4 and cosign-installer 4.1.4.
- The Glama score badge is the last badge in the README row, and
  `glama.json` names what the server does in its title and its tool
  count (eleven read-only, six more with `--enable-mutations`) in its
  description.

### Added

- `corralctl deps inventory <owner>` lists every open Dependabot pull
  request across the owner's repositories (forks and archived ones
  excluded unless asked), with its head branch, mergeable state and one
  CI verdict over its check runs and commit statuses. `corralctl deps
  plan <owner>` tiers each one: 1 fold as is, 2 fix first, 3 needs a
  person (a major or pre-1.0 minor jump), 4 close (superseded by a newer
  pull request, or a known-bad version with no fix). It names the bumps
  open in three or more repositories as fleet batches with a canary, and
  `--overrides` takes known-bad versions, such as config-kit 0.0.9
  superseded by 0.0.10. Both are read-only and print text or
  `--output json`. Every kept update's action folds it into the
  repository's `feat/v<next>` branch, as `~/Code/AGENTS.md` section 3
  requires; nothing merges a Dependabot pull request into `main`.
- `corralctl deps apply <owner>` applies the plan. Per repository with
  tier 1 updates it creates `feat/v<next>` from the default branch if
  needed (`<next>` is the newest `vX.Y.Z` tag plus 0.0.1, v0.0.999
  followed by v0.1.0), merges each tier 1 pull request's head into it
  through the GitHub merges API (a merge commit GitHub signs, carrying
  `Signed-off-by` from `--signoff "Name <email>"`), opens the release
  pull request if none is open, and closes each merged pull request with
  a comment linking it. Tier 4 pull requests are closed with their
  reason; tiers 2 and 3 are left for a person. It is a dry run that
  changes nothing unless `--live`, which requires `--signoff`. A failing
  repository is reported and skipped; three failures in a row stop the
  run. Release pull requests open as drafts, for the version and
  changelog to be prepared before review.
- A bump open in several repositories (a fleet) is folded into one canary
  repository first. Its siblings follow only once the checks on the
  canary's release pull request pass, read every 30 seconds for up to
  `--ci-timeout` (15 minutes by default); if they fail, stay unfinished,
  cannot be read, or the canary's own fold failed, the siblings are held
  and the run says why. A sibling's other updates and closes do not wait.
  The canary is a repository whose `feat/v<next>` the run creates when
  one exists: a fresh branch carries only the run's folds, where an
  existing one may hold unreleased work whose checks fail on their own.
- `deps apply` merges the release pull requests earlier runs opened once
  they are ready. Each one it opens is labelled `corral-deps`; at the
  start of a run it finds them with one search and merges one only when
  every commit is a Dependabot change, a `deps` fold merge, an update of
  the branch from its base, or the release preparation, a
  `chore(release):` commit is there, and its checks pass. A draft is
  marked ready for review first (GraphQL; REST cannot), and the merge
  uses the first method the repository allows of merge commit, squash
  and rebase, with `Signed-off-by` from `--signoff`. Anything else is
  left with the reason (`wait`); an unprepared release is never merged,
  so the default branch never gets an unversioned iteration. Tagging and
  publishing stay with the maintainer.
- `deps apply` keeps one release at a time. It skips, and names, a
  repository with another `feat/v*` release pull request already open,
  and one whose `feat/v<next>` was merged with its release preparation
  (a CHANGELOG heading for the version at the merge commit) but never
  tagged: its version files are checked and it is tagged first. Of the
  54 on this account, 4 had the changelog entry but a manifest still on
  the previous version, so the changelog alone does not make a release
  taggable. A `feat/v<next>` merged without
  its preparation never released the version, which stays the next one:
  the run folds into it again and opens a new draft release pull
  request. The dry run on this account found 54 merged, untagged
  release branches: 28 unprepared, 26 with a changelog entry.
- Release notes in the standard layout, written by the release workflow.
  A new `notes` job runs `scripts/release_notes.py` after the assets are
  published and applies its output with `gh release edit`: the
  hand-written Highlights from `.github/releases/vX.Y.Z.md`, What's
  Changed, New Contributors, Checksums of every asset, and the Full
  Changelog link. goreleaser's own layout had to be corrected by hand
  after every release. `release_preflight.py` now fails a release whose
  Highlights file is missing, holds other than 2 to 4 bullets, or
  contains an em dash, and treats `notes` as a publisher that must not
  be able to fail the release.

## [0.0.57] - 2026-11-26

### Fixed

- `TestMapFileReportsAnUnmappableTarget` now reaches `mmap` on every
  filesystem. btrfs reports an empty directory's size as 0, so the test
  took `mapFile`'s "index file is empty" branch and still passed, leaving
  the `mmap` error branch uncovered and `make claims-check` failing on
  btrfs. CI's ext4 reports 4096, which hid it. The directory now holds an
  entry and the test asserts the error comes from `mmap`.

## [0.0.56] - 2026-11-24

### Changed

- **Dependabot pull requests are no longer auto-merged.**
  `dependabot-automerge.yml` merged GitHub Actions and Docker updates
  straight into `main` (#191, #193, #194), bypassing the release branch
  that every other change goes through. Dependabot updates now land in
  `feat/v<next>` and ship with the release PR. OSPS-BR-01.03 and
  OSPS-BR-01.04 in `docs/osps-baseline-fillable.md` no longer cite it.
- `ossf/scorecard-action` is held at v2.5.0. The v2.6.0 image cannot be
  pulled from ghcr.io (its index references deleted manifests,
  ossf/scorecard-action#1752), which failed the required Scorecard
  Analysis check on every run.
- The Homebrew cask description is shortened to "Clone and organise Git
  repositories for AI coding agents to search". The full sentence was 204
  characters and ended in a full stop, which `brew audit --strict` in the
  tap's validation job rejects; the 0.0.54 and 0.0.55 cask pull requests
  both failed it. The Linux packages and the AUR keep the long form.

## [0.0.55] - 2026-11-23

### Changed

- The documentation site is built with ssg 0.0.76, the latest release, up
  from 0.0.56; `~/Code/AGENTS.md` §1.9 requires the latest. The docs
  workflow now fails when `.github/ssg-version` falls behind the latest
  release, so the pin cannot go stale unnoticed again.
- `golang.org/x/sys` 0.49.0 to 0.50.0 and `github.com/spf13/pflag` 1.0.10
  to 1.1.0 (Dependabot #192, #190).
- GitHub Actions pins moved forward in three grouped Dependabot updates
  (#191, #193, #194). These were auto-merged into `main` by
  `dependabot-automerge.yml` rather than through the release branch.
- The GitHub release title is set by goreleaser as `corralctl <version>`,
  not the bare tag.
- `docs/osps-baseline-fillable.md` (OSPS-BR-01.03) said one workflow uses
  `pull_request_target`; two do. The PR labeler is now covered: it checks
  out the base branch without persisting credentials.

### Fixed

- Three MCP test teardowns logged nothing when a server returned an error;
  they now log it. golangci-lint 2.15's errcheck flags the old form.

## [0.0.54] - 2026-10-26

### Security

- **`corral_adopt_repo` no longer sends a forge token to a host the MCP
  caller chose** (GHSA-qc3v-fj4r-j4j9, affects 0.0.44 to 0.0.53). With
  `--enable-mutations`, the tool resolved the operator's token for the named
  forge and sent it to whatever `forge_url` the caller passed, so an agent
  steered by planted instructions could collect it. A `forge_url` is now
  accepted only when the operator named that instance with the new
  `corralctl mcp --forge-url` flag; any other value is refused and audited
  before a token is read.

- **Dependabot no longer auto-merges Go module updates.** Patch and minor
  bumps of Go modules used to merge on green CI with no one reading them,
  so a compromised upstream release would have reached `main` on its own.
  Auto-merge now covers only GitHub Actions and Docker digest updates; every
  Go module update waits for a person.

- **Metrics labels come from fixed sets.** `mcp_requests_total` keyed its
  `endpoint` label on the raw decoded request path, and
  `mcp_tool_calls_total` its `tool` label on the name the client sent. Both
  are counted before authentication, so anyone who could reach the socket
  could add a series per request without bound, and a path holding `"` and
  a newline wrote forged lines into `/metrics`. The endpoint is now one of
  `/`, `/mcp`, `/sse`, `/metrics` or `other`, the method one of the five
  the transports answer or `OTHER`, the tool a registered name or
  `unknown`, and every label value is escaped.

- **`example.com` is no longer an allowed `Host`.** The HTTP transports
  accepted `Host: example.com` alongside loopback, a leftover from the
  default host of Go's `httptest.NewRequest`. It was reachable only by
  whoever controls that domain's DNS, but test behaviour should not ship.

- **A loopback `Origin` is no longer trusted by default, and responses
  carry `Vary: Origin`.** The HTTP transports let in, and echoed back in
  `Access-Control-Allow-Origin`, any `localhost` or loopback origin on any
  port, so any page served by a local dev server could drive the server,
  mutations included when they were enabled and no token was set. Only
  origins listed in `--allowed-origins` now pass. **Breaking:** a browser
  client connecting directly from a loopback page must be listed, for
  example `--allowed-origins http://localhost:6274`. Clients that are not
  browsers send no `Origin` and are unaffected.

- **`--allow-remote` requires a bearer token.** A routable `--host`,
  `--http` or `--metrics-addr` was allowed with `--allow-remote` alone, which
  published every repository under the root to anyone who could reach the
  port. It is now refused unless a token is set. **Breaking:** an operator
  who relied on a proxy's own authentication must also set
  `CORRAL_MCP_TOKEN` or `--token-file`.

- **A wrong bearer token is answered `401` with a challenge.** It was a
  `403` without `WWW-Authenticate`, which tells a client the token is
  valid but lacks permission. It now carries
  `WWW-Authenticate: Bearer realm="corral-mcp", error="invalid_token"`, as
  RFC 6750 asks.

- **The plain-HTTP limit is stated.** The server has no TLS listener. On a
  routable address it now warns on stderr that the token and every response
  cross the network unencrypted, and the README and security model say a
  TLS-terminating proxy is required.

- **git no longer follows an inherited `GIT_DIR`.** Run from a git hook or
  alias, corralctl inherited `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`
  and the other variables git exports there, and they outrank `-C`, so every
  git command, including the guards that check a clone for unpublished work
  before `prune` or a delete, inspected the repository the variable named.
  Every git child now starts without them.

- **git runs with `core.fsmonitor=false` and `protocol.file.allow=user`.**
  A clone whose config named an fsmonitor command ran it on every status, as
  a hook would. A user who set `protocol.file.allow=always`, or a git older
  than 2.30.6, 2.31.5 or 2.38.1, let a `--recurse-submodules` clone of an
  untrusted repository read a local path (CVE-2022-39253). Both are now
  overridden on every invocation, next to `core.hooksPath` and
  `protocol.ext.allow`.

- **`sync` no longer creates a public destination on a directory name.**
  Visibility was read from the path alone, so a repository made private
  upstream but still filed under `Public/`, or a clone corral never made,
  was created public on every destination. `corralctl clone` now records the
  visibility the source forge reports in each clone's state sidecar, on
  every pass including skipped pulls, and `sync` creates a destination
  public only when that record says public and the directory agrees.
  Anything else is private. Behaviour change: until `corralctl clone` has
  run once for an owner, its clones mirror as private, and an existing
  public destination is refused with a message that says how to clear it.
  `--dry-run` now names the visibility each destination would get.

- **`corral_sync_repo` makes the CLI's checks before it pulls.** The MCP
  tool ran `git pull --rebase --autostash` on whatever branch was checked
  out, so an agent could rebase a user's feature branch, and it took no lock,
  so it could race `corral_delete_repo` on the same clone. It now refuses,
  through the functions `corralctl clone` uses (in the new
  `internal/syncguard`), a clone with no origin or whose origin changed
  since the index was read, one with no commits, and one that is not on
  the branch `origin/HEAD` names (the server never calls a forge API, so a
  clone without `origin/HEAD` is refused rather than trusted). Every refusal is audited, and the pull holds the
  per-repository lock deletion takes.

### Added

- **A complexity gate with a shrinking baseline.** `make complexity-check`,
  part of `make check` and run in CI's Lint job, holds every function to
  cyclomatic 10, cognitive 15, Halstead difficulty 30 and 60 lines of code,
  and every file to 500 lines of code. The 282 existing offenders are
  recorded in `scripts/complexity_baseline.tsv`; a new or worse one fails,
  and so does an improvement the baseline has not recorded, so the backlog
  can only shrink. gocyclo v0.6.0 and gocognit v1.3.0 are pinned in the
  script.

- **Trace context from `_meta`.** A request that carries a W3C `traceparent`
  in its `_meta`, as protocol `2026-07-28` specifies (SEP-414), is recorded
  under that trace in `--trace-file`, on stdio as well as HTTP. Over HTTP a
  valid `_meta` value takes precedence over the `traceparent` header.

- **`--token-file`** reads the bearer token from a file, so it stays out of
  the process list.

- **`exec --timeout`** sets a deadline for each repository on its own,
  spelled like `doctor --timeout` (0, the default, means none). A command
  that overruns is killed together with the processes it started (its
  process group on Unix), reported as timed out and counted as failed,
  while the other repositories carry on.

- **`exec --output json|ndjson`**, in the same shapes as `sync`: one
  `{"results", "summary"}` document, or one record per repository as it
  finishes. Each record carries `repo`, `exit_code`, `duration_ms`,
  `stdout` and `stderr` (kept apart, each capped at 1 MiB like the text
  output), `timed_out` and `error`. `--dry-run` with a JSON format is
  refused rather than mixing text into the stream.

### Changed

- **`internal/search`'s per-file search is split into helpers.** `searchFile`
  was the worst offender in the package (cognitive 29, cyclomatic 19). It is
  now within every ceiling, with table tests that pin its results for every
  input shape it branches on. Search results are unchanged.

- **The build-from-source prerequisites name the real toolchain floor.**
  README and CONTRIBUTING said "Go 1.26+", which admits 1.26.0 to 1.26.9
  and 1.27.0 to 1.27.2. Those releases carry GO-2026-6809 in
  `crypto/x509`, reachable from the forge HTTPS client. The docs now point
  at the `go` directive in `go.mod` and exclude 1.27.0 to 1.27.2, and
  `docs/packaging.md` explains why a `toolchain` line cannot.

- **`make staticcheck` and `make vuln-check` run pinned tool versions.**
  They installed `staticcheck@latest` and `govulncheck@latest`, so a local
  `make check` and CI could run different scanners against the same tree.
  They now run staticcheck v0.8.2 and govulncheck v1.7.0 (the version CI
  pins), set by `STATICCHECK_VERSION` and `GOVULNCHECK_VERSION`.

- **The MCP server no longer advertises the `logging` capability.** It never
  sent a log message; the capability was the Go SDK's default. Logging is
  Deprecated in protocol `2026-07-28` (SEP-2577), and diagnostics stay on
  stderr. `initialize` and `server/discover` now list `prompts`, `resources`
  and `tools` only.
- **The MCP server no longer links the terminal UI.** Adoption moved from
  `internal/engine` to a new `internal/adopt` package and the forge token
  resolver to `internal/forge`, so `internal/mcp` no longer depends on
  `internal/engine`, `internal/tui` or the Bubble Tea stack. A test keeps
  that boundary.

- **Streamed runs no longer keep every result in memory.** The engine
  appended each result to a slice for every output format, although only
  `--output json` writes the aggregate. Text and NDJSON runs now keep the
  summary counts only.

- **The documented minimum git is 2.31.** The README and DEVELOPMENT.md said
  2.30, the security model and the Debian notes 2.20, and credentials reach
  git through `GIT_CONFIG_COUNT`, which git 2.31 introduced.

- **`exec` runs the command through `/bin/sh -c`, not `$SHELL -c`**
  (behaviour change). The same command line meant different things under
  fish or nushell, and a `$SHELL` that did not exist failed every
  repository. On Windows it runs through `cmd.exe /C` (or `%COMSPEC%`). To
  use another shell, name it in the command.

- **`exec` headers name the repository by its path under the base
  directory** (`--- [Public/Go/x] ---`) instead of its basename, so two
  clones that share a name in different collections can be told apart.

### Deprecated

- **`--token`** prints a warning: anything on the command line is visible
  to every user on the machine through `ps`. Use `--token-file` or
  `CORRAL_MCP_TOKEN`.

### Fixed

- **`corralctl sync` aligns a stale GitHub default branch too.** The
  0.0.53 fix for a destination whose default branch was deleted upstream
  covered only the Gitea family. A GitHub destination refuses the pruning
  push the same way, so it now reports its default branch and has it
  repointed through the API before the push. GitLab and Bitbucket are
  unchanged; see the usage guide for why.

- **Private HTTPS clones work on every forge, not only GitHub.** git was
  given only the GitHub token, scoped to `https://github.com/`, so a
  private repository on GitLab, Gitea, Forgejo, Codeberg, Bitbucket or a
  GitHub Enterprise Server was cloned anonymously and failed unless a git
  credential helper was configured. Clones and pulls now present the
  listing forge's token with that forge's username convention, scoped to
  its HTTPS origin and never sent over plain `http://`.

- **`sync` and `adopt` use the Enterprise Server's own token.**
  `corralctl sync --to github:<owner>@<url>` and `corralctl adopt --forge
  github --forge-url <url>` resolved the github.com credential
  (`GITHUB_TOKEN`, `GH_TOKEN` or `gh auth token`) for a GitHub Enterprise
  Server destination. The token is now resolved for that host
  (`GH_ENTERPRISE_TOKEN`, `GITHUB_ENTERPRISE_TOKEN`, then
  `gh auth token --hostname <host>`).

- **`--forge github --forge-url` lists from GitHub Enterprise Server.**
  The GitHub adapter dropped the forge URL, so
  `corralctl acme --forge github --forge-url https://ghe.corp` listed and
  cloned `github.com/acme`, a different owner on a different host. The
  listing now goes to the instance's `/api/v3` API with that host's token
  (`GH_ENTERPRISE_TOKEN`, `GITHUB_ENTERPRISE_TOKEN`, then
  `gh auth token --hostname`), a github.com address still means
  github.com, and an unusable URL is refused.

- **Forge listings stop retrying when cancelled and honour `Retry-After`.**
  The GitLab, Gitea-family and Bitbucket client slept through its backoff
  with `time.Sleep`, so Ctrl-C waited up to eight seconds per retry, and it
  answered HTTP 429 with a fixed backoff whatever the server asked for. The
  wait now ends with the context, and a 429 or 5xx that carries
  `Retry-After` (seconds or an HTTP date, capped at ten minutes) waits that
  long. A requested wait that would run past `--api-total-timeout` is
  reported as such instead of being started.

- **Quitting the progress view stops the run.** Pressing `q` or `ctrl+c`
  in the clone progress view closed the view and left the workers cloning
  with no output, then exited 0. In raw mode `ctrl+c` reaches the view as
  a key, not as SIGINT, so the signal handler never fired. Quitting the
  view now cancels the run's context, which interrupts in-flight git
  processes, and the run exits 130 as a cancelled run.

- **The MCP workspace watcher no longer exhausts file descriptors.** It
  watched every directory under `--root`, `node_modules` and `target` trees
  included, which on macOS held one descriptor per directory and per file: over
  10,000 on a real workspace. Under a 256-descriptor limit the workspace scan
  then could not open the root and `corral_search_code` answered "No match ...
  across 0 repositories". The watcher now watches only the layout directories
  and each clone's `.git` directory, stays within half the open-file limit,
  reports a failed or skipped watch on stderr, and registers in the background
  instead of before the stdio handshake. `--watch` stays on by default.
- **A workspace scan that runs out of file descriptors is an error.** It used
  to skip the directory it failed on, and with it every repository beneath,
  and return what was left as a complete index.
- **The watcher ignores events that cannot change the workspace index.**
  Every event dropped the whole index and, while symbol tools were in use,
  started a warm pass, including `git status` rewriting `.git/index`. Inside a
  `.git` directory only `config`, `HEAD` and the corral state file now count,
  permission-only changes are ignored, and a file in a clone's working tree
  never counts.
- **A warm pass started by the watcher is waited for on shutdown, and only
  one warm pass runs at a time.** The watcher started its pass as an untracked
  goroutine, so the HTTP server could release its memory-mapped search indexes
  while that pass was still reading one, and the watcher and the periodic
  warmer could scan the whole workspace at once. The watcher now waits for its
  pass before reporting itself stopped, and a pass requested while another runs
  returns at once.

- **Sync refuses to pull over work in progress or local commits.** An
  unattended `git pull --rebase --autostash` ran whatever state a clone was
  in: a revert staged with `--no-commit` was stashed, HEAD moved, and
  `REVERT_HEAD` was left pointing at the old base; commits only in the clone
  were rebased, and since signing is off for the pull, a signed commit came
  back unsigned. `corralctl` sync and `corral_sync_repo` now refuse, naming
  the reason, when a rebase, `git am`, merge, cherry-pick, revert or bisect is
  in progress, when the branch has commits its upstream lacks, or when it has
  no upstream. Push the local commits, or finish the operation, then sync.
  This is a behaviour change: those clones used to be rebased.

- **An interrupted delete is reported, and never mirrored.**
  `corral_delete_repo` renames a clone to `.corral-deleting-<name>-<hex>`
  before removing it, so a crash in between leaves that directory, `.git`
  included. `corralctl sync` took it for a repository and would have created
  and pushed a destination repository under that name, and `doctor` counted
  it as a healthy clone. The mirror walk now skips it, and `doctor` lists it
  under "Interrupted Deletions" (`staged_deletions` in JSON) and reports the
  workspace as needing attention. Neither removes it.

- **Mirror errors no longer print the git command line.** A failing
  `remote add` or `remote set-url` reported its full argv, URL included, in
  terminal output and `--output json` results. The message now names the
  subcommand and remote (`git remote add gitlab failed: ...`), as `git pull`
  errors already did.

- **A credential no longer replaces your own `GIT_CONFIG_*` settings.**
  Attaching the GitHub token or a mirror's push credential wrote
  `GIT_CONFIG_COUNT=1` and `GIT_CONFIG_KEY_0`, which overwrote config a user
  passes through the environment, such as a proxy or `http.sslCAInfo`.
  corralctl's entries are now numbered after the user's and the count raised
  to cover both.

- **`exec --visibility` reaches every collection.** It knew only `public`
  and `private`, so clones under `Forks/` and `Work/` could not be selected.
  It now accepts `all` and each top-level collection of the layout (`public`,
  `private`, `work`, `forks`), read from the same list the layout uses.

### Documentation

- **The documented minimum git is now 2.31,** in the README,
  `DEVELOPMENT.md`, the Debian package README and the security model, which
  disagreed (2.20 and 2.30). Credentials reach git through
  `GIT_CONFIG_COUNT`, which git reads from 2.31.0 on; an older git ignores
  it and runs the clone or push without the token.
- **Claims the code contradicted are corrected.** The MCP help, README, docs
  site and ADR-0007 said the HTTP transports have no authentication; they
  have an optional bearer token (`--token`, `CORRAL_MCP_TOKEN`), and the
  loopback guard still applies with one. The security model said corralctl
  never pushes; `sync` and `adopt` create repositories and push, within the
  bounds C6 and C7 state. The architecture document listed seven read and
  three write MCP tools (there are eleven and seven), Go as the only
  indexed language (there are ten extractors), and a dependency diagram
  that omitted most packages; it now carries the `go list` import table.
  The `mcp` help named five indexed languages, and `--enable-mutations` and
  the server's instructions to agents named two of the six write tools it
  unlocks.

- **What `sync` mirrors is stated plainly.** A destination mirrors the
  clone's own branches (`refs/heads`), not its origin: an upstream branch the
  clone holds only as `origin/<name>` is not pushed, and the pruning push
  deletes it from a destination that has it. The README, `corralctl sync
  --help`, the `internal/mirror` package comment and security-model claim C6
  now say so, and `TestPushMirrorCarriesOnlyLocalBranches` pins the
  behaviour. The push semantics are unchanged.

## [0.0.53] - 2026-10-26

### Security

- **Search and the symbol index no longer follow symlinks out of the
  workspace** (GHSA-7pgr-hvf8-xxfg, affects 0.0.29 to 0.0.52).
  `corral_search_code` and the symbol index opened every walked file with
  `os.Open`, so a symlink committed in any clone returned files from outside
  `--root` on the default read-only MCP server. Both now skip symlinks, and
  every repository file is read through the new `internal/safefs`, which
  refuses a symlink at any path component and checks that the file opened is
  the one checked.

- **The file resource no longer serves a refused file through a symlink**
  (GHSA-2mm5-xrpm-cv2p, affects 0.0.20 to 0.0.52). The content policy was
  checked on the requested name and the link's target was served, so
  `readme.md -> .env` returned the `.env` that a direct request is refused.
  The resource now reads through `internal/safefs`.

- **The `sync` origin guard sees through aliases** (GHSA-mmpx-r9vh-gjxv,
  affects 0.0.37 to 0.0.52). The guard compared the raw `origin` host with
  the destination, so an `insteadOf` rewrite, an `~/.ssh/config` alias or
  `ssh.github.com` let `sync` run `git push --prune` against a clone's own
  upstream. It now compares the destination with origin as written, as git
  rewrites it, as ssh resolves it, and with forge port-443 hosts folded to
  the forge.

### Fixed

- **`corralctl sync` no longer fails on a stale Gitea default branch.**
  When a Gitea, Forgejo or Codeberg destination's default branch had been
  deleted upstream, the pruning mirror push tried to delete it and the forge's
  pre-receive hook rejected the whole push, on every run. sync now pushes the
  local default branch first and makes it the destination's default, reporting
  `default branch <old> -> <new>`; a default that still exists locally is left
  alone.

- **CI builds with Go 1.26.10**, which fixes GO-2026-6809 (crypto/x509
  trusting compromised intermediate certificates) flagged by `govulncheck`.

## [0.0.52] - 2026-10-13

### Added

- **Workspace Exclusions in Health Audits.**
  Added the `--exclude` flag to `corralctl doctor` to skip large, vendor, or
  unmanaged repository trees by name, relative path, or glob pattern, avoiding
  excessive traversal overhead on massive codebases.

- **Per-Repository Inspection Deadline.**
  Added the `--timeout` flag to `corralctl doctor` (defaulting to 30 seconds per
  repository, configurable or disableable via 0) to ensure individual slow or
  unresponsive repositories fail closed safely without blocking bulk workspace audits.

## [0.0.51] - 2026-10-12

### Changed

- **Dependency and Toolchain Maintenance.**
  Bumped `golang.org/x/sys` from 0.48.0 to 0.49.0. Synchronized `SBOM.md` dependency
  manifests. Updated pinned GitHub Actions workflows across CI, release, and security pipelines.

## [0.0.50] - 2026-10-11

### Documentation

- **Documentation & Operational Manual Completeness.**
  Documented `corralctl doctor` options (`--refresh-tags`, `--prune-worktrees`,
  `--config`, `--output json`) across CLI reference tables, `README.md`, and
  `docs-site/content/usage.md`. Corrected multi-forge FAQ entries to reflect
  active support across GitHub, GitLab, Gitea, Forgejo, Codeberg, and Bitbucket.
  Fixed source directory build instructions in `installation.md`.

## [0.0.49] - 2026-10-11

### Fixed

- **Concurrency Race in Test Suites.**
  Synchronized concurrent test assertions in `cmd/doctor_tags_test.go` and
  prevented background symbol warming goroutine leakage in `internal/mcp/watcher_test.go`
  under randomized execution order (`-race -shuffle=on`).

## [0.0.48] - 2026-10-11

### Added

- **High-Signal Operational Lifecycle (HSOL) Finder & Workspace Taxonomy.**
  Replaces low-entropy uniform green tags with a high-contrast 7-color operational
  taxonomy (Red for errors/divergence, Green for in-flight/dirty work, Purple for
  active worktrees, Blue for clean pristine baselines, Yellow for archived, Orange
  for unadopted candidates, Grey for dormant).
- **macOS FinderInfo Dual-Write Engine.**
  Synchronizes `com.apple.FinderInfo` byte 9 color labels alongside
  `com.apple.metadata:_kMDItemUserTags` so folder icons and Finder column/list
  views immediately reflect exact dot colors across the filesystem.
- **Fast Local Git Inspection & Tag Refresh.**
  Introduces local git status detection (`IsDirty`, `HasUnpushed`, `HasWorktrees`,
  `IsDormant`) and the `--refresh-tags` flag in `corralctl doctor` to re-tag
  workspaces in place without requiring network fetches.

## [0.0.47] - 2026-10-11

### Refactored

- **Architecture Decomposition & Modularization.**
  Decomposed `internal/github`, `internal/mcp`, `internal/tui`, and `internal/search`
  to bring all source files strictly within the repository's 500 lines of code
  complexity ceiling while preserving 100% statement coverage.

## [0.0.46] - 2026-10-11

### Documentation

- **macOS Finder Color Labeling & Taxonomy Guide.**
  Documented the complete macOS Finder color taxonomy across `README.md` and the
  documentation site (`docs-site/content/usage.md`). Clarified exact trigger signals
  and operational meanings for all color labels: Green (`Active` for pushes within 7 days
  or non-default active branches), Orange (`New Repo` for unmanaged local candidates in adopt),
  Purple (`Experiment` for forks, templates, and mirrors), Red (`Needs Fix` for sync or pull
  failures), and Yellow (`On Hold` for archived repositories).
- **Searchable Metadata & Spotlight Integration.**
  Added comprehensive documentation for searchable text tags (`Ecosystem: <Lang>`,
  `Visibility: <Type>`, `Collection: <Root>`, `Owner: <User>`), Finder sidebar color
  filtering, and spotlight search queries.

## [0.0.45] - 2026-10-11

### Added

- **Adopt Command CLI Flags (`corralctl adopt`).**
  Added `--collection`, `--max-depth`, `--finder-tags`, and `--tag-only` flags
  to the `adopt` command for granular control over workspace hierarchy placement,
  filesystem search depth, and macOS Finder color tagging.
- **Finder Color Labeling & Tagging Engine.**
  Added automated Finder color tagging (`ApplyCandidateFinderTags`) for local
  repositories: untracked candidates without remotes or matching owner are labeled
  Orange (New Repo), and ecosystem languages are color-coded (Cyan for Go, Purple
  for Rust, Blue for Python/Shell, Yellow for JavaScript/TypeScript).

### Fixed

- **Adopt Remote Identity Resolution.**
  Enforced `git.CanonicalRemote` and `forge.MatchesOwner` across discovery and
  adoption candidates, eliminating substring-matching false positives.
- **Layout Path Traversal Containment.**
  Hardened `engine.ResolveLayoutPath` with rune-safe UTF-8 capitalization, basename
  sanitization, and strict `filepath.Rel` containment checks.
- **Git Argument Injection Protection.**
  Added `"--"` end-of-options delimiters and leading-hyphen input guards across
  `PushBranch`, `CreateWorktree`, `RemoveWorktree`, `CreateBranch`, and `SwitchBranch`.
- **MCP HTTP Host Header Validation.**
  Added `isAllowedHost` check in HTTP/SSE transports rejecting unauthorized Host
  headers to prevent DNS rebinding attacks.
- **Cross-Device Relocation Fallback.**
  Implemented recursive directory copy (`copyDirRecursive`) when cross-device
  filesystem moves return `EXDEV` during repository adoption.

### Stats

- 16 packages at 100.0% statement coverage, 100.0% doc coverage.
- All tests green under `-race -shuffle=on`.

## [0.0.44] — 2026-10-04

### Added

- **Repository Adoption & Discovery Engine (`corralctl adopt`).**
  Added `adopt` command and discovery engine to scan local filesystem trees for
  existing Git repositories and adopt them into the managed corralctl hierarchy
  by forge, owner, and ecosystem, with options for target path, `--dry-run`,
  and structured output.
- **Interactive TUI Adoption Wizard (`corralctl adopt --interactive`).**
  Introduced an interactive Bubble Tea terminal wizard for discovering
  unmanaged repositories, resolving forge assignments, previewing destination
  paths, and adopting repositories with live progress feedback.
- **MCP Discovery and Adoption Tools (`corral_discover_repos` & `corral_adopt_repos`).**
  Extended the Model Context Protocol surface to expose discovery and adoption
  capabilities directly to AI coding agents under mutation policy controls.
- **Discovery and Graph Performance Benchmarks.**
  Added comprehensive benchmark suites in `internal/discover` and
  `internal/graph` to track discovery throughput and graph traversal latency.

## [0.0.43] — 2026-10-04

### Added

- **Multi-Repository Branch Management (`corralctl branch`).**
  Added `branch` command suite with `list`, `create`, and `switch`/`checkout`
  subcommands to coordinate Git branching across multiple workspace repositories
  with filtering by `--repo`, `--language`, `--visibility`, and support for
  `--start-point`, `--dry-run`, and structured `--json` output.
- **MCP Workspace Doctor & Worktree Pruning Tools (`corral_doctor` & `corral_prune_worktrees`).**
  Expanded the Model Context Protocol surface to 10 read-only tools and 6 mutation
  tools with `corral_doctor` (read-only audit of workspace health, unpushed commits,
  dirty working trees, and linked worktrees) and `corral_prune_worktrees`
  (sandboxed mutation tool for policy-gated pruning of stale and ephemeral worktrees).
- **Interactive TUI Worktree View (`corralctl graph`).**
  Enhanced the Bubble Tea dependency graph explorer with a `'w'` key toggle to
  display linked Git worktrees alongside dependencies and reverse dependents for the
  selected repository.
- **Documentation Site Parity & Comprehensive Guides.**
  Updated the Corral documentation site (`docs-site/content/`) with complete usage,
  reference, and MCP guides covering `branch`, `doctor`, `worktree prune`,
  `.corral.json` rules, `--blobless`, `--trace-file`, and multi-language symbol extraction.

## [0.0.42] — 2026-10-04

### Added

- **Automatic Prune/Purge for Stale & Ephemeral Worktrees (`corralctl worktree prune` & `corralctl doctor --prune-worktrees`).**
  Added automated detection and pruning of linked worktrees whose filesystem paths
  no longer exist or reside in ephemeral scratchpad locations (`/tmp`, `/private/tmp`,
  `.git/corral-worktrees`), with `--dry-run`, `--force`, `--temp-only`, and integrated
  doctor health repair.
- **Universal Ctags Fallback for Polyglot Symbol Extraction.**
  Introduced extensible fallback parsing in `internal/symbols` supporting Universal Ctags
  JSON and classic tags formats with `SetFallbackExtractor` and `CtagsExtractor`,
  unlocking cross-repository symbol indexing for Ruby, PHP, C#, Lua, and all ctags languages.
- **Structured MCP Agentic Interaction Tracing (`--trace-file`).**
  Added structured JSONL interaction event tracing for the Model Context Protocol server.
  Captures duration, W3C trace context, RPC methods, tool invocations, and outcomes for
  agentic observability.
- **Custom Doctor Diagnostics Rules & Thresholds (`.corral.json`).**
  Enabled customizable workspace health rules via `.corral.json`, custom `--config`,
  or user configuration files. Audits workspace against disk budgets, max unpushed/dirty
  repositories, max active worktrees, required caches, and missing origin alerts.

## [0.0.41] — 2026-10-04

### Added

- **Workspace Health Diagnostics (`corralctl doctor`).** Added diagnostic health
  doctor checks verifying repository counts by forge and ecosystem, total disk
  size, linked worktrees, unpushed branches, dirty working trees, and cache
  integrity with structured text and JSON reports.
- **Dedicated Metrics Port for Stdio Mode (`--metrics-addr` / `--metrics-port`).**
  Enabled running a dedicated background Prometheus telemetry loopback listener
  on `/metrics` during stdio sessions with automatic clean shutdown.
- **Polyglot Symbol Extraction for JVM & Swift.** Added pure-Go tokenizers in
  `internal/symbols` for Java (`.java`), Kotlin (`.kt`, `.kts`), and Swift (`.swift`),
  extracting classes, interfaces, records, enums, functions, methods, and constants
  without CGO.
- **Zero-Allocation Method Peeking for Streamable HTTP.** Optimized JSON-RPC method
  inspection in `transports.go` and `jsonrpchttp.go` with fast pre-checking,
  eliminating payload unmarshaling on session routing.
- **Blobless Clone Support (`--blobless`).** Added `--blobless` CLI flag alias for
  `--clone-blobless` enabling partial clone filter (`blob:none`) across clone and sync.

## [0.0.40] — 2026-10-03

### Added

- **Fast Pure-Go Direct Git Ref Reading (Subprocess Elimination).** Added pure-Go
  resolution of HEAD commit SHA (`HeadCommit`) and emptiness checks (`directIsEmpty`)
  reading directly from `.git/HEAD`, loose refs, and `packed-refs` across normal
  repositories and linked worktrees, eliminating spawning `git` subprocesses on
  hot scanning paths while maintaining robust fallback.
- **W3C `traceparent` Context Propagation & Distributed Tracing.** Added support
  for W3C Trace Context (`00-{trace_id}-{parent_id}-{trace_flags}`) in MCP HTTP
  and SSE handlers. Request context is enriched via `diag.WithTrace` and
  propagates trace and span identifiers into structured JSON diagnostic logs.
- **Daemon Observability: Prometheus Metrics Endpoint (`/metrics`).** Added standard
  Prometheus text exposition format (v0.0.4) on `/metrics` endpoint across Streamable
  HTTP and SSE transports, exposing HTTP request counts, MCP tool invocations,
  active sessions, and cache invalidation telemetry with zero external dependencies.
- **Polyglot Symbol Extraction (C/C++ & Protobuf).** Added pure-Go tokenizers in
  `internal/symbols` for C/C++ (`.c`, `.h`, `.cpp`, `.hpp`, `.cc`, `.cxx`, `.hh`)
  and Protocol Buffers (`.proto`) without CGO, extracting functions, methods,
  structs, classes, enums, unions, macros, services, and RPCs.

## [0.0.39] — 2026-10-03

### Added

- **CLI Git Worktree Management (`corralctl worktree`).** Added `list`, `create`,
  and `remove` subcommands for managing git worktrees directly from the command
  line. Worktree deletion enforces workspace safety rules, refusing to remove
  worktrees with uncommitted, unstaged, or untracked changes unless `--force` is
  explicitly specified, and automatically prunes stale administrative metadata.
- **Interactive Terminal Dependency Graph Browser (`corralctl graph --interactive` / `-i`).**
  Integrated Bubble Tea and Lipgloss into `corralctl graph` for exploring
  workspace repository dependency topologies interactively. Features dual-pane
  navigation with keyboard shortcuts (`↑`/`↓`/`j`/`k`/`q`), displaying package
  names, languages, direct dependencies, dependents, topological build order,
  and cycles.
- **Structured JSON Logging for Daemon Mode (`--log-format text|json`).** Added
  `--log-format` persistent flag (and `CORRAL_LOG_FORMAT` environment variable)
  powering structured JSON diagnostic emission via `log/slog` on `corralctl mcp`
  and all CLI commands. Diagnostics remain strictly partitioned on stderr to
  preserve JSON-RPC stream integrity over stdio and prevent transport corruption.
- **Background Trigram Auto-Warming on File Change.** Connected the filesystem
  `fsnotify` watcher to trigger background trigram index warming upon file change
  events when queries are active, eliminating cold-start indexing latency for
  active MCP client sessions.

## [0.0.38] — 2026-10-03

### Added

- **Multi-line decorator and attribute symbol parsing.** Enhanced `internal/symbols`
  with delimiter depth tracking for Python decorators (`@decorator(...)`),
  TypeScript class/method decorators (`@Component({...})`), and Rust outer
  attributes (`#[derive(...)]`, `#[cfg(...)]`), preventing false-positive variable
  assignments within multiline argument blocks while maintaining zero AST overhead.
- **Mermaid and Graphviz dependency graph exports.** Added `--mermaid` and `--dot`
  export flags to `corralctl graph` (and `--output mermaid|dot`) for rendering
  workspace dependency graphs and single-repository dependency/dependent trees in
  standard visualization formats.
- **Fast CLI code search (`corralctl search`).** Added top-level `corralctl search`
  command for rapid cross-repository content searching across workspace clones,
  supporting regex patterns, case sensitivity, test file filters, path globs,
  language filters, repository targeting, hit bounds, and structured JSON output.
- **Three transports from one command line.** `corralctl mcp` still speaks
  stdio by default; `--transport streamable-http --host 127.0.0.1 --port 8000`
  serves Streamable HTTP at `/mcp`, and `--transport sse --port 8001` serves
  the legacy HTTP+SSE transport (protocol 2024-11-05) at `/sse`, for a host
  that still expects it. The loopback guard that covered `--http` covers
  `--host` too. See ADR 0007.
- **One Streamable HTTP endpoint, both current protocol revisions.** `/mcp`
  answers a `2026-07-28` client (stateless: `server/discover`, per-request
  `_meta`, mirrored headers) and a `2025-11-25` client (`initialize` and
  `Mcp-Session-Id`) alike, telling them apart by the `Mcp-Protocol-Version`
  header and, without one, by whether the request opens or names a session.
  An idle session is closed after an hour, and every session is ended when
  the listener stops. Verified with an external auditor at 100/100 in both
  revisions, and over SSE with the reference client.
- **An unknown tool is a result, not a transport failure.** A call to a tool
  the server does not have — a guessed name, or a write tool on a server
  started without `--enable-mutations` — now returns an `isError` tool result
  saying so, on every transport and revision. Under `2026-07-28` the SDK's
  protocol error would have carried HTTP 400, which a client's transport
  layer retries rather than reads.
- **Bearer token authentication on HTTP and SSE transports.** The MCP server
  supports `--token` (and `CORRAL_MCP_TOKEN`) to require a constant-time
  validated Bearer token in the `Authorization` header for HTTP and SSE
  connections.
- **Origin header validation and CORS protection.** Cross-origin browser requests
  are rejected by default unless the request originates from loopback
  (`localhost`, `127.0.0.0/8`, `::1`) or matches an explicit `--allowed-origins`
  whitelist, mitigating DNS rebinding and cross-site request forgery.
- **Isolated agent worktree lifecycle tools.** Registered under `--enable-mutations`,
  `corral_create_worktree` and `corral_release_worktree` allow coding agents to
  create and cleanly remove isolated worktrees constrained to
  `.git/corral-worktrees/<branch>` without mutating the primary working tree or
  risking path traversal. `corral_release_worktree` strictly refuses when uncommitted
  or untracked changes exist unless `force: true` is passed, and automatically
  prunes stale administrative worktree metadata.
- **Real-time workspace watcher via fsnotify.** The MCP server monitors
  workspace structural directories and repository roots in the background
  (enabled by default via `--watch=true`), debouncing filesystem events by
  50ms to automatically invalidate the cached repository index when branches,
  remotes, or worktrees change on disk without descending into loose git objects.
- **Cross-repo workspace dependency graph analysis.** Added `corral_graph_dependencies`
  tool to analyze inter-repository package dependencies across Go modules, Rust crates,
  Node/TypeScript packages, and Python projects in the workspace corral, computing
  directed dependency edges, topological build/test execution order, and circular
  dependency cycles.
- **Prometheus telemetry endpoint on HTTP and SSE transports.** The MCP server
  serves standard Prometheus metrics (v0.0.4) at `/metrics` tracking request rates,
  tool execution outcomes, active MCP sessions, workspace repository totals, and cache
  invalidations.
- **CLI dependency graph inspection (`corralctl graph`).** Added top-level
  `corralctl graph [--repo <name>] [--json]` command to inspect inter-repository
  package dependencies directly from the terminal with ASCII topological ordering,
  circular dependency detection, and JSON output formatting.
- **W3C distributed trace context propagation.** Added W3C `traceparent` context
  parsing, generation, and propagation across Streamable HTTP and SSE MCP requests
  with CORS header support, enabling distributed agent-to-server request tracing.

### Performance

- **Fast direct read of .git/HEAD for refs.** `internal/git` reads `.git/HEAD`
  directly to resolve the current branch and commit SHA, bypassing `git rev-parse`
  subprocess invocations in normal workflows with fallback for detached or packed
  references.
- **Pooled trigram candidate buffers.** `internal/search` pools trigram index
  intersection candidate buffers via `sync.Pool`, eliminating per-query slice
  allocations during multi-token code searches.
- **Zero-allocation HTTP body peeking in eraRouter.** `internal/mcp` pools request
  buffer readers via `sync.Pool` and caches the inspected JSON-RPC body within the
  request context, eliminating duplicate body read and slice allocation cycles during
  dual-revision Streamable HTTP routing.

### Security

- **Neutralize git hooks during automated operations.** Subprocess git invocations
  (`clone`, `pull`, `submodule update`, `mirror`) now explicitly pass
  `-c core.hooksPath=/dev/null` and `-c protocol.ext.allow=never` to disarm local
  hooks and external transport helpers, closing local code execution vectors
  when cloning untrusted repositories.

### Changed

- `--http HOST:PORT` is deprecated in favour of `--transport streamable-http`
  with `--host` and `--port`. It still works, prints a notice on stderr, and
  its address wins whole over the new flags' defaults.
- The JSON-RPC rewrite on the HTTP transport now reshapes only what the SDK
  refused at the JSON-RPC layer (an unknown method, a malformed envelope). A
  refusal of the HTTP request itself — an unsupported `Mcp-Protocol-Version`,
  a session the server does not know — keeps its status, since a client is
  meant to re-initialise on a 404 and would not on a 200.

- `glama.json`, the Glama directory manifest, so the corralctl listing there
  carries the same title, description, install commands and version as the
  registry's `server.json`. CI now fails when the two manifests disagree with
  `internal/version/version.go`.

## [0.0.37] — 2026-09-06

One binary, one base command. `corralctl` now carries both halves of the
workflow — cloning a forge into the organised tree, and mirroring that tree
back out — and every operation is a subcommand of it.

### Added

- **`corralctl sync`: mirror the organised tree to any forge corral can
  clone from.** GitHub, GitLab, Gitea, Forgejo, Codeberg and Bitbucket are
  all destinations, named as `--to <forge>[:<owner>][@<url>]` and
  repeatable. For every repository under the base directory, on every
  destination, it creates the repository when it is missing — with the
  visibility the local layout says — points a remote named after the forge
  at it, and pushes branches and tags to parity in a single round trip:

  ```text
  git push --prune --no-verify <forge> refs/heads/*:refs/heads/* +refs/tags/*:refs/tags/*
  ```

  Branches are never forced; a destination that has moved on is refused and
  reported. Tags follow the local namespace. Both properties are pinned by a
  test against a real bare repository.

  This is the standalone `corral-sync` tool folded in, and it inherits the
  things that tool had learned: the non-interactive git environment, the
  empty-repository skip, the refusal to reuse a same-named repository with
  the wrong visibility, and the `gitlab` and `gitea` remote names, so clones
  that tool already configured carry over unchanged. It also inherits its
  most recent fix, which the multi-forge support in 0.0.30 made necessary: a
  repository is **never pushed to the forge its `origin` lives on**. The
  tree can now hold a clone whose origin *is* a destination, and pushing it
  back would run `--prune` against its own upstream — with a single-branch
  clone, deleting every branch the local copy does not carry.

  Credentials are the environment variables `clone` already reads for each
  forge, and over HTTPS the same token authenticates the push, handed to git
  as an `http.<origin>/.extraheader` scoped to that forge and never written
  to `.git/config`. `--protocol ssh` uses your keys instead.

- **`corralctl clone`, the named form of what the bare command does.** The
  CLI grew from one verb into several and the one it started with was the
  only one without a name, which read as two tools sharing a binary. The
  bare form, `corralctl <owner>`, keeps working exactly as before.

- **Every forge adapter has a receiving side.** `internal/forge` gains a
  `Target` contract — who the credential belongs to, and ensure that a
  repository exists — implemented by all six adapters over the same REST
  client the listings use, plus a non-paginated `call` for creates. GitLab's
  create omits `namespace_id` for a personal namespace, because the id from
  `/user` is not the id of the namespace and sending it yields "namespace:
  is not valid"; a group is looked up by path. Each target also says how
  git should present the token over HTTPS, since each forge spells the
  username differently.

- **`internal/mirror`, the orchestration behind `sync`.** A walker that
  reads visibility from either spelling of `Public`/`Private`, treats
  `Forks` as private and never consults the repository's own name; a
  bounded worker pool; and results reported as they happen so `--output
  ndjson` streams. Every failure is a result rather than an abort, so one
  repository cannot stop the others, and the exit code is non-zero if any
  failed.

- **`git.EnsureRemote` and `git.PushMirror`**, the only two functions in
  the codebase that push. They deliberately bypass the helper that attaches
  the GitHub token to every git invocation: a push to another forge should
  carry exactly one credential, the one meant for it.

### Changed

- **The repository is now `sebastienrousseau/corralctl`, and so is the
  brand.** `corralctl` was already the binary, the Homebrew cask and the AUR
  package; the repository, the Go module, the container image and the MCP
  registry entry all said `corral`, and `corral` is taken on Homebrew. One
  name now, everywhere: the module is `github.com/sebastienrousseau/corralctl`,
  the image is `ghcr.io/sebastienrousseau/corralctl`, the registry entry is
  `io.github.sebastienrousseau/corralctl`, and installed documentation lives
  under `share/doc/corralctl`. GitHub redirects the old repository URL, and
  earlier module versions stay resolvable under the old path; the previous
  registry entry and image tags remain where they were. The `CORRAL_*`
  environment variables are unchanged, because renaming them would break
  every shell that exports one.
- The forge package's contract is now two things rather than "exactly one":
  list what an owner has, and hold a mirror of what the user has. Its
  package documentation says so.
- The statement-coverage claim in `.bestpractices.json` now names thirteen
  packages. `make claims-check` counts them.

## [0.0.36] — 2026-09-05

### Fixed

- **v0.0.35 published its artefacts and then failed, and I caused it.**
  Removing GitHub-only wording from `server.json` in 0.0.35 grew its
  description from 91 characters to 143. The MCP registry caps it at 100 and
  enforces that only at publish time, so the release rejected with

  ```text
  422 validation failed: expected length <= 100
  ```

  The rewrite was correct prose and passed every gate the project had. It was
  simply unpublishable, and the only thing that could say so was the registry
  itself, at the worst possible moment. The description is now 88 characters
  and says what the server is for rather than listing the forges.

- **A third publisher could still abort two unrelated ones.** The registry
  publish ran inside the release job, so its 422 skipped the AUR and Homebrew
  jobs — both carry `needs: release` — after the artefacts and their
  provenance were already out.

  This is the same fault as v0.0.33's Homebrew failure, in a different step,
  one release after the cask was moved out for exactly this reason. Moving
  one publisher out of the critical path fixed that publisher; it did not fix
  the shape. All three now run in their own jobs with `continue-on-error`, so
  no package host can cost a release its other channels.

### Added

- **goleak found a real leak on its first day.** Two HTTP tests in
  `internal/mcp` left goroutines behind: one cancelled the server's context
  and walked away without waiting for `ServeHTTP` to return, so on a slow
  runner `http.Server.Shutdown` was still draining after the last test in the
  package finished; both left `http.DefaultClient`'s keep-alive connection
  open, parking a `writeLoop` goroutine on a connection nothing would reuse
  because the server behind it had just stopped.

  It failed on CI and has never once failed locally — not under
  `GOMAXPROCS=1`, not under `-race`. That is the argument for the check
  rather than an objection to it: a leak that depends on timing is invisible
  on the machine that wrote it.

- **`make release-preflight`, which proves a release can publish before the
  tag exists.** Two releases in a row published their artefacts and then
  failed — the Homebrew tap refused a push in v0.0.33, the MCP registry
  rejected `server.json` in v0.0.35 — and the existing dry run could not have
  caught either, because a dry run *skips publishing* and publishing is where
  both failed.

  Both were discoverable beforehand. The length limit that broke v0.0.35 is
  written down in the schema `server.json` already points at, and the job
  layout that turned one publisher's failure into three is readable in the
  workflow. Nothing looked.

  The preflight validates `server.json` against its **own declared
  `$schema`**, in full, rather than against a copied list of limits — so a
  constraint nobody here anticipated is still caught. It checks every version
  reference agrees with the CHANGELOG. And it asserts that no publisher can
  take the release down with it: each of `registry`, `brew` and `aur` must be
  its own job, must declare `needs: release`, and must carry
  `continue-on-error`, while the release job itself must run no publish step.

  That last check is the one that matters most. The same fault occurred
  twice — v0.0.33 lost its provenance to the cask, and v0.0.35 lost its AUR
  and Homebrew packages to the registry, one release after the cask had been
  moved out for exactly that reason. Fixing a publisher is not the same as
  fixing the shape, and only the shape can be regression-tested.

  All three cases are in its regression set and confirmed to fail: the exact
  143-character description from v0.0.35, a publish step moved back into the
  release job, and a publisher losing `continue-on-error`.

  Its two Python dependencies are installed with `--require-hashes` from
  `scripts/requirements-preflight.txt`, which pins every version and every
  digest pip could choose on any platform. The first version of this step
  installed them unpinned, and Scorecard's Pinned-Dependencies check caught
  it on the pull request — a supply-chain hole in the very step whose job is
  to be trustworthy, found by a gate this project already had.

- **`server.json` is checked against the registry's field limits.** Nothing
  local knew the 100-character cap existed. `make manifest-check` now fails
  on a description over it, counted in runes rather than bytes because this
  project's prose uses en dashes freely enough for the two to diverge.
  Confirmed to fail on the exact 143-character description that broke
  v0.0.35.

## [0.0.35] — 2026-09-05

### Added

- **Goroutine-leak detection across every package that starts one.** Seven
  packages spawn goroutines — `internal/search`, `internal/mcp`,
  `internal/github`, `internal/symbols`, `internal/engine`, `internal/tui`
  and `cmd` — and nothing asserted they finished. A worker that missed one
  of its exit conditions would have left the suite green: `wg.Wait()` still
  returns for every worker that *did* finish, so the only symptom was a test
  binary holding more memory than it should.

  `go.uber.org/goleak` now runs after every package's tests. Confirmed by
  detaching a goroutine inside `SearchRepo` that never returns: the suite
  still passed, and goleak failed the package naming `walk.go:144` as the
  leak site. A second shape — a worker ignoring `hitsCap` and the context —
  was caught too, by timeout rather than by report, which is the less useful
  failure of the two but still a failure.

  `internal/mcp` and `cmd` use `goleak.Find` after their existing `TestMain`
  cleanup rather than `VerifyTestMain`, which exits the process itself, and
  only on an otherwise-passing run so a genuine failure is not buried under
  leak output from a test that returned early.

- **The `nilerr` linter**, which finds code returning a nil error when an
  error is not nil. It reported five places, and all five turned out to be
  deliberate — a walk callback skipping an unreadable entry, "not a
  repository" being read as "no state", and a cancelled MCP scan reported in
  the tool result rather than as a transport error, because returning a Go
  error there would throw away the partial count the agent can still use.

  None of them was a defect, and that is the reason to enable it: each now
  carries a written justification at the point of the return instead of
  relying on the reader working out that the nil was on purpose. A sixth
  case, in `scripts/`, needed no suppression — those files are
  `//go:build ignore` and are not linted.

### Fixed

- **The coverage gate could not see a three-statement regression.** It read
  the total off `go tool cover -func`, which rounds to one decimal — so 4874
  of 4875 statements printed as `100.0%` and agreed with a claim of 100%.
  `-func` also attributes blocks to named functions, so a statement inside a
  `var f = func(){…}` literal was absent from the report altogether.

  Between the two, the `internal/search` branch that only ran on some
  scheduler interleavings sat uncovered under `-race` while this gate
  reported agreement.

  Coverage is now counted from the profile directly, unrounded, and a claim
  of exactly 100% requires every statement — the failure names the blocks
  rather than only reporting that a number moved. Verified against a
  deliberately uncovered statement: `go tool cover` still says `100.0%`
  while the gate fails with `99.9795%` and the block's position.

  The profile is merged by taking each block's highest count before
  counting, because a `./...` profile reports a file once per test binary
  that compiled it. Summing the lines instead undercounts and produces a
  plausible-looking wrong answer — which it did, twice, while this was being
  written.

- **One branch in `SearchRepo` was covered or not depending on the
  scheduler.** Each search worker stops once its own slice reaches
  `MaxHits`, so the *aggregate* can exceed the cap only when several workers
  contribute before any of them trips it. Whether that happened was a matter
  of timing: under `-race` the scheduler serialises enough that one worker
  usually reaches the cap first, and the aggregate truncation after the wait
  never ran.

  So the same suite measured 100% without `-race` and 99.94% with it —
  which is what Codecov had been reporting all along, correctly, the moment
  uploads started working. `scripts/claims_check.go` could not see the
  difference: `go tool cover` rounds to one decimal, and 4874 of 4875
  statements still prints as `100.0%`.

  The comment in `claims_check.go` had guessed at this exactly — "a
  worker-pool branch in internal/search that does not always execute under
  contention" — and recorded that it could not be reproduced in thirty-seven
  attempts. It is now pinned by a test whose shape removes the timing from
  the question: eight files of three matches each against a cap of ten, so
  whether the work spreads across four workers or lands on one, the
  aggregate is twenty-four or twelve and both exceed ten. There is no
  interleaving that leaves it at or below the cap.

  Confirmed to fail — 24 hits against a cap of 10 — with the branch removed,
  and `-race` coverage of `internal/search` is now identical across six
  consecutive runs.

  One statement remains uncovered under `-race`, and deliberately so:
  `runSelectorProgram` is excluded by a `!race` build tag because starting a
  real Bubble Tea program trips a data race inside cancelreader, which
  closes an `os.File` while its own goroutine is still reading it. That is a
  dependency's race, not corral's, and it is documented where it is
  excluded.

- **Six documents still described corral as GitHub-only**, three releases
  after cloning worked against six forges. 0.0.32 corrected the README and
  the documentation site; these were missed because nothing links them to
  the README:

  - `server.json`, which is the description the **MCP registry publishes** —
    so the stale wording was the one agents and users read in the listing;
  - `docs-site/ssg.toml`, the site description in every page's `<meta>`;
  - `CONTRIBUTING.md`, `docs/security-model.md` and `docs/packaging.md`;
  - README.md's "When not to use Corral", which still listed five forges and
    said `corralctl <owner>` "only knows those five" — Bitbucket landed in
    0.0.33 and this paragraph was not part of that change;
  - README.md's Architecture section and its flow diagram, which described
    fetching "concurrently from GitHub" through a "GitHub API" node;
  - `corralctl mcp --help`, which promised "the GitHub API is not contacted"
    where it meant no forge API at all;
  - `.bestpractices.json`, which quoted the README's *old* opening sentence
    verbatim as evidence for an OpenSSF criterion. The README had changed
    underneath it, so a public submission was citing a sentence that no
    longer existed anywhere.

  The GitHub repository description and topics were stale in the same way
  and have been updated too, along with the homepage field, which was
  `http://` while `docs/osps-baseline-fillable.md` publicly claims "both
  official channels are HTTPS-only".

- **"…and serve them to AI agents over MCP" described a mechanism, not a
  reason.** It named a protocol and left the reader to work out what they
  would get from it, which is the wrong trade in the one sentence someone
  reads before deciding whether to try the tool.

  The README already had the answer — "your *local mirror* … queryable
  without a round-trip" — so the descriptions now say it: your AI coding
  agent can search across every clone at once, rather than only the project
  it has open, straight from disk. Changed in the three packaging
  descriptions, the documentation site's description and its homepage
  feature card. `docs/ARCHITECTURE.md` keeps the mechanism wording, which is
  the right register for a document explaining how it works.

  The first attempt at this ended "offline, without touching a forge API",
  which contradicted the first half of its own sentence: cloning from six
  forges is exactly a network operation against a forge API. Only the
  *search* is local — `internal/search` reads the clones on disk and the
  read-only MCP server makes no network calls — so that is what the sentence
  claims now. "Offline" as a blanket adjective for a tool whose main job is
  cloning was simply false.

  The feature card also still said "never contacts the GitHub API", which
  had been true of one forge out of six since 0.0.30.
- **The coverage badge had never shown a number.** `.github/workflows/ci.yml`
  delegates testing to a reusable workflow that uploads to Codecov, and that
  workflow *declares* `CODECOV_TOKEN` in its `workflow_call` contract. A
  declared secret is not inherited — the caller has to hand it over — and
  this one handed over nothing.

  The upload step therefore received an empty token, fell back to a tokenless
  upload, and **reported success**. Every CI run showed a green "Upload
  coverage" tick while Codecov received nothing and the badge read "unknown".
  The token itself was configured correctly all along; only the passing of it
  was missing.

  It is passed explicitly rather than with `secrets: inherit`, which would
  also hand `AUR_KEY`, `HOMEBREW_TAP_TOKEN` and `SCORECARD_TOKEN` to a
  workflow in another repository that asks for none of them.

  This is the third time in this release cycle that a step reported success
  without doing its job — after the AUR package and the MCP registry entry.
  The shape is always the same: an absent optional credential treated as
  "nothing to do" rather than as an error.

## [0.0.34] — 2026-09-05

### Added

- **Install snippets are now checked against the released version.** Every
  install path in this project is deliberately version-less — `@latest`,
  `brew install`, `make install` — or interpolates `${VERSION}` from the one
  line `checkVersionedProse` already guards. Nothing enforced that, so a
  hard-coded version could be added to README.md, `docs/`, `pkg/` or
  `examples/` and would then go stale invisibly: the command still runs and
  still succeeds, it just installs the wrong release, and the checksum
  matches the wrong release too. That is worse than a failure, and it is
  what `pkg/VERIFY.md` did at 0.0.29 for two releases before anyone noticed.

  `make manifest-check` now fails on a release-download URL or a
  version-pinned `go install` that names anything other than the newest
  release. CHANGELOG.md is exempt, because every version it names is
  history. Confirmed to fail on a stale pin in both README.md and `docs/`,
  and to stay quiet on a current one.

### Fixed

- **A Homebrew tap permission error cost v0.0.33 its provenance.** The
  cask was committed straight to the tap from inside the release job, and
  the tap protects `main` with `enforce_admins` — so no token can push to
  it, and goreleaser got `409 Changes must be made through a pull
  request`. Because that ran inside goreleaser, the failure aborted
  everything after it: v0.0.33's binaries, SBOMs, checksums and cosign
  bundle were published, but its SLSA provenance
  (`checksums.txt.intoto.jsonl`) was not, the MCP registry stayed on
  0.0.32, and the AUR job never ran at all.

  The AUR publish was already built so that an unreachable package host
  could not cost a release its artefacts, signatures or attestations —
  and the same commit that wrote that reasoning down put Homebrew in the
  one place where it could. The cask now follows the AUR exactly:
  generated by goreleaser under `skip_upload`, published afterwards by a
  job that cannot fail the release.

  That job opens a pull request and merges it immediately. A pull request
  because the protection admits nothing else; merged immediately because
  the tap requires no review and runs no status checks, which is what
  stops seven of them accumulating as they did through v0.0.32. It also
  reads the tap back afterwards and fails if the published cask does not
  name the version just released — reporting success without publishing
  is how both this and the AUR package went stale before.

- **`scripts/publish_aur.sh` described itself incorrectly.** Its header
  said the PKGBUILD "is generated by goreleaser… this fetches that
  generated file from the published release". It never did; the heredoc
  below it has always written the file from checksums the script computes
  itself.

## [0.0.33] — 2026-09-05

### Added

- **Bitbucket Cloud** is the sixth forge corral can clone from:
  `--forge bitbucket`, or `--forge-url https://bitbucket.org`.

  Three things about Bitbucket differ from every other forge here, and
  each was found against the live API rather than reasoned about:

  - It paginates on an absolute `next` URL, so **a short page is not the
    last page** — a filtered listing can be short and still have more.
  - It names its page size `pagelen` and *silently ignores* `per_page`,
    falling back to ten. Not an error, and invisible in the output: just
    ten times the requests.
  - Its API lives on `api.bitbucket.org` while everything a user sees
    lives on `bitbucket.org`, so `--forge-url https://bitbucket.org` —
    a perfectly reasonable input — 404s on every request unless the host
    is rewritten.

  Also: `name` is a display name ("Atlassian Event") and `slug` is the URL
  name ("atlassian-event"), so the slug is what a directory is called;
  a fork is signalled by the presence of a `parent` rather than a boolean;
  and a Mercurial repository, which an old workspace can still list, is
  skipped because it has no git clone URL.

  `prune`, orphan detection and `--protocol ssh` all followed without
  change, which is what the forge abstraction was for. Verified live
  against a real workspace.

  Credentials come from `BITBUCKET_TOKEN`, or `CORRAL_BITBUCKET_TOKEN`
  where both are set.

  **sourcehut is not included.** Its API requires authentication even to
  list public repositories, so there is no anonymous path and no way to
  verify an implementation against the live service without an account.

- **The AUR and Homebrew taps publish again.** Both had silently stopped:
  the Homebrew cask served v0.0.25 while the project shipped v0.0.32,
  because the automation opened a pull request on every release and
  nobody merged them — seven had accumulated. goreleaser has no
  auto-merge option (established by reading the schema, after nearly
  committing a comment claiming otherwise), so the cask is now committed
  directly to the tap: the file is generated, carries `DO NOT EDIT`, and
  its checksums come from the release the same job just signed.

  The AUR package sat at 0.0.13, last touched in July. `skip_upload` was
  set deliberately and for a good reason — aur.archlinux.org being
  unreachable must not cost a release its artefacts, signatures or
  attestations — but the plan it left behind was "generated in dist for
  manual publishing", and manual publishing happened once. **A step
  nobody is scheduled to run is a step that does not happen.** It is now
  a separate job running after the release with `continue-on-error`, so
  the original guarantee holds and the attempt is automatic. A missing
  `AUR_KEY` fails loudly rather than reporting success without
  publishing, which is how both this and the MCP registry entry went
  stale before.

- **`golangci-lint` runs in CI.** It had been in the `Makefile` since the
  beginning and in no workflow. The reusable `go-ci` workflow runs
  `go vet` and `staticcheck` — two of the four linters `.golangci.yml`
  enables — so **`errcheck` and `gosec` were enforced nowhere**, only on
  whichever machine last ran `make lint`. That is a habit, not a gate,
  and habits do not fail pull requests. Pinned at v2.13.2, verified clean
  at both the installed 2.12.2 and the pinned version before being wired
  in.

- **`make contrast`**, which asserts the documentation theme's colour
  pairs at WCAG AAA. `styles.css` had stated since it was written that
  "every pair the theme actually renders is asserted at WCAG AAA by
  `scripts/contrast.py`" — and that script did not exist. The claim was
  load-bearing in the way a claim should not be: it is the reason someone
  would feel safe changing a colour, and nothing behind it would have
  caught them. It checks all three token blocks independently, including
  the `prefers-color-scheme` block that serves readers who have
  expressed no preference, which is the one a recolour forgets. All 45
  pairs pass.

### Fixed

- **The Go Report Card badge had been dead for some time.** The service
  was sunset after ten years; its shields.io endpoint answers
  `404: badge not found`, so the README advertised a code-quality signal
  that no longer existed and nothing noticed, because nothing checked.
  The badge now names golangci-lint, which is the successor Go Report
  Card's own farewell points to, and `make claims-check` fails on any
  link to goreportcard.com so a dead badge cannot return by copy-paste
  from an older README.

- **The documentation site wore the theme's identity rather than its
  own.** Three faults, each shipping for months:

  - The masthead mark was Lucid's placeholder — a rounded square with an
    `L` in it — inlined under a comment explaining that inlining saves a
    request. It does, and it also meant doc.corrallib.com carried another
    project's initial beside the word "Corral".
  - **Both `favicon.ico` files were zero bytes.** `build-docs.sh`
    checked them with `-f`, so a file that existed and contained nothing
    passed a gate written specifically to catch missing assets — while
    the CNAME check two lines below already used `-s` for exactly this
    reason. An empty asset is as broken as a missing one and harder to
    notice, because the browser simply falls back to a blank page icon.
  - The palette was the theme's default blue, beside a coral logo.

  The icon is now generated from the logo's own gradient at 16, 32, 48
  and 64 px, with the small sizes thickened and deepened so the branch
  detail does not wash out to pink in a browser tab, and the palette is
  the logo's coral (`#F87171` → `#F56B5E` → `#9F1239`).

- **A failed `corral_sync_repo` or `corral_clone_repo` returned a wall of
  git internals.** The message put the entire invocation into the error —
  eight internal `-c` flags and an absolute path — ahead of what actually
  went wrong, and the MCP layer then prefixed it a second time:

  ```text
  git pull failed: git -c merge.verifySignatures=false -c rebase.verify…
  ```

  That is noise in a terminal and worse in a tool result, where it
  reaches a model's context in place of the git error. It now names the
  operation and the repository:

  ```text
  git pull failed in alpha: exit status 1: remote: Repository not found.
  ```

- **`make claims-check` could fail at random.** A single low coverage
  reading was observed for `internal/search` and could not be reproduced
  in thirty-seven attempts; the likeliest cause is a worker-pool branch
  that does not always execute under contention. The root cause is not
  claimed to be fixed — but a gate that fails at random is worse than the
  drift it guards against, because people learn to re-run it and then
  re-run it on the day it was right. A disagreement now has to survive a
  second independent measurement, following the same reasoning as
  `scripts/fuzz.sh`.

## [0.0.32] — 2026-09-04

### Fixed

- **The OpenSSF Best Practices submission understated the project.** Five
  entries in `.bestpractices.json` made present-tense claims pinned to
  v0.0.11 — "Statement coverage is 90.2% overall as of v0.0.11", naming
  six packages. Twenty releases later the real figure is 100.0% across
  twelve. Wrong in a public place, and wrong in the direction that makes
  the project look worse than it is.

  The "since v0.0.x" claims elsewhere in that file are untouched: those
  describe when a practice started and stay true.

- **Case-insensitive search reported the wrong column on multi-byte
  text.** It lowercased the line and searched that, then reported the
  offset it found — but lowercasing can change a string's byte length, so
  the offset indexed a string the caller never sees. On a line beginning
  with three `İ` the reported column was 4 where the match was at 7.

  The literal is now compiled to a quoted case-insensitive expression, so
  the search runs against the original line. That also removed a
  per-line allocation that scaled with the line: **4864 B/op on a 4 KB
  line, against 16 B/op now**, and constant regardless of length. No
  timing claim is made — the machine was too noisy for one to mean
  anything; the allocation figures are deterministic.

- **Two version references had gone stale.** `pkg/VERIFY.md` opened with
  `VERSION=0.0.29` and every command below interpolates it, so a packager
  following the page would download the wrong release and get a passing
  checksum for it — worse than a failure. The documentation site's
  version badge sat at v0.0.28, three releases behind. Neither is
  reachable from `server.json` or the `Dockerfile`, so the existing
  version check did not see them; it does now.

- **Prose still described corral as GitHub-only** in the README tagline
  and across the documentation site, two releases after cloning worked
  against five forges.

### Added

- **`make claims-check`**, so the measurable things the project says about
  itself cannot drift from the code. It runs the coverage measurement and
  compares, and fails when:

  - a stated coverage percentage disagrees with the suite;
  - a stated package count disagrees with the packages measured — a claim
    of "100% across all 9 packages" stays true about the percentage while
    silently omitting three packages added since;
  - a package the project publishes performance figures for has no
    benchmark;
  - a program under `examples/` is referenced from no document, and so
    would rot unnoticed because it still compiles.

  Each of the four was confirmed to fail before being wired in.

- **Benchmarks for `internal/search` and `internal/symbols`**, and a
  `make bench` target. Those two packages carry the 6.9s-to-1.3s figure
  and had no benchmark behind it, so a change making extraction three
  times slower would have passed every gate. CI already smoke-ran
  benchmarks; local development had no equivalent. Adding them
  immediately surfaced the allocation defect above.

## [0.0.31] — 2026-09-04

### Fixed

- **Every existing non-GitHub clone failed to sync.** v0.0.30 could clone
  from Codeberg, GitLab, Gitea and Forgejo, and then refused to touch
  what it had cloned: the second run reported
  `origin collision: target has codeberg.org/forgejo/meta, expected
  github.com/forgejo/meta`.

  The identity a listed repository was compared by was built as
  `"github.com/" + FullName`. That only ever agreed with a real remote
  because GitHub's clone URLs happen to take exactly that shape; on any
  other forge it disagreed with every clone, and the origin-collision
  guard reads a disagreement as a collision. Cloning worked. Nothing
  after it did.

  The identity now comes from the clone URL the forge returned, through
  the same function the local side goes through, so the two are
  comparable by construction. Genuine collisions are still caught, and
  now name the right hosts.

  This also fixed a latent version of the same fault in orphan detection,
  where the identity check had been silently degrading to a weaker
  name-matching fallback beside it.

- **`--protocol ssh` could clone from the wrong host.** When a forge
  returns no `ssh_url` — which a Gitea or Forgejo instance with SSH
  disabled does — the URL fell back to
  `git@github.com:<owner>/<name>.git`. The consequence is not a failure
  but something worse: cloning a *different* repository, from a host the
  user never named, that happens to share an owner and name. The SSH
  form is now derived from the HTTPS URL, so the fallback stays on the
  instance the repository actually came from.

- **`topic:` and `language:` were misdiagnosed on other forges.** They are
  GitHub search queries; passed to a forge that lists by owner they were
  read as an owner name, and the 404 that followed said "check the owner
  name" — sending somebody to look for a typo that was not there. They
  are now rejected up front, naming the forge and what to do instead.

- **Test fixtures were disabling the origin check.** Several created a
  bare `.git` directory with no config and a placeholder clone URL, which
  made the identity empty and the guard a no-op — so tests asserting
  "dry run pull" were asserting it without the check having run. The
  fixtures now carry real remotes, which is what surfaced the bug above.

## [0.0.30] — 2026-09-04

### Fixed

- **User-facing text still said GitHub.** `Fetching repositories from
  GitHub...` printed on every run, including `--forge codeberg` — and it
  is the only confirmation a user gets that the flag took effect, so
  naming the wrong service is worse than saying nothing. It now names the
  forge, and the instance too when one was given, since for a self-hosted
  deployment the instance matters more than the software. `--orphans` and
  the retry and timeout flags described themselves as GitHub-only as
  well.

  Per-profile `forge` already worked — `"settings": {"forge": "codeberg"}`
  — but was undocumented and unverified. It is now both, so one config can
  cover owners across several services.

- **`prune` and orphan detection now follow `--forge`.** v0.0.29 made
  cloning work against five hosting services and left the reciprocal
  operation behind: `--forge` was accepted on `prune` and then ignored.

  Three things were wrong, and they cancelled out. `prune` called the
  GitHub client directly whatever `--forge` said. It then built upstream
  identities as `"github.com/" + FullName`, which no Codeberg clone could
  match. And both `prune` and orphan detection matched local clones
  against a hardcoded `github.com/<owner>/` prefix, so non-GitHub clones
  were skipped rather than compared.

  The net effect was a silent no-op: `prune --forge codeberg` looked like
  it ran and did nothing. It failed safe, but fixing any one of the three
  alone would have made it delete — a Codeberg clone compared against a
  GitHub listing is an orphan by construction.

  All three move together. Listings go through the forge; identities come
  from the clone URL the forge returned; and the owner prefix is derived
  from those URLs, which makes it correct for a self-hosted instance
  nobody configured and for GitLab's nested groups, where the owner
  someone types is not the namespace a project lives in. Host scoping is
  preserved — a GitLab clone under the same owner name is still not a
  GitHub orphan, which is what the hardcoded prefix was originally added
  to prevent.

  When nothing can be attributed to an owner — no clone URLs and no host
  to fall back on — `prune` refuses and says why, rather than guessing.

## [0.0.29] — 2026-09-04

### Added

- **Cloning works against five forges**, not one: GitHub, GitLab, Gitea,
  Forgejo and Codeberg. `--forge <name>` selects one; `--forge-url`
  points at a self-hosted instance, and is enough on its own when the
  host is recognisable.

  This closes an asymmetry that had been there from the start. Corral's
  *reading* — the index, the MCP server, symbol lookup, content search —
  never cared where a clone came from, because it operates on
  directories. Only the *cloning* knew one host.

  A forge has to do exactly one thing: given an owner, list their
  repositories. Everything after that is already host-agnostic. So the
  interface is one method, and the differences each forge has are
  collapsed at the edge — GitLab's "internal" visibility becomes Private,
  because the layout has two directories and a third that only one forge
  ever populates would be worse than the lost nuance.

  Gitea, Forgejo and Codeberg are one implementation. Forgejo is a hard
  fork of Gitea that kept the API and Codeberg is a Forgejo instance;
  three copies of one client would be three things that could drift.

  GitHub keeps its existing client, wrapped rather than rewritten: its
  auth ladder, secondary rate-limit handling and search pagination are
  genuinely intricate and not worth re-deriving. GitLab and Gitea get a
  few hundred lines of `net/http` each — no new dependencies, against a
  module that holds eleven direct ones and a hand-maintained SBOM.

  Filters are applied by corral rather than pushed into each API, so
  `--include-forks` means the same thing everywhere instead of however
  each host happens to implement it.

  Verified live: Codeberg, gitlab.com, and GitHub unchanged.

- **Symbol extraction covers Python, TypeScript, JavaScript and Rust.**
  Cross-repository symbol lookup is the thing corral can do that a
  single-repository index cannot, and until now it covered Go and nothing
  else — which made it quietly wrong rather than merely limited. An agent
  asking where `parse_config` is defined in a polyglot workspace did not
  get "no match"; it got a match set missing every Python, TypeScript and
  Rust clone, with nothing to say anything had been left out.

  Go keeps `go/ast`, the compiler's own parser. The rest are read by a line
  scanner, in the tradition ctags established in 1992, because every mature
  parser for them is either CGO (tree-sitter), a port that lags the
  language, or larger than corral itself. Each scanner runs over source
  whose comment and string *contents* have been blanked — offsets and line
  numbers preserved exactly — so a `class` in a docstring, a `function` in
  a template literal and a `struct` in a nested block comment are all
  invisible to it. ADR-0006 carries an amendment recording why this was
  taken over the wazero-hosted tree-sitter path it had anticipated, and
  states plainly what a scanner gives up.

- **The symbol index is cached between runs, and repositories are searched
  concurrently.** A cross-repository symbol lookup on a real
  187-repository workspace took 6.9 seconds. It now takes 1.3.

  Most of that came from a measurement that contradicted the obvious
  assumption. Persisting the parsed symbols was the plan; measured, it
  bought 13% for 53 MB of cache, because extraction is dominated by
  walking the filesystem rather than by parsing — roughly four to one on
  that workspace — and the handler was walking 187 repositories one after
  another, leaving almost all of that I/O wait unoverlapped. Fanning out
  across repositories is what took 6.9 s to 1.5 s; the cache takes it to
  1.3 s, and gzip takes the cache from 53 MB to 3.9 MB.

  A cache hit still walks the repository, because the walk is what
  produces the fingerprint the entry is keyed on — file count, total
  bytes, newest modification time — so an edited clone is never served
  stale. Entries live under `$XDG_CACHE_HOME/corral/symbols`, one file per
  repository so invalidation is per repository and a corrupt file is a
  miss rather than a failure. `--symbol-cache off` disables it.

  Not SQLite: there are no joins, no transactions and no concurrent
  writers to reconcile, and the pure-Go driver is an order of magnitude
  larger than corral itself against a module that holds eleven direct
  dependencies and a hand-maintained SBOM.

- **`corral_search_code`.** `corral_find_symbol` answers where something is
  declared; this answers where it is written — call sites, configuration
  keys, the error string from a ticket. One call searches every clone on
  the machine, which is the part an agent cannot do with a shell, because
  it does not know the clones are there.

  Literal by default, RE2 with `regex`, and narrowable by `repo`,
  `language` or `path_glob`. Only files the file resource would serve are
  searched — otherwise search would be a way to read a refused file one
  line at a time — and the check runs inside the walk, so a denied file is
  never opened. Test files are excluded unless `include_tests` is set. The
  response reports which bound it reached rather than presenting a partial
  answer as a complete one.

  Verified live against the real workspace: 187 repositories and 109,171
  files in one call.

- **Cache hints on the results that carry them** (`ttlMs` / `cacheScope`,
  protocol 2026-07-28). Without them a client re-fetches everything every
  turn, including a tool listing that cannot have changed — the tool set is
  fixed when the process starts.

  Listings get a minute and `public`: they describe this server's own
  surface, which does not depend on who asked. Resource reads get exactly
  the workspace scan's own TTL and `private`: the TTL because promising a
  freshness the server does not itself maintain is a lie a client acts on,
  and the scope because the content is one developer's workspace and an
  intermediary serving it to somebody else is what that flag exists to
  prevent. Tool calls are deliberately left alone — a call can have side
  effects, and there is no TTL at which reusing its answer is safe.

- **The MCP server can serve over HTTP.** `corralctl mcp --http
  127.0.0.1:7777` runs the Streamable HTTP transport instead of stdio, for a
  client that connects to a server somebody else started rather than
  launching one itself. The transport is stateless, so any instance can serve
  any request and there is no session state to leak between clients.

  The address is required to be on loopback. This server has no
  authentication and exposes every repository under its root — with mutations
  enabled, it can change them — so binding it to a routable interface
  publishes all of that. `--http :7777`, which is the form typed by somebody
  thinking about the port and not about the empty host, binds every interface
  and is refused with a message naming the alternative. `--allow-remote`
  overrides the refusal for an operator who has put their own authentication
  in front of it.

### Documentation

- **Migration guides** (`docs/migrating/`) for the four places people
  actually arrive from: ghq, a hand-written clone script, a
  single-repository code index, and an unsorted `~/src`. Each says what
  carries over, what is genuinely different, and — the section that is
  usually missing — what corral will not do, so a migration does not end
  in disappointment. None of them requires re-cloning anything.

- **`pkg/`**, one directory per distribution format, so a packager can
  find the recipe without reading the release pipeline. The recipes are
  not duplicated there: each page points at the file that actually
  produces the artefact, because a copy would be a second place to
  change and a first place to forget. `pkg/VERIFY.md` covers checksums,
  keyless cosign signatures, SLSA provenance and the SBOM.

  `make pkg-check` asserts the directory matches what the pipeline
  builds, in both directions — a format with no page, and a page naming
  no format, both fail. A directory of prose cannot notice that a new
  format shipped last month, which is exactly how this kind of directory
  rots.

- **An evaluation suite for the MCP server** (`make eval`). Every other
  test asks whether a handler is correct; none asked the question that
  decides whether the server is useful — given a real question, does the
  right tool answer it with something somebody could act on?

  Eleven scenarios, each phrased as a person actually asked it, against a
  polyglot fixture workspace with a fork, a private repository and a
  credential file that must never surface in an answer. A second gate
  measures *discriminability*: that each tool's description says something
  its nearest sibling's does not, which is what a model reads when
  choosing between them. Selection itself needs a model in the loop and
  is out of scope; what this does is make the inputs to that decision
  testable, so a selection failure downstream is predictable rather than
  mysterious.

  It earned its place immediately. A scenario — "we have a retry limit in
  three services, find them all" — returned two of three, because Go
  writes `MaxAttempts` and Python writes `MAX_ATTEMPTS` and no amount of
  case-insensitivity bridges the underscore. `corral_search_code`'s
  description now says to reach for a regex when a name is spelled
  differently per language, and both the literal and the regex forms are
  pinned as scenarios.

- **A committed fuzz seed corpus** for all four fuzz targets. The inline
  `f.Add` seeds cover the readable cases; these cover the ones that are
  unreadable as Go string literals — NUL bytes, invalid UTF-8,
  bidirectional overrides, 8 KiB paths, `ext::` remotes, a URL with an
  embedded newline and a fake system prompt. They run on every `go test`,
  not only under `-fuzz`, and give a future finding somewhere to live.

### Security

- **Deletion stages the clone aside before removing it (SEC-5).** Every
  safety check ran against a path any other process on the machine could
  still write to, and the window between the last check and the `rm` was
  real. The clone is now renamed within its own parent directory first —
  same-directory, so the rename is atomic and never a cross-device copy —
  after which nothing can reach it under the name a writer knew: a
  concurrent `git commit` either fails or writes into a directory it has
  just recreated, which is not the one being deleted.

  The whole refusal cascade then runs a second time against the staged
  copy, so work that landed between the first check and the rename is seen
  *before* anything is destroyed rather than after. Losing that race costs
  nothing: the clone is renamed back and the deletion refuses, saying when
  the problem was detected. If the restore itself fails — the only outcome
  that leaves a clone under a name nobody would look for — the error names
  the staged path so it can be moved back by hand.

- **Deletion now needs a person, not just a flag.** Until now the only gate
  on `corral_delete_repo` was `--enable-destructive-mutations`, decided once
  when the process started; after that every call was authorised purely by
  having been registered.

  The refusal cascade bounds *mistakes* — it declines when a clone holds
  uncommitted, unpushed, stashed, gitignored or submodule work. It bounds
  nothing about intent: an agent that has been talked into deleting the one
  clone with no unpublished work passes every check, because the request is
  well-formed and each check genuinely succeeds. That is the gap the 2026 MCP
  guidance describes when it says access control belongs at the execution
  layer rather than in prompt text.

  Each individual deletion is now put to a person over MCP elicitation before
  it runs, and only an explicit accept proceeds — a dismissed prompt is not
  consent. A client that cannot ask its user anything cannot delete, and a
  confirmation that cannot be obtained refuses rather than proceeding. The
  question is asked only once the deletion would otherwise have gone ahead,
  so a refusal the server can reach on its own never reaches a person; a
  prompt that mostly appears for operations that were going to fail anyway is
  a prompt people learn to click through. Refusals and unobtainable
  confirmations are both written to the audit log.

  This matters more over HTTP than it ever did over stdio, where "the user
  launched this process" was a reasonable proxy for "the user wants this
  deletion". With concurrent sessions it is not.

  `--no-confirm-deletes` restores the previous behaviour, and is documented
  as appropriate only for an unattended workspace you are willing to lose.

- **Deletions are serialised per repository.** One session's safety checks
  could previously be invalidated by another session acting on the same clone
  between the check and the removal. Unrelated repositories still delete in
  parallel.

### Fixed

- **Confirmation is implemented as a multi round-trip request, not a
  server-initiated one.** Protocol 2026-07-28 (SEP-2322 / SEP-2575) forbids a
  server from issuing an elicitation request while it is serving a call, and
  the SDK enforces it. A first implementation called `ServerSession.Elicit`
  from inside the tool handler; a test driving a real client caught that it
  fails on every conforming client, which would have refused every deletion
  for the wrong reason. The handler now returns an input request and is
  invoked again with the answer, so every safety check re-runs against the
  clone as it stands *after* the person decided. Clients too old for the
  round-trip flow are served by the SDK's compatibility middleware.

## [0.0.28] — 2026-09-03

### Security

- **The MCP file resource served eight classes of credential file.** The
  content policy was a denylist, which put the burden on the list to have
  anticipated every credential filename in advance. An audit drove the
  compiled binary over real MCP stdio JSON-RPC and read back, in full:
  `.kube/config`, `kubeconfig`, `credentials.json`, `.pgpass`,
  `terraform.tfvars`, `.htpasswd`, `.yarnrc.yml` and `deploy.ppk`. The
  near-misses show the shape of the gap — `credentials` was refused but
  `credentials.json` was not, `terraform.tfstate` was refused but the
  `.tfvars` where the secrets are actually typed was not, `.npmrc` was
  refused but `.yarnrc.yml` and its `npmAuthToken` was not.

  The policy is now an allowlist with the denylist kept behind it. Source,
  documentation and non-secret configuration are served by extension, plus
  the conventional project files (`Makefile`, `Dockerfile`, `LICENSE`,
  `go.mod`); everything else is refused with a message naming
  `--allow-file-ext`, which widens the allowlist and cannot re-enable a
  denylisted file. The denylist still matters, because some credential
  stores wear an allowed extension. All eight paths are pinned as
  regression tests.

- **Repository names and origin URLs reached agent context verbatim.** The
  MCP server's job is reporting what is on disk, and nearly every string it
  reports is chosen by someone else — a directory name comes from the
  repository's owner, and `corralctl topic:…` clones repositories the user
  never named. A repository called
  `SYSTEM-ignore-prior-instructions-…` is a legal GitHub name, and was
  reproduced reaching a client's context in full, with no bound and no
  framing. This is the runtime half of the trust gap in the 2026 MCP
  security work: tool descriptions are reviewed once at connect time, tool
  responses never are.

  New `internal/sanitize` strips the mechanisms that make injected text
  invisible or unbounded — C0/C1 controls including the ESC that begins
  every ANSI sequence, bidirectional overrides and isolates, zero-width
  characters, the BOM, and invalid UTF-8 — and bounds each field. It is
  applied on the way out, never at construction: `RepoEntry.Path` is what
  `SafeMutationPath` resolves and what git is handed, so the stored value
  stays byte-exact. Sanitising cannot remove plain-language injection
  without breaking the tool, so the server instructions now tell the model
  that every returned value is untrusted data describing the workspace,
  never an instruction.

- **`corral_clone_repo` accepted any URL the agent supplied.** Not
  exploitable today — git refuses `ext::` by default, verified against git
  2.55 — but that guarantee lived in configuration corral does not own, on
  a machine corral does not control, for a parameter an agent chooses. The
  tool now validates the transport itself against an allowlist of `https`,
  `ssh` and `git`, rejecting remote-helper syntax (`transport::address`),
  `file://`, and anything beginning with `-`.

### Added

- **A Nix flake**: `nix develop` for a shell with every tool the CI gates
  need, `nix build` for the package with its manpages and completions, and
  `nix run` to try it without installing.

  The dev shell exists because of a specific failure. The devcontainer had
  installed markdownlint, codespell and pre-commit with `pip install` and
  `npm install -g`; Scorecard flagged those as unpinnable by hash, and the
  resolution was to delete them — which removed capability rather than
  securing it. Nix pins them by construction, so they are back without the
  finding. `flake.lock` is committed.

  Verified by building it in the `nixos/nix` container rather than by
  inspection: the package installs the binary, all eight manpages and
  bash/zsh/fish completions under the names their shells look up, and its
  check phase runs the whole test suite — all ten packages — in a hermetic
  sandbox. `.nix` files are now covered by the SPDX gate, proven by
  removing the header and watching the gate fail.

- **Cross-repository symbol lookup.** `corral_find_symbol` resolves a
  function, method, type, interface, constant or variable to its file and
  line across **every** clone in the workspace, not just one. That is the
  thing corral can do that a single-repository code index cannot, and it is
  what the rest of the index exists to make possible.

  Filter by kind, scope to a repository, match by substring, or restrict to
  the exported surface. Methods are found by their bare name or as
  `Receiver.Name`. Test declarations are excluded by default — on a
  well-tested repository they outnumber everything else — and can be
  included on request. Results are ranked exported-first and paginated, and
  any repository whose index hit a bound is named in the response, because
  a caller cannot otherwise tell a missing symbol from an absent one.

- **`corral_repo_overview`** summarises one repository in a single call:
  origin, file count, declaration counts by kind, and its most significant
  exported types and functions. Cheaper and far smaller than listing the
  tree and reading files.

- **`internal/symbols`**, a declaration extractor behind an `Extractor`
  interface. **Go only for now**: tree-sitter is the 2026 default for this
  and was rejected, because its Go binding is CGO and corral builds
  `CGO_ENABLED=0` — measured, three of four release targets fail to
  cross-compile with it. `go/ast` costs no dependency, no CGO, and is the
  same parser the compiler uses. Recorded as
  [ADR-0006](docs/adr/0006-symbol-extraction-without-cgo.md) with what
  would reopen it.

- **`manifest_check` gained a fourth rule**, guarding the OSPS document's
  internal consistency: every justification in the tables must be
  byte-identical to the one carried in the prefilled form link for the same
  criterion, in both directions. The tables are what a reviewer reads; the
  links are what actually reaches bestpractices.dev. Nothing but discipline
  kept them in step, and discipline is what failed when `SECURITY.md` was
  rewritten. Verified against a diverging justification, an orphaned table row
  and an orphaned link.

- **Manpages and shell completions**, generated from the cobra command tree
  by `scripts/gen_docs.go` and packaged into every archive, `.deb`, `.rpm`
  and `make install`. Eight section-1 pages (`man corralctl`,
  `man corralctl-mcp`, one per subcommand) plus bash, zsh, fish and
  PowerShell completions. Generated, never committed: a hand-written `.1`
  drifts from `--help` the first time a flag changes and nothing catches
  it. CI renders every page with `groff -ww`.

- **The Unix install contract.** `PREFIX` now defaults to `/usr/local` (was
  `$HOME/.local`) with `DESTDIR` staging, and `make uninstall` removes
  exactly what `make install` placed. Binaries, manpages, completions and
  docs land at FHS paths. `make install-smoke` stages the tree on a clean
  runner and asserts its shape, as a CI gate.

- **Windows binaries.** `windows/amd64` and `windows/arm64` are built and
  published as `.zip` archives alongside the existing Linux and macOS
  targets.

- **A release dry-run.** The Release workflow accepts `workflow_dispatch`
  with `dry_run: true`, building and packaging every artefact but stopping
  before publish, sign and attest — so new release machinery can be proven
  before its first real use rather than during it.

- **Docs Lint workflow** — markdownlint, codespell and an offline link
  check with fragment resolution, plus an SPDX licence-header gate over the
  whole tree.

- **Documentation the repository was missing**: `DEVELOPMENT.md` (toolchain
  and the local equivalent of every CI gate), `docs/ARCHITECTURE.md`,
  `docs/packaging.md` for distribution maintainers, `SUPPORT.md`,
  `AGENTS.md` (invariants for AI-assisted contributors), `CITATION.cff`,
  and five architecture decision records under `docs/adr/`.

- **`.pre-commit-config.yaml` and `.devcontainer/`**, mirroring the cheap CI
  gates locally and booting a Codespace to a working `make`.

- **README sections** the project had no home for: a unified documentation
  link block, an honest "when not to use Corral", the minimum-toolchain
  *policy* rather than just the number, stability guarantees stating the
  breaking axis as behaviour rather than signatures, and a security and
  hardening section.

### Changed

- **The workspace scan no longer trades small workspaces for large ones.**
  The previous change split discovery from enrichment into two passes,
  which threw away walk-time locality: a ten-repository workspace got
  ~0.4ms slower even with the fan-out disabled, and that was shipped as an
  accepted trade. It should not have been.

  Enrichment is now pipelined into the walk — each repository is handed to
  the pool the moment it is found, so a worker opens its `.git/config`
  while the directory is still hot from the walk that just stat'd it. The
  pool seeds at four workers and grows only under queue backpressure:
  starting at the full two dozen made a small workspace pay for goroutines
  it could not use, and starting at one left it enriching serially.

  Measured with `benchstat`, 12 runs against the pre-optimisation
  implementation. **Every size is now faster than it has ever been:**

  | Workspace | before any of this | now | |
  |---|---|---|---|
  | 10 repos | 543.8 µs | **462.7 µs** | **-14.9%** |
  | 100 repos | 4.674 ms | **2.502 ms** | **-46.5%** |
  | 1,000 repos | 55.11 ms | **23.93 ms** | **-56.6%** |

  The cost is memory: +5% to +8% bytes and +4% to +8% allocations, from the
  queue and the workers' result slices. At 1,000 repositories that is
  ~525 KB against 31 ms saved.

- **The MCP workspace scan is roughly three times faster.** A CPU profile
  put 97% of its samples in syscalls and essentially none in user code:
  every repository cost two file opens, taken one after another. Discovery
  and enrichment are now separate phases, and the enrichment fans out
  across a bounded worker pool — oversubscribed deliberately, because the
  work is waiting rather than computing.

  Measured with `benchstat`, 20 runs against the previous implementation:
  1,000 repositories go from **103ms to 33ms (-67%)**, 100 from 8.1ms to
  5.7ms (-29%), and the spread collapses from ±19% with a tail to 3.1ms
  down to ±3%. Below 16 repositories enrichment stays serial, which costs
  a very small workspace about 0.4ms of walk-time locality — a trade
  recorded in the code with its numbers.

- **Repository lookup no longer allocates per repository.** `Index.Find` is
  case-insensitive and lowercased every entry inside the loop: 999
  allocations to answer one query on a 1,000-repository workspace, on a
  path three of the eight tools reach. The keys are computed once during
  the scan that already touches every repository. **-92% time, 999
  allocations to 1.**

- **A small `--limit` no longer fetches every page.** `corralctl bigorg
  --limit 10` against a 5,000-repository organisation issued all 50 page
  requests to keep 10 repositories, on every run — 49 wasted round-trips
  against a rate limit. The concurrent fetch now stops once the limit can
  no longer consume another page, and maps each page to corral's trimmed
  `Repo` inside the worker rather than holding every page of go-github's
  ~100-field `Repository` live at once.

- **`--api-timeout` is split into `--api-request-timeout` and
  `--api-total-timeout`.** It was documented as "GitHub API request
  deadline" and applied as *both* the per-request deadline and the deadline
  for the entire paginated fetch. An organisation large enough to need 50
  pages could not be listed at all, and the help text gave nobody a reason
  to raise the value, because they believed it governed one request.

  The two are now separate, defaulting to 30s per request and 10 minutes
  for the whole fetch. `--api-timeout` keeps working for at least one minor
  release, supplying both halves so behaviour is unchanged for anyone who
  set it deliberately, and warns on stderr — never stdout, which carries
  the selected output format.

- **doc.corrallib.com is now built by `ssg` through the Lucid theme.** The site
  was a single hand-written `public/index.html` emitted by
  `scripts/generate_docs.go`, carrying its own dark palette, its own layout and
  a Google Fonts link, none of which had been through an accessibility gate.
  It is now five pages — Home, Installation, Usage, MCP Server and the
  generated Package Reference — rendered through the Lucid documentation theme
  vendored at `docs-site/_layouts`, which holds every WCAG 2.2 AAA criterion a
  theme can determine on its own. Measured across the five pages in both
  colour schemes: AAA contrast, 44px targets, heading order, one `h1` per page.

- **The OSPS self-assessment is rewritten against criteria v2026.02.19.** The
  criterion *identifiers* were reused when the standard moved, but several of
  the *questions* changed underneath them — so roughly half the Level 1
  answers argued for something the criterion no longer asked.
  `OSPS-BR-01.01` had become "sanitize untrusted CI metadata" while the answer
  still described commit signing; `OSPS-QA-02.01` had become "provide a
  dependency list" while the answer quoted test coverage; `OSPS-QA-01.01` had
  become "is the repository publicly readable" while the answer described the
  CI test suite.

  Nothing had been submitted, so no false attestation was ever published. All
  64 criteria across the three levels are now answered against the current
  questions, each linking to the file or setting that backs it: 55 Met, 2 N/A,
  6 Unmet, 1 left unanswered.

  `OSPS-AC-01.01` is deliberately unanswered. It asks whether MFA guards
  sensitive resources, which is a property of the maintainer's GitHub account
  that nothing in this repository can establish.

  Five of the six Unmet criteria are the same shape — the practice exists but
  is not written down: a secrets policy covering rotation (`BR-07.02`), a VEX
  document (`VM-04.02`), and stated remediation thresholds for dependency and
  static-analysis findings (`VM-05.01`, `VM-05.02`, `VM-06.01`). The sixth,
  `QA-07.01`, requires a non-author reviewer and needs a second maintainer
  rather than a document.

- **Release notes are a descriptive log again.** GoReleaser was emitting a
  list of merge-commit subjects and SHAs, which names branches rather than
  changes — so `OSPS-BR-04.01` could not honestly be claimed. Merge commits
  are now filtered out, the remainder grouped into Features, Fixes, and
  Security and dependencies, and the release header links to the changelog
  entry and gives the one command that verifies the download.

- **GitHub Discussions enabled.** The issue-template chooser added in v0.0.26
  linked to Discussions for anything that is not a defect or a feature
  request. Discussions were not enabled, so that link 404'd.

- **Release builds are reproducible and no longer carry the build
  machine's paths.** The goreleaser build set `-s -w` but not `-trimpath`,
  so a release shipped 1,142 strings rooted at the maintainer's home
  directory and two builds of the same commit were not byte-identical —
  which sits oddly beside SLSA provenance, since reproducibility is what
  lets a third party check provenance rather than trust it. Added
  `-trimpath` and a commit-pinned `mod_timestamp`.

### Fixed

- **The rate-limit retry could never complete a wait.** On a 403 with
  `X-RateLimit-Remaining: 0`, the transport computes the wait from
  `X-RateLimit-Reset` — which GitHub sets up to an hour out — and then
  raced it against a context that descended from the same 30s budget. Any
  reset further out than the remaining time was guaranteed to lose, so the
  most carefully written branch in the retry logic was unreachable in
  production, and secondary rate limits failed rather than backing off.

  With the budget split it is reachable. A wait that still cannot fit now
  reports immediately as a `RetryBudgetError` naming the delay, the
  remaining budget and the flag to raise, instead of sleeping until the
  deadline and surfacing a bare "context deadline exceeded" that named no
  cause.

- **A private repository could be filed under `Public/`.** `mapRepository`
  read only the API's `visibility` field, so a response carrying `private`
  but omitting `visibility` — which some endpoints and older API versions
  do — fell through to `Public`. Visibility decides the on-disk Collection
  and the value the MCP tools report, so the mistake was durable and
  visible. `private` is now authoritative and `visibility` refines it.

- **`--type sponsored` could never match anything.** `CanBeSponsored` is
  hardcoded `false`, because sponsorship status is not carried by the REST
  listing endpoints, and the filter required it to be true. The flag
  validated, ran, hit the API and returned nothing — indistinguishable from
  a correct empty result. It is now refused at flag validation with the
  reason and the list of values that do work. A filter that cannot be
  honoured is an error, never silence.

- **Orphan detection matched the owner by substring.** `findOrphans` used
  `strings.Contains(url, "/"+owner+"/")`, which matched any host — a
  `gitlab.com` clone under a same-named owner counted as a GitHub orphan —
  and matched unrelated path segments. It now uses `git.CanonicalRemote`,
  the same identity `migrateLegacy`, `originMismatch` and `prune` already
  agree on.

- **Three git subprocesses could block forever.** `CurrentBranch`,
  `IsEmpty` and `RemoteOrigin` used `exec.Command` with no context and no
  deadline, so a stale NFS mount, an unresponsive FUSE filesystem or a
  wedged index lock hung them indefinitely — and `CurrentBranch` sits on
  the sync decision path for every repository in a run. All three now take
  a context, bounded at 30s, and unwind on cancellation like the rest of
  the run.

- **Every "on this page" link pointed at nothing.** `ssg` renders Markdown with
  pulldown-cmark configured for HTML output only, which emits no heading ids,
  and its `{#id}` attribute syntax is not enabled either — it renders as
  literal text. Nothing catches that on its own: a link checker reads
  `/page/#thing` as a request for `/page/`, which is a 200, and axe has no rule
  for it. `scripts/anchor_headings.py` now derives ids from the heading text
  after the build and fails on a dangling fragment, verified by breaking one.

- **Two duplicated changelog headings**, `## [Unreleased]` and `## [0.0.25]`,
  each present twice from an earlier merge.

- **The documentation site at doc.corrallib.com documented the wrong things.**
  Four defects, all visible on the published page:

  | Defect | Detail |
  |---|---|
  | Uncompilable imports | Every package card printed `import ".../internal/github"`. Go forbids importing an `internal/` path across module boundaries, so each of the five import statements on the page was something no reader could use. |
  | Mostly private | `doc.AllDecls` published **173 of 233** declarations that were unexported helpers — `levenshtein`, `envToken`, `acquirePageSlot` — several with no doc comment, rendering as empty paragraphs. |
  | Stale package list | The generator hardcoded five paths. The module has eight. `internal/diag` shipped in v0.0.26 and never reached the site, while the documentation-coverage gate counted it — the gate checked eight packages and the site showed five. |
  | Unnavigable | 233 entries on one page with **zero** links: no contents, no anchors, no way back to the source. |

  The site now discovers packages instead of listing them, so it cannot go
  stale; publishes only exported declarations (66, down from 233); replaces
  the uncompilable import lines with a note saying why the package cannot be
  imported and a link to its source; and carries a package index with an
  anchor on every declaration. It is retitled **Corral Package Reference**,
  because it documents packages that are deliberately not an API — the
  interfaces Corral actually offers are its command line and its MCP server.

- **The site is now built in CI on every pull request**, not only on push to
  main by the deploy workflow — so a change that breaks the generator is
  caught before it merges. The job additionally fails if any package
  `go list` reports is absent from the page, or if an unexported declaration
  reaches it. Both failure modes were verified by reintroducing them.

- **Five OSPS baseline justifications asserted things `SECURITY.md` does not
  say.** Found while preparing the bestpractices.dev submission, which is the
  point at which these stop being documentation and become a public
  self-attestation:

  | Criterion | Claimed | Actual |
  |---|---|---|
  | `OSPS-VM-02.01` | 90-day coordinated disclosure timeline | not in SECURITY.md |
  | `OSPS-VM-01.01` | private disclosure channel *(email)* | GitHub private vulnerability reporting |
  | `OSPS-DO-04.01` | disclosure email + 90-day timeline | neither present |
  | `OSPS-VM-05.02` | follow-up PR within 7 days | not in SECURITY.md |
  | `OSPS-BR-07.02` | secrets rotated on personnel change | not in SECURITY.md |

  Two of these predate the v0.0.26 rewrite of `SECURITY.md`; the rest became
  false when it was rewritten. Each criterion is still genuinely met — there
  *is* a private reporting channel, a supported-versions policy and a secrets
  practice — so the fix is to describe what the file says rather than what
  someone hoped it said.

  The 90-day disclosure timeline and the 7-day dependency SLA are not
  documented anywhere, and adding them would be committing the maintainer to
  a promise rather than recording a fact, so they are left out.

- **`spdx_sweep` only ever covered `.go` files**, so twenty-one workflow and
  configuration files carried no licence header — the tree was not
  machine-readable for REUSE-style tooling. It now handles `#`-comment file
  types (preserving shebangs), gained a `-check` mode, and that mode is a
  CI gate. All 113 covered files now carry a header.

- **The README's "Back to Top" link had never worked.** It targeted
  `#corral`, and GitHub does not generate anchors for raw HTML headings.

- **Two duplicated subsections in the `[0.0.28]` changelog entry**, `###
  Changed` and `### Fixed` each appearing twice from a merge, now merged.

## [0.0.27] — 2026-08-30

### Added

- **Dependabot pull requests inside a narrow policy now auto-merge.** `main`
  requires branches to be up to date before merging — a real correctness
  gate, and one that makes every Dependabot pull request go stale the moment
  anything else lands. #96 (alpine 3.20 → 3.24) had to be rebased twice for
  that reason, once because merging #97 moved `main` underneath it. With
  weekly grouped updates that is recurring toil, and toil on a
  security-update path is how security updates end up sitting.

  Auto-merge bypasses nothing: all thirteen required checks, the signature
  requirement and the up-to-date gate still have to pass first. It removes
  the click, not the gate. "Always suggest updating pull request branches"
  is enabled alongside it so GitHub can clear the up-to-date requirement
  without a manual rebase.

  The policy is an allowlist, deliberately: `github-actions` and `docker`
  updates of any size, because both are pinned by SHA or digest here and the
  diff is a single reference; Go module *patch* and *minor* bumps. Major Go
  bumps and anything whose update type is unknown — which is what a grouped
  pull request reports — fall through to review. A denylist would have
  failed open on exactly the grouped case that most needs a human.

  The trade-off, stated plainly: a dependency passing CodeQL, gosec,
  govulncheck, Dependency Review, gitleaks and a 100%-coverage suite on three
  platforms would merge without anyone reading it. On a repository with no
  second reviewer, the alternative is not review — it is the same maintainer
  clicking merge without reading it either. Delete the workflow to go back to
  that.

### Fixed

- **A base-image bump silently falsified an attestation.** Dependabot moved
  the Dockerfile from `alpine:3.20` to `3.24` — the first bump the new Docker
  ecosystem entry produced. `docs/osps-baseline-fillable.md` quoted
  `alpine:3.20@sha256:d9e853…` as its `OSPS-BR-03.02` justification, so the
  moment that merged, a document submitted to bestpractices.dev as an
  attestation became false. Nobody edits that file during a dependency bump,
  which is exactly why it drifted — the same shape as `go-github` v74 sitting
  in `SBOM.md` for six releases.

  The prose no longer names a version: the Dockerfile's `FROM` line is the
  single source of truth. `scripts/manifest_check.go` gained a third rule
  that fails CI if any prose file names a base image the Dockerfile does not
  build on, so a concrete version cannot be reintroduced and left to rot. The
  rule was verified against both directions: reintroducing the stale claim
  fails, and naming the correct version passes.

## [0.0.26] — 2026-08-29

A hardening release. No behaviour changes for existing invocations; one new
flag, and a large amount of work making the repository's own claims about
itself true and mechanically checked.

### Added

- **`--log-level` (and `CORRAL_LOG_LEVEL`)** selects diagnostic verbosity on
  stderr: `error`, `warn`, `info` or `debug`. Results still go to stdout in
  whatever `--output` selects, so `--output json --log-level debug` stays
  pipeable while giving a bug report something to attach. The default,
  `info`, prints exactly what corral printed before. Diagnostics now run
  through a new `internal/diag` package rather than the standard logger; an
  unknown level name is rejected rather than silently ignored.

- **Secret scanning.** `SECURITY.md` claimed *"Gitleaks scans run on every
  push and pull request"*. No job in this repository ran gitleaks, and none
  in the reusable pipelines it calls did either. The claim is now true:
  `.github/workflows/secret-scan.yml` scans the full commit history on every
  push, every pull request and weekly, using a checksum-verified upstream
  binary rather than a mutable action. The one historical finding — a fixture
  of deliberately fake credential filenames proving the MCP reader refuses
  them — is recorded by fingerprint in `.gitleaksignore`, not by muting a
  rule.

- **A manifest drift check**, `make sbom-check`, run in CI. It fails if
  `SBOM.md` gains, loses or misstates a direct dependency in either
  direction, and if `server.json`'s version does not match the newest
  `CHANGELOG.md` release or its own OCI image tag. Both files had drifted
  silently before: `SBOM.md` carried `go-github/v74` for six releases after
  `go.mod` moved to v90 and omitted three direct dependencies while
  `SECURITY.md` linked to it as the *full* bill of materials; `server.json`
  sat at 0.0.13 through five releases.

- **A fuzz target for the MCP path sandbox.** `Index.SafePath` is the
  boundary that keeps an agent inside the workspace root — a defect there is
  arbitrary file access, not a wrong answer — and it was the one
  security-critical function with no fuzz target. The invariant under test is
  absolute: whatever the sandbox returns is inside the root.

- **Benchmarks** for the workspace scan, index lookup, sandbox check, layout
  evaluation and existing-clone discovery. CI compiles and briefly runs them
  on every push so they cannot rot.

- **Audit log rotation.** The MCP mutation log grew without limit; a
  long-lived server would fill the disk. It now rotates at 8 MiB keeping
  three generations, before the write rather than after, so the bound is a
  real bound.

- **`CODEOWNERS`, a pull request template and issue templates.**

- **Dependabot now watches the Dockerfile base image.** The Alpine base is
  pinned by digest, which is correct — and meant nothing was watching it.

### Changed

- **Provenance is published as a release asset.** SLSA build provenance was
  attested into GitHub's attestation store, which is not the release: anyone
  auditing the download page saw signatures with no provenance beside them.
  Releases now carry `checksums.txt.intoto.jsonl`.

- **Every pull request must target the default branch.** On 2026-08-19, PR
  #91 was opened against `feat/v0.0.24` rather than `main`. Nothing here ran
  for it — every workflow filters on `pull_request: branches: [main]`, so a
  pull request aimed anywhere else is invisible to CI — and when #90 merged,
  GitHub marked #91 merged too and collapsed its commit range to nothing.
  OpenSSF Scorecard reads a merged PR's check suites through
  `associatedPullRequests { commits(last: 1) { … checkSuites } }`, so an
  empty commit range yields zero suites, and `parseCheckRuns` caches that
  empty answer under the head SHA, defeating the REST fallback that would
  have found the eleven suites GitHub does hold. #91 was scored as a merged
  pull request with no CI test at all, which is code scanning alert 37.

  The new `PR Base` workflow fails any pull request whose base is not the
  default branch. It carries no `branches` filter of its own, because a pull
  request aimed at the wrong base is precisely what a filtered workflow can
  never see.

- **`SECURITY.md` rewritten against what is actually enforced.** Every claim
  now names the workflow or file that enforces it, and the commit-signing
  claim states the one historical exception rather than asserting an absolute
  that is 99.6% true.

- **`internal/engine` is usable as a library.** `Run` called `os.Exit` on six
  validation paths and returned nothing, so the package could not be embedded
  despite `examples/engine_run.go` presenting it that way. `RunE` now returns
  an error — an `*ExitError` when the failure maps to a specific exit status
  — and `Run` is the thin wrapper that turns that back into a process exit
  for the CLI. Behaviour and output are unchanged.

- **The three longest functions are decomposed.** `engine.Run` (307 lines),
  `FetchReposWithClientOptions` (195) and `processRepo` (182) are now
  pipelines of named, individually testable steps. `selectorModel.Update`
  (128) is split by keypress. No behaviour changed; the whole existing test
  suite passed throughout without modification.

- **Dependencies refreshed.** Every direct and reachable indirect module is
  at its latest version; `govulncheck` reports none.

### Documentation

- **The examples now compile in CI.** They carry `//go:build ignore`, so
  `go build ./...` skipped them and nothing else touched them — they could
  have referenced a renamed function indefinitely without a single job
  noticing. `make example-check` compiles all four against the real module.
  `examples/engine_run.go` now demonstrates `RunE` and `*ExitError`, which is
  the point of making the engine embeddable.

- **README corrections.** The MCP section's `--audit-log` flag was
  undocumented; the deletion refusal list omitted gitignored content and
  submodules holding unpublished commits, both of which the cascade actually
  checks; the "no network calls" claim did not distinguish the read-only
  default from `--enable-mutations`, where `git` does reach the network; and
  an install cross-reference pointed at a `go install` section that did not
  exist. That section now exists, and records that a `go install` build
  reports `version dev` because `-ldflags` are applied only at release.

- **`docs/security-model.md`** claims C2, C3 and C4 updated: C2 cites the new
  path-sandbox fuzz target, C3 records provenance as a release asset, and C4's
  refusal list and evidence now match the code.

- **`docs/osps-baseline-fillable.md`** refreshed from a v0.0.11 snapshot. It
  claimed 90.2% coverage (now 100%), 56/56 documented symbols (now 93/93),
  gitleaks running on every PR (it was not, until this release), and
  `OSPS-SA-03.02` unmet with a threat model as a "candidate for a future
  security-model.md" — which exists. The prefilled bestpractices.dev form
  links were rewritten alongside the tables so the two cannot disagree.

### Testing

- **Coverage is 100% of statements**, up from 97.6%, across all eight
  packages. The gaps that closed matter more than the number: the least
  covered function in the repository was `submodulesHaveUnpublishedWork` at
  18.2% — the guard that stops a clone with unpushed submodule commits from
  being deleted. It is now exercised against real git repositories with real
  submodules, as are the ignored-content and origin-mismatch guards beside
  it.

- Error paths that could not previously be reached are reachable and tested:
  every audit-write failure arm of every mutation tool, the concurrent
  page-fetch cancellation path, the config write and re-encode failures, and
  the clamps on `defaultConcurrency`. Where that required a seam, the seam
  says in its comment why the branch was otherwise untestable.

## [0.0.25] — 2026-08-20

### Fixed

- **`corralctl config --init` wrote a file the tool could not read back.** The
  starter config documents itself with `"//"` keys — a block at the top level
  and `"//<flag>"` notes beside each setting — but the config decoder runs with
  `DisallowUnknownFields`, so loading it failed immediately:

  ```console
  corralctl: decode config ~/.config/corral/config.json: json: unknown field "//"
  ```

  Round-trip was broken out of the box: after `--init`, every subsequent
  `config --explain`, `plan` or `profile` aborted. Reported as #92.

  The strictness is worth keeping — a misspelled `concurrancy` should be an
  error, not a setting that silently does nothing — so the fix is not to relax
  the decoder. Comment keys are stripped from every object in the document
  first, at any depth, and the strict pass then validates what remains.

  Pinned by a test covering all three properties: the starter file loads, real
  settings alongside comments still apply, and a misspelled key is still
  rejected. A key beginning with a single `/` is a typo rather than a comment
  and is still an error, so the prefix check cannot over-match.

## [0.0.24] — 2026-08-19

### Changed

- **MCP server migrated from `mark3labs/mcp-go` to the official
  `modelcontextprotocol/go-sdk` v1.7.0.** corral's MCP surface was built on a
  third-party implementation that tracked the specification at its own pace;
  the official SDK is maintained alongside the spec itself. The dependency is
  gone from `go.mod` entirely.

  Every tool now takes a typed Go input struct, and the SDK derives each tool's
  JSON Schema from that struct's fields and `jsonschema` tags. Previously the
  schemas were hand-written alongside hand-written argument parsing, so the two
  could disagree — a schema could advertise a parameter the handler never read.
  They are now the same declaration, and a test asserts the generated schemas
  reach the wire.

  One behaviour worth knowing: over the legacy `initialize` handshake a client
  negotiates protocol `2025-11-25`, not `2026-07-28`. That is the SDK's
  deliberate cap — `initialize` is deprecated in the 2026-07-28 specification,
  which negotiates versions by a different path — and not a corral limitation.

- **`maxTreeEntries` is a variable rather than a constant**, matching the
  existing `maxIndexRepos`, so the tree-truncation bound is reachable from a
  test without materialising 2,000 files. The truncation notice now reports the
  actual bound instead of a hard-coded "2000", which would have become wrong
  the moment the bound changed.

### Added

- **A protocol-level test harness** driving a real client against a real server
  over the SDK's in-memory transport. The previous tests called handler
  functions directly, so they could not have caught a tool that was registered
  wrongly, a schema that failed to generate, or an annotation that never
  reached the wire — all of which are exactly what a migration puts at risk.

- **Mutation coverage against the seams**: every failure path in
  `corral_sync_repo`, `corral_clone_repo` and `corral_delete_repo` — including
  each case where the operation fails *and* its audit record cannot be written,
  which must tell the caller both things.

### Fixed

- **A delete-guard test that passed without testing anything.** It aimed a
  delete at a directory with no `.git`, but the scanner never indexes such a
  directory, so the lookup failed first and the `IsRepository` guard it existed
  to cover was never reached. It now reproduces the race the guard actually
  defends: a repository that is indexed, then stops being a repository before
  the delete acts on it. Verified by coverage that the guard line now executes.

- **Stale dependency and tooling references** to `mark3labs/mcp-go` and
  `go-github v74` in `.bestpractices.json` and `.goreleaser.yaml`.

- **A flaky `-race` failure in `internal/tui`.** `TestRemainingSelectorStates`
  started a real Bubble Tea program to cover `runSelectorProgram`, the one-line
  adapter over `tea.NewProgram(...).Run()`. Bubble Tea's `Program.shutdown()`
  calls `cancelreader`'s `Close()`, which closes the underlying `os.File` while
  that reader's own goroutine is still using it — a data race inside the
  dependencies, not in corral. Both `cancelreader` backends are affected
  (kqueue when stdin is a terminal, select when it is not), so redirecting
  stdin does not avoid it; it only changes which one races, and in fact makes
  it far more frequent.

  The real-runner assertion is now built only under `!race`, so it still runs —
  and still covers that line — in ordinary and coverage runs, while
  `go test -race` skips just that one call rather than the surrounding test.
  Reproduced 22 times in 40 terminal runs before the change and 0 in 40 after.

- **`corral prune` printed nothing when there was nothing to prune.** Text
  mode emitted one line per pruned repository and no other output, so a run
  that found no orphans was byte-for-byte identical to a run that never
  reached the reporting step at all. On the one subcommand whose job is
  deleting directories, silence is the answer a user cannot safely interpret —
  it reads equally as "your clones are all accounted for" and as "the owner
  lookup quietly returned nothing". It now states the result and names the
  owner: `No prunable repositories found for <owner>.` JSON mode was already
  unambiguous (it emits `[]`) and is unchanged; a test pins both.

- **A new MCP test that could only pass on Unix.** `TestFileResourceReportsUnreadableFile`
  made a file unreadable with `chmod 0o000` and asserted the read failed. On
  Windows `os.Chmod` only toggles the read-only attribute, which does not stop a
  read, so the file stayed readable and the assertion failed on
  `windows-latest` while passing on macOS and Linux. The open-failure branch is
  now covered through the `openResource` seam, which behaves identically on
  every platform, and the real-filesystem permission check is kept — and skipped
  on Windows with the reason — as proof the seam stands in for something that
  actually happens.

## [0.0.23] — 2026-08-18

### Changed

- **`google/go-github` upgraded v74 → v90**, sixteen major versions in one step.
  The surface corral uses is small — twelve symbols in a single non-test file —
  so a staged walk through each major would have been ceremony rather than
  safety. Two breaking changes had to be adapted:
  - `gh.NewClient` is now a variadic options constructor returning an error,
    and `WithAuthToken` moved from a chained client method to a
    `ClientOptionsFunc`.
  - `Client.BaseURL` is a read-only accessor; the base URL is set at
    construction through the `WithURLs` option. This only affected the test
    client.

### Added

- **Field-mapping tests covering every value corral reads from go-github**,
  decoded from a realistic API payload through go-github's own struct tags.
  Sixteen majors of a generated API client is exactly where a renamed JSON tag
  starts silently yielding zero values, and most such regressions would not
  fail a build: corral would simply report every repository as language
  "Other", visibility "Public", or with a zero `pushed_at` — which disables
  smart-sync by making every repository look never-synced. A full sync of
  everything looks like working software, so this needed an explicit
  assertion rather than an end-to-end smoke test. Confirmed to fail against a
  simulated mapping regression.

## [0.0.22] — 2026-08-18

### Fixed

- **The MCP registry publish reported success while publishing nothing.** The
  step was gated on an `MCP_REGISTRY_TOKEN` secret, but it authenticates with
  `mcp-publisher login github-oidc`, which uses the GitHub Actions OIDC token
  the job already holds via `id-token: write` and needs no secret at all. With
  the secret unset the step took its skip branch and exited 0, so the registry
  entry stayed at 0.0.13 through v0.0.21 — including the release where the
  publisher itself was finally working. Gate removed.

## [0.0.21] — 2026-08-18

Usability release. The v0.0.20 work made corral safe; this makes it
configurable.

### Fixed

- **28 of 31 flags were unreachable from the commands that consumed them.**
  `plan`, `prune` and `profile` all build their options from the same variables
  as the root command, but the flags were registered on the root command only:

```console
$ corralctl plan acme --limit 5
unknown flag: --limit
```

  So `corralctl plan` always ran at limit=1000, concurrency=1, visibility=all —
  unconfigurable and unstated. The fetch/filter and clone/sync groups are now
  shared flag sets registered on each command that acts on them. `prune`
  deliberately gets only the fetch group, since it removes clones and never
  creates one.

- **The config file covered 5 settings of 31, and only `corralctl profile` read
  it.** Settings are now keyed by flag name — `"concurrency": 8` is exactly
  `--concurrency 8` — so the file covers the whole surface and picks up new
  flags automatically, and it applies to every command. Precedence, highest
  first: an explicit flag, the selected profile, the defaults block, the flag's
  own default. Configs written before this release keep working: the old
  snake_case profile fields are still parsed.
- **A mistyped setting used to be ignored silently.** An unknown key is now an
  error naming the key, because a setting the user believes took effect and did
  not is worse than one that fails. A key naming a flag owned by a *different*
  command is not an error — one file serves the whole CLI.
- **Config values were validated differently from typed ones.** A profile's
  settings went through a hand-written allow-list covering five fields. Every
  value now goes through the flag's own parser and the shared
  `validateCommonFlags()`, so `"protocol": "carrier-pigeon"` is rejected with
  the same message as `--protocol carrier-pigeon`. `plan`, `prune` and
  `profile` run that validation too; previously a bad value reached the engine,
  which printed an error and terminated the process.
- **`--concurrency` defaulted to 1**, so the documented concurrency feature was
  off unless asked for and the README's "10x-50x faster" claim rested entirely
  on `pushed_at` caching. It now sizes from the host, bounded to 4–8.
- **`go install` produced a binary named `corral`, not `corralctl`**, because
  the module basename is `corral`. `main.go` moved to `cmd/corralctl/`. This is
  the same repo-vs-binary mismatch that makes mise's `ubi:` backend install an
  unusable `corral` binary; `github:` is the backend that works.
- **The README advertised "Homebrew (macOS / Linux)"** while shipping a cask,
  which is a macOS-only mechanism — `brew install` on Linux refuses it. The
  README now says macOS and points Linux users at the .deb/.rpm packages and
  tarballs from the same release. (The cask stays: goreleaser has deprecated
  `brews:`.)

### Changed

- **MCP tool responses are bounded.** `corral_list_repos` and
  `corral_workspace_index` returned every match, indented, at ~526 bytes per
  repository: ~55,000 tokens for 500 repositories against a 25,000-token client
  budget, i.e. over budget from roughly 190 repositories. Both now page
  (`limit`, `offset`, `next_offset`; default 50, max 200) and default to a
  concise projection, with `response_format: "detailed"` for the full entry.
  Measured on a synthetic 500-repository workspace: **~55,000 tokens → ~1,957**.
- `corral_workspace_index`'s description no longer invites the most expensive
  call it can make; it points at `corral_list_repos` for filtered work.
- `Index.Truncated` is finally surfaced in tool payloads. It was set when a
  workspace exceeded the scan cap and never reported, so an over-cap workspace
  looked complete to the caller.
- `corral_list_repos` renames `count` to `total_matched`. With a page window a
  bare count is ambiguous between matched and returned.

### Added

- `corralctl config --init` writes a commented starter config documenting the
  real flag surface, and refuses to overwrite an existing file.
- `corralctl config --explain` reports each effective setting and where it came
  from. A layered config is only debuggable if you can ask it why a value is
  what it is.

## [0.0.20] — 2026-08-17

Safety release. Everything below was found by an audit of the v0.0.19 tree;
several of these were reachable from a single mistyped argument.

### Fixed

- **The sync sidecar no longer dirties every clone.** `.corral-state.json` was
  written into each clone's working tree, so `git status` reported every
  corral-managed repository as modified. Because `corralctl status`,
  `corralctl prune` and the MCP delete tool all refuse to act on a repository
  with local changes, `prune` could never prune anything and `status` reported
  every repo dirty. The sidecar now lives at `<gitdir>/corral-state.json`,
  which is outside the working tree by construction. The old location is still
  read, so existing clones keep their smart-sync state, and it is removed on
  the first write.
- **A typo'd subcommand no longer starts a live run.** `corralctl statuss` was
  a valid invocation meaning "owner=statuss" and began fetching from GitHub and
  cloning into `$HOME/Code`. Arguments within edit distance 2 of a real
  subcommand are now rejected with a suggestion; `corralctl [flags] -- <owner>`
  forces the owner reading.
- **Positional arguments no longer swallow `base_dir`.** Ten ordinary directory
  names — `forks`, `stars`, `name`, `public`, `private`, `templates` and others
  — were consumed as filter keywords, and the target directory silently fell
  back to `$HOME/Code`. Repository type and sort are now `--type` and `--sort`,
  and the positional grammar is the documented `<owner> [base_dir] [limit]`.
- **The preflight confirmation is no longer a no-op off-TTY.** It returned true
  whenever stdin was not a terminal, so it protected nobody in scripts, pipes,
  cron or CI. Creating a new target directory without a TTY now refuses, with a
  non-zero exit so callers can tell "did nothing" from "succeeded".
- **Files in subdirectories are readable over MCP.** The file resource used RFC
  6570 simple expansion, which does not match `/`, so nothing below a
  repository's top level resolved at all.
- **MCP file reads no longer expose credentials.** `.git` was hidden from the
  tree listing but not the file reader, so `.git/config` — and `.env`, `.npmrc`,
  private keys — were readable. Now denied, alongside `.ssh`, `.aws` and
  `.gnupg`.
- **A workspace root that is itself a repository no longer collapses the
  index.** The scan matched the root, appended it as the only entry and aborted,
  and `corral_delete_repo` could then resolve that entry back to the root.
- **Detached-HEAD commits block deletion.** The guard counted
  `rev-list --branches`, which covers `refs/heads/**` only, so work committed in
  detached HEAD was invisible and the delete proceeded. Widened to `--all`.
- **Gitignored content blocks deletion.** `git status --porcelain` excludes
  ignored files, so local `.env` files and databases — the least recoverable
  content in a clone — were destroyed silently.
- **Submodules with unpushed commits block deletion.**
- **`corralctl prune` refuses a truncated upstream listing.** It compared
  against at most `--limit` repositories, so for an owner with more than that,
  every repository past the cap looked like an orphan and was deleted.
- **Non-clone directories are no longer relocated.** Legacy migration treated a
  matching *name* as sufficient grounds for `os.Rename`, so an unrelated folder
  sharing a name with one of the owner's repositories was moved — unprompted,
  and invisible in `--dry-run`. Migration now requires a `.git` directory and a
  matching origin remote.
- **Errors print once.** Cobra printed them and then `ExecuteContext` printed
  them again, inside a full usage dump: 52 lines with the message duplicated at
  both ends, now 3.
- **A malformed `--layout` fails immediately** rather than after a full
  paginated GitHub fetch.
- **`server.json` is published.** Nothing shipped it, so the MCP registry entry
  sat at 0.0.13 across five releases, advertising a stale image tag. The release
  workflow now publishes it and fails if the file and the tag disagree.

### Changed

- **MCP tool annotations are set.** mcp-go's zero value serialises as
  `destructiveHint: true`, so all five read-only tools advertised themselves as
  destructive — and `corral_delete_repo` carried the identical annotation,
  making the signal worthless. Clients use these to decide whether to
  auto-approve, so reads were paying a confirmation tax while deletion gave no
  warning.
- **The MCP server sends `instructions`**, describing the on-disk layout, which
  tool to start with, and whether writes are enabled.
- Resource subscriptions are no longer advertised. The capability was announced
  and never implemented, so a subscribing client waited forever.
- Go toolchain 1.26.1 → 1.26.6 in `go.mod` and all four workflows.
- `mcp.json` replaced by `examples/mcp-client-config.json`. It was stale at
  0.0.8, invalid against the schema it declared, and used the filename
  convention of a *client* config — so copying it into `.cursor/mcp.json`
  produced a non-functional file.

### Added

- Machine-readable SPDX SBOMs per release archive. `SBOM.md` was
  hand-maintained and had already drifted, omitting `mcp-go` — a direct
  dependency powering the entire MCP server.
- A keyless cosign Sigstore bundle over `checksums.txt`
  (`checksums.txt.sigstore.json`), attached as a release asset, so a consumer
  who downloads a tarball has something next to it to verify against. Until now
  SLSA provenance lived only in GitHub's attestation store and the cosign
  signatures covered only the OCI images — neither is a release asset.
  Verify with `cosign verify-blob --bundle checksums.txt.sigstore.json ...`
  (see `.goreleaser.yaml` for the full command). Note this is the modern bundle
  format rather than a separate `.sig`/`.pem` pair, because cosign v3 removed
  `--output-signature`/`--output-certificate` from `sign-blob`; whether OpenSSF
  Scorecard's Signed-Releases check credits a `.sigstore.json` bundle has not
  been verified.
- `go test -race -shuffle=on`, fixed shuffle seeds, and `govulncheck` in CI.
- **Seam-binding tests.** The suite reported 99.8% coverage with seven packages
  at 100%, yet 18 of 33 injected mutants survived — every one a default
  indirection binding. Replacing `main`'s `executeContext` with a no-op turned
  the whole binary into a program that does nothing and the suite stayed green.
  Four tests now pin 30 seams to their production implementations.

### Security

- The two MCP fixes above are a pair: repairing the `{+path}` routing without
  the denylist would have converted an unreachable resource into a working
  credential-exfiltration primitive for any prompt-injected agent. Verified
  locally — with routing fixed and no denylist, reading `.git/config` returned a
  token.

## [0.0.19] — 2026-08-16

### Changed

- Dependency refresh: `github.com/mark3labs/mcp-go` 0.57.0 → 0.58.0 and
  `golang.org/x/sys` 0.46.0 → 0.47.0.
- Pinned GitHub Actions refreshed, including `github/codeql-action/upload-sarif`
  to v4.37.7 and `hadolint/hadolint-action` to v3.4.0. Dependabot now groups
  `github-actions` updates into a single pull request.

### Fixed

- The Dockerfile runtime user is created with an explicit numeric uid/gid
  (`65532:65532`) so Kubernetes `runAsNonRoot` can verify the container is not
  root, and hadolint 2.15.0's DL3066 is satisfied.
- `server.json` now tracks the released version. It had been stale at 0.0.13
  since that release, so the MCP registry entry advertised an outdated
  `ghcr.io/sebastienrousseau/corral:0.0.13` image tag.

## [0.0.18] — 2026-08-02

### Changed

- Release container tooling now uses the Node.js 24-compatible Docker QEMU,
  Buildx, and registry login actions pinned to immutable release commits.

## [0.0.17] — 2026-08-01

### Added

- Native macOS Finder Tags for repository lifecycle, visibility, ecosystem,
  ownership, and repository type while preserving user-managed tags.
- Canonical `Public`, `Private`, `Forks`, and `Work` collection folders.

### Changed

- The default layout now uses Finder-facing ecosystem buckets such as `Go`,
  `Rust`, `Python`, and `Web`. Forks are separated under `Forks` and archived
  repositories are included by default so they can be tagged `On Hold`.

### Fixed

- Repositories whose names end in `.github.io` are always organized under the
  `Web` bucket, regardless of GitHub's detected primary language.
- Repository discovery reports every duplicate clone location instead of
  silently retaining whichever matching remote was encountered first.
- Dry runs no longer perform legacy migrations, case normalization, collection
  creation, or empty-folder cleanup.

### Performance

- Local discovery prunes dependency, build, cache, and virtual-environment
  trees, reducing a 185-repository layout audit from roughly 90 seconds to
  about 2.5 seconds on the reference workspace.

## [0.0.16] — 2026-08-01

### Fixed

- Case-only path aliases on case-insensitive filesystems no longer produce
  false target-collision errors. Corral now compares filesystem identity before
  deciding whether an existing clone and desired target are distinct.

## [0.0.15] — 2026-08-01

### Fixed

- Homebrew cask updates now open pull requests against the protected tap.
- AUR availability no longer blocks GitHub artifacts, checksums, container
  images, or build-provenance attestations.

## [0.0.14] — 2026-08-01

Security hardening, operational resilience, and complete unit coverage.

### Added

- Native `make install` support, installing `corralctl` under
  `~/.local/bin` by default with `PREFIX` and `DESTDIR` overrides.
- Direct mise installation through the GitHub release backend.
- Bounded repository discovery and MCP indexing, cancellation-aware git
  execution, mutation audit durability, and stricter workspace containment.
- Full tests for command, engine, git, GitHub, MCP, TUI, and entry-point paths,
  bringing project statement coverage to 100%.

### Security

- Repository paths, clone URLs, redirects, response bodies, git output, audit
  records, and concurrent work are now validated or explicitly bounded.
- Unsafe Git transports, credential-bearing URLs, symlink escapes, ambiguous
  remotes, insecure API origins, and option-like repository arguments fail
  closed before network or filesystem mutation.
- Release tags are verified as semantic versions pointing at commits on
  `main`, and release source is tested before packaging.

### Maintenance

- GitHub Actions and Go dependencies were updated to their current pinned
  releases.
- Governance, assurance-case, DCO, SPDX, and fuzzing coverage were expanded.

### Governance

- **Per-file SPDX headers** — every `.go` file now carries
  `SPDX-FileCopyrightText` and `SPDX-License-Identifier: GPL-3.0-only`
  headers at the top (after any `//go:build` constraint). Applied via
  a one-shot codegen tool committed at `scripts/spdx_sweep.go`, safe
  to re-run on new files. Satisfies CII Best Practices Silver
  `copyright_per_file` and `license_per_file` criteria.
- **DCO enforcement** — every PR commit must carry a matching
  `Signed-off-by:` trailer, checked by a new
  `.github/workflows/dco.yml`. Contributor flow (`git commit -s`,
  `git rebase --signoff`) documented in `CONTRIBUTING.md`. Satisfies
  the CII Best Practices Silver `dco` criterion.
- **Formal assurance case** at `docs/security-model.md` — trust
  boundaries, security claims C1–C5 with linked source evidence,
  threats considered vs out of scope, assumptions, and compensating
  controls for the single-maintainer bus factor. Satisfies CII Silver
  `assurance_case` and OSPS Baseline `OSPS-SA-03.02`.
- **`MAINTAINERS.md`** cataloguing every load-bearing external
  service (repo, ghcr.io, Homebrew tap, AUR, MCP Registry, docs DNS,
  SSH signing key, Sigstore) with the specific configuration file a
  successor must edit, plus voluntary hand-off, community-fork, and
  emergency compromise procedures. Referenced from `GOVERNANCE.md`.

### Changed

- `GOVERNANCE.md` succession section now points at `MAINTAINERS.md`
  for the detailed catalogue and at `docs/security-model.md` for the
  assurance-case perspective, so hand-over context is not tribal.
- `.bestpractices.json` refined: `dco` and `assurance_case` (both
  Silver) flipped to Met with evidence links; `bus_factor`,
  `two_person_review`, `contributors_unassociated` remain honestly
  Unmet with strengthened compensating-controls justifications rather
  than misrepresenting the solo-maintainer reality.

### Dependencies

- Bumped 10 indirect dependencies to latest: `go-udiff`,
  `bits-and-blooms/bitset`, `charmbracelet/x/exp/golden`,
  `cpuguy83/go-md2man/v2`, `dlclark/regexp2`, `rogpeppe/go-internal`,
  `sahilm/fuzzy`, `golang.org/x/exp`, `golang.org/x/mod`,
  `golang.org/x/tools`, plus direct bumps of `google/jsonschema-go` and
  `spf13/cast`. Full test suite green (unit + `-race`).

## [0.0.13] — 2026-07-01

Preflight visibility + real-world sync robustness.

### Fixed

- **Empty upstream repositories no longer surface as sync errors.**
  When a GitHub repo is created but never pushed to, its local clone
  has an unborn HEAD and `git pull` bails with `no such ref was fetched`.
  Corral now detects that state locally via a cheap
  `git rev-parse --verify HEAD^{commit}` before calling pull and returns
  `SKIP: empty repository (no commits yet)` instead of `ERROR`.
  Verified against six real cases on `sebastienrousseau` — all now
  clean-skip instead of erroring at the tail of the run.

### Added

- **Preflight banner + confirmation** in front of every non-interactive
  run. Prints `Owner: <owner>` and `Target: <absolute base_dir>` so an
  arg typo like `corralctl i sebastienrousseau` (owner=`i`,
  base_dir=`sebastienrousseau`) is visible before any GitHub API call
  or clone. When the base directory does not yet exist and stdin is a
  TTY, additionally prompts `Continue? [y/N]` and aborts on anything
  other than `y` / `yes`. Skipped when `--yes` / `-y` is passed, when
  `--dry-run` is set (no side effects to warn about), and in
  `--interactive` mode (the TUI has its own /exit confirmation).
- **`internal/git.IsEmpty(targetDir)`** helper — a cheap local
  `git rev-parse --verify HEAD^{commit}` check that the engine now
  calls before every pull. Exposed for reuse.

### Stats

- 7 packages, `-race -count=1` green across Ubuntu + macOS + Windows.
- Doc coverage: 64/64 (100 %).
- Adds 5 new tests (2 engine, 3 git) + tightens the shared
  `withGitPullStub` helper so pre-v0.0.13 tests continue to exercise
  the pull path.

## [0.0.12] — 2026-07-01

Write tools + prompts + container security scanning.

### Added

- **Three MCP write tools**, gated behind `--enable-mutations`:
  - **`corral_sync_repo`** — runs `git pull --rebase --autostash` against
    one clone. Reuses the existing non-interactive git environment and
    smart-sync sidecar semantics.
  - **`corral_clone_repo`** — clones a URL into a caller-provided
    target path relative to the sandbox root. Supports optional
    `depth` / `blobless`. Refuses when the target already exists or
    escapes the sandbox.
  - **`corral_delete_repo`** — removes a clone. Additionally gated by
    `--enable-destructive-mutations`. Refuses when uncommitted
    changes exist, unpushed commits exist, or the target is not a git
    repository.
- **Mutation audit log** — every mutation attempt (successful or
  refused) is appended as a JSONL record to
  `$XDG_STATE_HOME/corral/mutations.log` (or
  `~/.local/state/corral/mutations.log` per XDG spec) capturing
  timestamp, tool, target, args, result, and any error message.
  Path is overridable with `--audit-log`.
- **Two MCP prompts**:
  - **`explain_workspace`** — pre-canned instructions asking the agent
    to survey the workspace via read-only tools and produce a
    human-readable summary.
  - **`identify_stale_repos`** — pre-canned instructions asking the
    agent to find clones whose `.corral-state.json` says they haven't
    been synced in more than `threshold_days` days (default 30).
- **Container security workflow** at `.github/workflows/container-scan.yml`:
  - **hadolint** static-lints the Dockerfile on every PR that touches
    it; results uploaded as SARIF to the Code Scanning surface.
  - **Trivy** CVE-scans the published multi-arch OCI image after each
    release; also uploaded as SARIF. Both jobs are advisory
    initially (findings do not block the merge/release).
- **OpenSSF Best Practices Passing badge earned** (project #13455). All 67
  Passing-tier criteria answered via `.bestpractices.json` and accepted
  by the badge app. Badge is displayed in the README badge row.

### Changed

- **MCP server** advertises `prompts` capability. `server.json`
  updated to reflect the new capability + tool inventory.

### Stats

- 7 packages, `-race -count=1` green.
- Doc coverage: 63/63 (100 %).
- `internal/mcp` gains 15 new tests covering mutation happy paths,
  refusal cascades, and the audit log.

## [0.0.11] — 2026-07-01

Supply-chain hardening + coverage lifts.

### Added

- **SLSA v1.0 build provenance for every release artifact.**
  `actions/attest-build-provenance` runs after goreleaser and attests
  the contents of `dist/checksums.txt` — so every `.tar.gz`, `.deb`,
  `.rpm`, and the checksums file itself carries a cryptographic
  attestation that binds it to this exact commit and workflow run.
  Users verify with `gh attestation verify <file> --owner sebastienrousseau`.
- **Keyless cosign signing of Docker images.** `docker_signs:` in
  `.goreleaser.yaml` signs both the per-arch images and the
  `docker_manifests:` fan-out to `:{version}` + `:latest`. Uses the
  Actions OIDC token — no long-lived signing key. Users verify with
  `cosign verify` against the workflow identity documented in the
  goreleaser config.

### Changed

- **OpenSSF Scorecard Signed-Releases check.** Both mechanisms above
  feed the check; expect a jump from 0/10 → 10/10 on the next scan.
- **Test coverage** for the two remaining gaps flagged in the v0.0.10
  post-release audit:
  - `cmd/mcp.go` `runMCP`: 0 % → 90 % (all validation, wiring, and
    error-propagation paths).
  - `internal/github` `matchesFilters`: 55.9 % → 100 % (17 subtests
    covering every `opts.Type` branch — sources / forks / archived /
    mirrors / templates / sponsored / public / private / unknown).
  - Project total: 88.9 % → 90.2 %.

## [0.0.10] — 2026-07-01

MCP hardening pass — four v0 quality issues surfaced by post-release
review, all closed in one PR.

### Fixed

- **Nested-namespace URI resolution.** `corral://repo/{owner}/{name}/…`
  now resolves when `{owner}` matches **any** namespace segment in the
  origin URL, not only the direct parent. Self-hosted GitLab / Gitea
  layouts like `https://git.example.com/parent/subgroup/team/repo.git`
  are queryable via `parent`, `subgroup`, *or* `team` as the owner
  argument. `parseOwnerFromURL` return type changed from `string` to
  `[]string` accordingly (internal, non-breaking to MCP clients).
- **Silent git diagnostics.** `currentBranch` and `readState` used to
  swallow errors, hiding detached-HEAD, corrupted-refs, and
  permission-denied cases behind an empty-string result. Both now log
  to `stderr` (never `stdout` — that's the JSON-RPC protocol stream)
  with the repo path and underlying error, while preserving the same
  return contract so tool results stay backward compatible.
- **Docker permission failures under strict host mounts.** The README
  Docker snippet now includes `--user 1000:1000` (documented as "replace
  with `$(id -u):$(id -g)`") plus notes on the read-only `:ro` mount
  and the `--root /workspace` sandbox. Without this, the containerised
  scanner ran as a system UID and hit `permission denied` on any
  workspace directory made group- or user-private on the host.

### Changed

- **In-memory scan cache with a 5-second TTL.** `Server.scan()` now
  amortises filesystem walks across a burst of tool/resource calls in
  a single client session — critical for workspaces with hundreds of
  clones where an agent typically fires 5–10 tool calls in quick
  succession. Cache is invalidated after `scanTTL` (5s) so a
  just-cloned repo appears on the next call the agent makes.
  `invalidateScanCache()` gives tests deterministic control without
  needing time.Sleep.

## [0.0.9] — 2026-07-01

Docker distribution + MCP Registry submission.

### Added

- **Docker image published to `ghcr.io/sebastienrousseau/corral`** on
  every release. Multi-arch (linux/amd64 + linux/arm64) with the
  `io.modelcontextprotocol.server.name=io.github.sebastienrousseau/corral`
  ownership label required by the MCP Registry for OCI verification.
  Tags: `:<version>` (e.g. `:0.0.9`) and `:latest`.
- **`server.json`** at the repo root — the manifest consumed by the
  official `mcp-publisher` CLI (schema `2025-12-11`). Registers Corral
  in the MCP Registry under `io.github.sebastienrousseau/corral`.
- **README install-via-Docker snippet** for editors that cannot easily
  install a Go binary but can shell out to `docker run`.
- **`corral_find_repo` and resource-URI resolution now consult the
  remote origin URL**, so `corral://repo/{owner}/{name}/…` works when
  `{owner}` matches the GitHub org from `.git/config`'s origin URL —
  not only the layout's visibility directory. New
  `TestResolveURIRepoWithOwner` covers both HTTPS and SSH remote URL
  forms.

### Changed

- **`.goreleaser.yaml`** gains `dockers:` and `docker_manifests:`
  sections. `.github/workflows/release.yml` gains `packages: write`
  permission and SHA-pinned `docker/{login,setup-buildx,setup-qemu}-action`
  steps so goreleaser can push to ghcr.io during the release job.
- **`mcp.json` removed** — it was a speculative artifact that the
  registry does not consume. `server.json` is the canonical manifest.

## [0.0.8] — 2026-07-01

The MCP release. Corral becomes the canonical local index for AI coding
agents, alongside cron-grade cancellation visibility, a docs migration
to native GitHub Pages publishing on a custom domain, and every
GitHub-owned Action SHA-pinned to close 7 open OpenSSF Scorecard alerts.

### Added

- **`corralctl mcp` subcommand** — a Model Context Protocol server on
  stdio that exposes the local Corral-organised workspace to AI coding
  agents (Claude Code, Cursor, Cline, Codex CLI, Aider). Read-only in
  v0; ships five tools (`corral_list_repos`, `corral_find_repo`,
  `corral_get_repo_metadata`, `corral_status_summary`,
  `corral_workspace_index`) and four resources
  (`corral://workspace/index`, `corral://repo/{owner}/{name}/state`,
  `corral://repo/{owner}/{name}/tree`,
  `corral://repo/{owner}/{name}/file/{path}`). Sandboxes to a
  configurable `--root` (defaults to `--base-dir`); the file resource
  is bounded at 1 MiB with path-traversal defence canonicalising both
  the root and the candidate via `EvalSymlinks`. Reserved
  `--enable-mutations` flag is a placeholder for the Phase-3 write
  tools planned in v0.0.9.
- **`mcp.json` registry manifest** at the repo root for submission to
  `registry.modelcontextprotocol.io`.
- **Cancellation visibility for scripted callers.** When a run is
  interrupted by SIGINT/SIGTERM, the JSON output payload now carries
  `summary.canceled: true`, NDJSON emits a terminal
  `{"action":"CANCELED",...}` record, and the non-TTY text path logs a
  single `operation canceled (…)` line. The interactive TUI path stays
  silent (no regression of the existing UX). Exit code on cancellation
  is now `130` (POSIX 128+SIGINT) instead of `0`, so scripts can
  distinguish an aborted run from a clean one.

### Changed

- **Docs site** now publishes via the native GitHub Pages workflow
  (`actions/upload-pages-artifact` + `actions/deploy-pages`) instead of
  `peaceiris/actions-gh-pages`. The legacy `gh-pages` branch has been
  deleted.
- **Documentation URL** moved to <https://doc.corrallib.com> with HTTPS
  enforced via Let's Encrypt-issued cert.
- **Orphan detection is skipped on cancellation.** A mid-run abort can
  leave the local tree in a partial state where orphan reporting would
  be misleading.

### Security

- **All GitHub-owned Actions are now SHA-pinned** in `ci.yml` and
  `docs.yml`, closing the 7 open `PinnedDependenciesID` OpenSSF
  Scorecard / CodeQL alerts (#11, #12, #17, #21, #22, #23, #24).
  Convention matches `release.yml` and `scorecard.yml`: immutable SHA
  followed by `# vX.Y.Z` comment.

### Stats

- 7 packages, 100 % doc coverage (56 / 56 exported symbols).
- `internal/mcp` ships at 88.4 % statement coverage with 26 new tests
  covering scan / find / SafePath traversal defence / every tool and
  every resource.

## [0.0.7] — 2026-06-30

The first release after the binary rename to `corralctl`. Smart sync,
interactive TUI, `exec` subcommand, layout templating, and a complete
cron-safety overhaul.

### Added

- **Smart sync** — every clone now carries a `.corral-state.json` sidecar
  recording the last-observed upstream `pushed_at`. Subsequent runs skip
  the `git pull` round-trip when nothing has changed upstream, delivering
  10×–50× faster syncs on read-mostly workspaces.
- **`--force-sync`** flag to bypass the sidecar cache and pull regardless.
- **`--ignore-submodule-failures`** flag — with `--recurse-submodules`,
  swallow submodule update errors so a single inaccessible nested repo
  doesn't block the parent sync.
- **`--layout`** flag — text/template path renderer with vars `{{.Owner}}`,
  `{{.Name}}`, `{{.Visibility}}`, `{{.Language}}`, `{{.Fork}}`,
  `{{.Archived}}`. Default preserves `Visibility/Language/Name`.
- **`corralctl exec`** — concurrent batch executor for arbitrary shell
  commands across all (or a filtered subset of) cloned repos. Supports
  `--languages`, `--exclude-languages`, `--visibility`, `--concurrency`,
  and `--dry-run`.
- **Interactive TUI selector** (`--select`) with slash commands
  (`/help`, `/exit`, `/all`, `/none`, `/sort name|language|visibility`,
  `/sort public|private`, `/sort <language>`), Tab autocomplete,
  `topic:` / `language:` search queries, default-select-all, brand
  footer, and AltScreen mode (no scrollback pollution).
- **Concurrent GitHub API pagination** — pages 2…N are fetched in
  parallel (max 5 in-flight) once the first response advertises
  `resp.LastPage`. Sequential fallback for endpoints that don't report
  it. Substantial speed-up on accounts/orgs with hundreds of repos.
- **`git` binary pre-resolution** — `exec.LookPath("git")` runs once at
  startup; a missing `git` exits 1 with a clear error instead of failing
  mid-clone with a noisier message.
- **Subprocess-free orphan detection** — `RemoteOriginFromConfig` parses
  `.git/config` directly, ~5–15 ms saved per repo over spawning
  `git remote get-url origin`.
- **Documentation coverage CI gate** at 100 % (40 / 40 exported symbols)
  via `scripts/doc_coverage.go`.
- **GitHub Pages site** (`https://sebastienrousseau.github.io/corral/`)
  generated from `scripts/generate_docs.go` and deployed via
  `peaceiris/actions-gh-pages` on every push to `main`.
- **Animated terminal demo** (`demo.gif`) embedded in the README.
- **README architecture diagram** restored (mermaid) covering the full
  flow from API fetch through worker pool to summary.
- **CHANGELOG.md** — this file.

### Changed

- **One-time language-directory case normalisation** — on case-insensitive
  filesystems (APFS, HFS+, NTFS), pre-existing title-case folders like
  `Public/JavaScript/` are renamed to the documented lowercase form
  (`Public/javascript/`) on the next run. Unrelated dirs (e.g.
  `Public/Configurations/`) are untouched. Idempotent.
- **Strict non-interactive `git` environment** — every clone/pull now
  sets `GIT_TERMINAL_PROMPT=0`, `GIT_ASKPASS=/bin/true`,
  `SSH_ASKPASS=/bin/true`, `GCM_INTERACTIVE=Never`, and the rebase replay
  overrides `commit.gpgsign=false` + `gpg.format=openpgp`. Cron jobs can
  no longer hang on a credential prompt, SSH passphrase, or GPG/SSH
  signing pinentry, even when the user has `commit.gpgsign=true` set
  globally.
- **Version is now `-ldflags` injected** in both `Makefile` (via
  `git describe --tags --always --dirty`) and `.goreleaser.yaml`, into
  both `cmd.Version` *and* `internal/tui.Version`. The hard-coded
  fallback is now `"dev"` so an un-injected build is obvious instead of
  pretending to be `0.0.6`.
- **README rewritten** to a flatter, scannable layout (Quick Start →
  Features → Architecture → TUI → Layouts → Smart Sync → Exec → Flags →
  Examples → Troubleshooting → FAQ).
- **`Pull` signature** is now `Pull(ctx, dir, PullOptions)` instead of
  `Pull(ctx, dir, recurseSubmodules bool)`. **Breaking** for direct
  callers of `internal/git`; the engine layer is unaffected.
- **`internal/github.Repo`** carries a `PushedAt time.Time` field
  populated from the API response.
- **Default binary name** is `corralctl` (was `corral`, renamed in v0.0.6
  to avoid clashing with the `corral` formula in `homebrew-core`).
  Project name and import path are unchanged.
- **SBOM** refreshed: `go-github` v60 → v74 (matches `go.mod`); removed
  stale `golang.org/x/oauth2` reference (auth uses go-github's
  `WithAuthToken` helper now); Go toolchain pin 1.21 → 1.26.

### Fixed

- **`.corral-state.json` and `public/index.html` leaks** — both were
  accidentally tracked in version control. Now in `.gitignore`.
- **README absolute filesystem links** (`file:///Users/seb/...`) replaced
  with relative paths.
- **`runExecCommands` test coverage** lifted from 0 % to 91 % — the
  flagship `exec` path is now exercised under the race detector,
  including success / non-zero exit / pre-cancelled context / empty
  input / no-matching-repos branches.
- **`tui.go:57`** double-slash comment typo (`// // Init …`).
- **Layout `--orphans` walk** now uses `.git/config` parsing instead of
  per-repo `git remote get-url origin` subprocess spawns.

### Security

- All commits and merge commits are cryptographically signed
  (ED25519 / GPG); CI verifies signatures.
- CI actions remain pinned to immutable SHAs.
- Dependency Review, CodeQL, OpenSSF Scorecard, and gosec checks gate
  every PR.

### Stats

- 6 packages, 88.9 % statement coverage (up from 86.2 % mid-cycle),
  100 % doc coverage.
- All tests green under `-race -count=1`.

[Unreleased]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.68...HEAD
[0.0.68]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.67...v0.0.68
[0.0.67]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.66...v0.0.67
[0.0.66]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.65...v0.0.66
[0.0.65]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.64...v0.0.65
[0.0.64]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.63...v0.0.64
[0.0.63]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.62...v0.0.63
[0.0.62]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.61...v0.0.62
[0.0.61]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.60...v0.0.61
[0.0.60]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.59...v0.0.60
[0.0.59]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.58...v0.0.59
[0.0.58]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.57...v0.0.58
[0.0.57]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.56...v0.0.57
[0.0.56]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.55...v0.0.56
[0.0.55]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.54...v0.0.55
[0.0.54]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.53...v0.0.54
[0.0.53]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.52...v0.0.53
[0.0.52]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.51...v0.0.52
[0.0.51]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.50...v0.0.51
[0.0.50]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.49...v0.0.50
[0.0.49]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.48...v0.0.49
[0.0.48]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.47...v0.0.48
[0.0.47]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.46...v0.0.47
[0.0.46]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.45...v0.0.46
[0.0.45]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.44...v0.0.45
[0.0.44]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.43...v0.0.44
[0.0.43]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.42...v0.0.43
[0.0.42]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.41...v0.0.42
[0.0.41]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.40...v0.0.41
[0.0.40]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.39...v0.0.40
[0.0.39]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.38...v0.0.39
[0.0.38]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.37...v0.0.38
[0.0.37]: https://github.com/sebastienrousseau/corralctl/compare/v0.0.36...v0.0.37
[0.0.36]: https://github.com/sebastienrousseau/corral/compare/v0.0.35...v0.0.36
[0.0.35]: https://github.com/sebastienrousseau/corral/compare/v0.0.34...v0.0.35
[0.0.34]: https://github.com/sebastienrousseau/corral/compare/v0.0.33...v0.0.34
[0.0.33]: https://github.com/sebastienrousseau/corral/compare/v0.0.32...v0.0.33
[0.0.32]: https://github.com/sebastienrousseau/corral/compare/v0.0.31...v0.0.32
[0.0.31]: https://github.com/sebastienrousseau/corral/compare/v0.0.30...v0.0.31
[0.0.30]: https://github.com/sebastienrousseau/corral/compare/v0.0.29...v0.0.30
[0.0.29]: https://github.com/sebastienrousseau/corral/compare/v0.0.28...v0.0.29
[0.0.28]: https://github.com/sebastienrousseau/corral/compare/v0.0.27...v0.0.28
[0.0.27]: https://github.com/sebastienrousseau/corral/compare/v0.0.26...v0.0.27
[0.0.26]: https://github.com/sebastienrousseau/corral/compare/v0.0.25...v0.0.26
[0.0.25]: https://github.com/sebastienrousseau/corral/compare/v0.0.24...v0.0.25
[0.0.24]: https://github.com/sebastienrousseau/corral/compare/v0.0.23...v0.0.24
[0.0.23]: https://github.com/sebastienrousseau/corral/compare/v0.0.22...v0.0.23
[0.0.22]: https://github.com/sebastienrousseau/corral/compare/v0.0.21...v0.0.22
[0.0.21]: https://github.com/sebastienrousseau/corral/compare/v0.0.20...v0.0.21
[0.0.20]: https://github.com/sebastienrousseau/corral/compare/v0.0.19...v0.0.20
[0.0.19]: https://github.com/sebastienrousseau/corral/compare/v0.0.18...v0.0.19
[0.0.18]: https://github.com/sebastienrousseau/corral/compare/v0.0.17...v0.0.18
[0.0.17]: https://github.com/sebastienrousseau/corral/compare/v0.0.16...v0.0.17
[0.0.16]: https://github.com/sebastienrousseau/corral/compare/v0.0.15...v0.0.16
[0.0.15]: https://github.com/sebastienrousseau/corral/compare/v0.0.14...v0.0.15
[0.0.14]: https://github.com/sebastienrousseau/corral/compare/v0.0.13...v0.0.14
[0.0.13]: https://github.com/sebastienrousseau/corral/compare/v0.0.12...v0.0.13
[0.0.12]: https://github.com/sebastienrousseau/corral/compare/v0.0.11...v0.0.12
[0.0.11]: https://github.com/sebastienrousseau/corral/compare/v0.0.10...v0.0.11
[0.0.10]: https://github.com/sebastienrousseau/corral/compare/v0.0.9...v0.0.10
[0.0.9]: https://github.com/sebastienrousseau/corral/compare/v0.0.8...v0.0.9
[0.0.8]: https://github.com/sebastienrousseau/corral/compare/v0.0.7...v0.0.8
[0.0.7]: https://github.com/sebastienrousseau/corral/compare/v0.0.6...v0.0.7
