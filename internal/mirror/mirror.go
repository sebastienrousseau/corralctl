// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

// Package mirror pushes a corral-organised tree out to other forges with
// parity semantics: every local branch and tag exists on the destination,
// and nothing else does. Local means refs/heads and refs/tags; a
// remote-tracking branch (origin/<name>) is not local, so it is neither
// pushed nor kept on the destination.
//
// It is the engine behind `corralctl sync`, and the successor to the
// standalone corral-sync tool, whose crawler, orchestrator and safety
// checks it carries over. It owns concurrency; the forge package creates
// repositories and the git package pushes, and neither of those knows it
// is being run in parallel.
//
// # What it refuses
//
// A repository is never pushed to the forge its origin lives on. corral
// clones from six forges, so the tree can hold a clone whose origin *is*
// a destination, and mirroring it back would run `git push --prune`
// against its own upstream — with a single-branch clone, that deletes
// every branch the local copy does not carry.
//
// A destination whose existing repository has the wrong visibility is an
// error, not a silent reuse: a private clone must not be pushed into a
// public repository that happens to share its name.
//
// Two local repositories with the same name — a fork beside the original,
// say — would converge on one destination path, and the second push would
// prune the first. Both are reported as errors on every destination and
// neither is pushed; the rest of the tree is unaffected.
package mirror

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sebastienrousseau/corralctl/internal/forge"
	"github.com/sebastienrousseau/corralctl/internal/git"
)

// Seams, so the orchestration is testable without a forge or a push.
var (
	isEmpty      = git.IsEmpty
	originURL    = git.RemoteOriginFromConfig
	ensureRemote = git.EnsureRemote
	pushMirror   = git.PushMirror
	hasBranch    = git.HasBranch
	localDefault = git.DefaultBranch
	pushRef      = git.PushRef
	pushExact    = git.PushMirrorExact
	staleOf      = git.StaleBranches
	localRefs    = git.LocalRefs
	remoteRefs   = git.RemoteRefs
)

// Repo is one local repository to mirror.
type Repo struct {
	// Name is the directory's basename, which becomes the repository
	// name on every destination.
	Name string
	// Path is the absolute path of the working tree.
	Path string
	// Private is the visibility the destination is created with. It is
	// false only when the source forge's visibility was recorded as
	// public and the directory does not say private; see Walk.
	Private bool
	// VisibilityKnown reports that the source forge's visibility was
	// recorded for this clone. When it is false, Private is true by
	// default rather than by evidence, which the wrong-visibility
	// refusal says so the user knows how to clear it.
	VisibilityKnown bool
	// Conflict, when set, says why this repository cannot be mirrored at
	// all: another repository in the tree would land at the same
	// destination path. It is reported on every destination and never
	// pushed, while the rest of the tree proceeds.
	Conflict string
}

// Destination is one forge to mirror into.
type Destination struct {
	// Name is the forge name — "gitlab", "codeberg" — and doubles as the
	// git remote name on every local clone. It is stable on purpose:
	// changing it would leave an orphan remote in every repository.
	Name string
	// Host is the forge's hostname, for the origin check.
	Host string
	// Owner is the user, group, organisation or workspace to mirror
	// under. Empty means the account the credential belongs to.
	Owner string
	// Target is the forge's receiving side.
	Target forge.Target
	// Options carry the credential and instance for every call.
	Options forge.TargetOptions
	// Protocol selects the push transport: "https" or "ssh".
	Protocol string
}

// Options configure one run.
type Options struct {
	// Repos are the local repositories to mirror, in order.
	Repos []Repo
	// Destinations are the forges to mirror into. Each repository visits
	// every destination in sequence; repositories run in parallel.
	Destinations []Destination
	// Concurrency is the number of repositories in flight at once.
	Concurrency int
	// Timeout bounds the work for one repository on one destination.
	Timeout time.Duration
	// DryRun reports what would happen without creating or pushing.
	DryRun bool
	// Exact makes each destination a replica of the local clone: branches
	// are forced as well as tags, every overwritten ref is reported, and
	// the destination's default branch follows the local one. A clone
	// with a branch behind its upstream is refused, since forcing it
	// would rewind the destination.
	Exact bool
	// Verify compares every branch and tag on the destination with the
	// local clone after the push, and fails the pair on any difference.
	Verify bool
	// Report receives every outcome as it happens. Optional.
	Report func(Result)
}

// Result is the outcome for one repository on one destination.
type Result struct {
	// Repo is the repository name; empty when the result concerns the
	// destination as a whole.
	Repo string `json:"repo,omitempty"`
	// Destination is the forge name.
	Destination string `json:"destination"`
	// Action is one of MIRROR, SKIP, DRY-RUN or ERROR.
	Action string `json:"action"`
	// Message says what happened, or why not.
	Message string `json:"message"`
	// URL is the push URL, when one was resolved.
	URL string `json:"url,omitempty"`
	// Created reports that this run created the destination repository.
	Created bool `json:"created,omitempty"`
}

// Action values.
const (
	ActionMirror = "MIRROR"
	ActionSkip   = "SKIP"
	ActionDryRun = "DRY-RUN"
	ActionError  = "ERROR"
	// ActionOK is a destination that passed sync --check.
	ActionOK = "OK"
)

// Summary counts a run.
type Summary struct {
	// Mirrored counts repository/destination pairs that were pushed, or
	// would have been on a dry run.
	Mirrored int `json:"mirrored"`
	// Skipped counts pairs deliberately not pushed: empty repositories,
	// and repositories whose origin is the destination.
	Skipped int `json:"skipped"`
	// Errors counts pairs that failed, plus destinations that could not
	// be used at all.
	Errors int `json:"errors"`
	// Checked counts destinations that passed sync --check.
	Checked int `json:"checked,omitempty"`
}

type counters struct {
	mirrored atomic.Int64
	skipped  atomic.Int64
	errors   atomic.Int64
	checked  atomic.Int64
	report   func(Result)
}

func (c *counters) emit(r Result) {
	switch r.Action {
	case ActionMirror, ActionDryRun:
		c.mirrored.Add(1)
	case ActionSkip:
		c.skipped.Add(1)
	case ActionError:
		c.errors.Add(1)
	case ActionOK:
		c.checked.Add(1)
	}
	if c.report != nil {
		c.report(r)
	}
}

// Run mirrors every repository into every destination and returns the
// counts. It never returns an error: every failure is a Result, so one
// repository cannot stop the others, and the caller decides the exit code
// from Summary.Errors.
func Run(ctx context.Context, opts Options) Summary {
	c := &counters{report: opts.Report}
	dests := resolveDestinations(ctx, opts, c)

	workers := opts.Concurrency
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan Repo)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := range jobs {
				processOne(ctx, r, dests, opts, c)
			}
		}()
	}
enqueue:
	for _, r := range opts.Repos {
		select {
		case <-ctx.Done():
			break enqueue
		case jobs <- r:
		}
	}
	close(jobs)
	wg.Wait()

	return Summary{
		Mirrored: int(c.mirrored.Load()),
		Skipped:  int(c.skipped.Load()),
		Errors:   int(c.errors.Load()),
	}
}

// resolved is a destination whose credential has been checked and whose
// owner is known.
type resolved struct {
	Destination
	login string
	brk   *breaker
}

// resolveDestinations asks each destination who the credential belongs
// to, once. A destination that cannot answer is reported and dropped, so
// a bad token costs one error rather than one per repository — and,
// unlike a failure discovered mid-run, it is reported before any push.
func resolveDestinations(ctx context.Context, opts Options, c *counters) []resolved {
	out := make([]resolved, 0, len(opts.Destinations))
	for _, d := range opts.Destinations {
		login, err := d.Target.Whoami(ctx, d.Options)
		if err != nil {
			c.emit(Result{Destination: d.Name, Action: ActionError, Message: "cannot authenticate: " + err.Error()})
			continue
		}
		d.Options.Login = login
		if d.Owner == "" {
			d.Owner = login
		}
		out = append(out, resolved{Destination: d, login: login, brk: &breaker{}})
	}
	return out
}

// processOne mirrors one repository into every destination in sequence.
// Destinations are sequential per repository so two pushes never contend
// on the same .git directory.
//
// The two read-only inspections run in dry-run mode as well, so a dry run
// previews exactly the decisions a real run makes.
func processOne(ctx context.Context, r Repo, dests []resolved, opts Options, c *counters) {
	// Run's enqueue select picks at random between a cancelled context and
	// an idle worker, so a repository can still be handed out after
	// cancellation; it is dropped here rather than sent to the forge.
	if ctx.Err() != nil {
		return
	}
	if r.Conflict != "" {
		for _, d := range dests {
			c.emit(Result{Repo: r.Name, Destination: d.Name, Action: ActionError, Message: r.Conflict})
		}
		return
	}
	if err := forge.ValidateRepoName(r.Name); err != nil {
		for _, d := range dests {
			c.emit(Result{Repo: r.Name, Destination: d.Name, Action: ActionError, Message: err.Error()})
		}
		return
	}
	if isEmpty(ctx, r.Path) {
		for _, d := range dests {
			c.emit(Result{Repo: r.Name, Destination: d.Name, Action: ActionSkip, Message: "empty repository (no commits yet)"})
		}
		return
	}
	// An unreadable origin is treated as no origin: the guard cannot
	// fire, and a repository that broken fails at the push with git's own
	// message rather than silently here.
	hosts := originHosts(ctx, r.Path)

	for _, d := range dests {
		mirrorTo(ctx, r, d, hosts, opts, c)
	}
}

// mirrorTo decides and, unless a guard says otherwise, runs one
// repository on one destination.
func mirrorTo(ctx context.Context, r Repo, d resolved, hosts []string, opts Options, c *counters) {
	if originOn(hosts, d.Host) {
		c.emit(Result{Repo: r.Name, Destination: d.Name, Action: ActionSkip,
			Message: "origin is on " + canonicalHost(d.Host) + "; a repository is not mirrored onto its own forge"})
		return
	}
	if cause, open := d.brk.tripped(); open {
		c.emit(notAttempted(r, d, cause))
		return
	}
	run := mirrorOne
	if opts.DryRun {
		run = previewOne
	}
	opCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
	res := run(opCtx, r, d, opts)
	cancel()
	if cause := d.brk.record(res); cause != "" {
		c.emit(Result{Destination: d.Name, Action: ActionError, Message: tripMessage(d, cause)})
	}
	c.emit(res)
}

// previewOne is a dry run of mirrorOne: it makes the same local checks and
// reads the destination, so whatever the real run would refuse is refused
// here too, and it creates, pushes and changes nothing.
func previewOne(ctx context.Context, r Repo, d resolved, opts Options) Result {
	fail := func(err error) Result {
		return Result{Repo: r.Name, Destination: d.Name, Action: ActionError, Message: err.Error()}
	}
	would := func(format string, args ...any) Result {
		return Result{Repo: r.Name, Destination: d.Name, Action: ActionDryRun, Message: fmt.Sprintf(format, args...)}
	}
	if opts.Exact {
		if err := refuseStale(ctx, r); err != nil {
			return fail(err)
		}
	}
	where := fmt.Sprintf("%s/%s (%s)", d.Owner, r.Name, visibilityWord(r.Private))
	lookup, ok := d.Target.(forge.RepoLookup)
	if !ok {
		return would("would ensure %s and %s; %s cannot be read without writing, so the destination was not checked", where, pushPlan(opts), d.Name)
	}
	remote, found, err := lookup.LookupRepo(ctx, d.Owner, r.Name, d.Options)
	switch {
	case err != nil:
		return fail(err)
	case !found:
		return would("would create %s and %s", where, pushPlan(opts))
	}
	if err := wrongVisibility(r, d, remote); err != nil {
		return fail(err)
	}
	return would("would %s into the existing %s", pushPlan(opts), where)
}

// wrongVisibility refuses an existing destination whose visibility differs
// from the clone's: pushing a private clone into a public repository leaks
// it, and the reverse hides what was public.
func wrongVisibility(r Repo, d resolved, remote forge.Remote) error {
	if remote.Private == r.Private {
		return nil
	}
	return fmt.Errorf("%s/%s exists with the wrong visibility (private=%t, local is private=%t); refusing to push into it%s",
		d.Owner, r.Name, remote.Private, r.Private, unknownVisibilityHint(r))
}

// visibilityWord is how a dry run names the visibility it would create.
func visibilityWord(private bool) string {
	if private {
		return "private"
	}
	return "public"
}

// pushPlan is how a dry run describes the push a real run would make.
func pushPlan(opts Options) string {
	plan := "push every local branch and tag"
	if opts.Exact {
		plan = "force every local branch and tag"
	}
	if opts.Verify {
		plan += ", then verify every ref"
	}
	return plan
}

// mirrorOne is the unit of work: ensure the destination repository,
// point a remote at it, push, and verify when asked.
func mirrorOne(ctx context.Context, r Repo, d resolved, opts Options) Result {
	fail := func(err error) Result {
		return Result{Repo: r.Name, Destination: d.Name, Action: ActionError, Message: err.Error()}
	}
	if opts.Exact {
		if err := refuseStale(ctx, r); err != nil {
			return fail(err)
		}
	}
	remote, pushURL, cred, err := prepare(ctx, r, d)
	if err != nil {
		return fail(err)
	}
	moved, forced, err := deliver(ctx, r, d, remote, pushURL, cred, opts)
	if err != nil {
		return fail(err)
	}
	return Result{Repo: r.Name, Destination: d.Name, Action: ActionMirror,
		Message: mirrorMessage(remote, moved, forced, opts.Verify), URL: pushURL, Created: remote.Created}
}

// refuseStale refuses an exact mirror of a clone with a branch behind its
// upstream: forcing that branch would rewind the destination to an older
// state than the source holds.
func refuseStale(ctx context.Context, r Repo) error {
	stale, err := staleOf(ctx, r.Path)
	if err != nil {
		return fmt.Errorf("cannot check for stale branches: %w", err)
	}
	if len(stale) > 0 {
		return fmt.Errorf("refusing --exact: %s behind its upstream (%s); fetch first, or the destination would be rewound",
			plural(len(stale), "branch is", "branches are"), strings.Join(capNames(stale, 5), ", "))
	}
	return nil
}

// prepare ensures the destination repository, checks its visibility and
// points the clone's remote at it.
func prepare(ctx context.Context, r Repo, d resolved) (forge.Remote, string, *git.PushCredential, error) {
	remote, err := d.Target.EnsureRepo(ctx, d.Owner, forge.RepoSpec{Name: r.Name, Private: r.Private}, d.Options)
	if err != nil {
		return remote, "", nil, err
	}
	if err := wrongVisibility(r, d, remote); err != nil {
		return remote, "", nil, err
	}
	pushURL, cred := d.pushTarget(remote)
	if err := forge.ValidatePushURL(pushURL); err != nil {
		return remote, "", nil, fmt.Errorf("%s returned an unusable push URL: %w", d.Name, err)
	}
	if err := ensureRemote(ctx, r.Path, d.Name, pushURL); err != nil {
		return remote, "", nil, err
	}
	return remote, pushURL, cred, nil
}

// deliver aligns the default branch, pushes, and verifies when asked. It
// returns the branch the default moved to and the refs it forced.
func deliver(ctx context.Context, r Repo, d resolved, remote forge.Remote, pushURL string, cred *git.PushCredential, opts Options) (string, []string, error) {
	moved, err := alignDefault(ctx, r, d, remote, pushURL, cred, opts.Exact)
	if err != nil {
		return "", nil, err
	}
	var forced []string
	if opts.Exact {
		forced, err = pushExact(ctx, r.Path, d.Name, pushURL, cred)
	} else {
		err = pushMirror(ctx, r.Path, d.Name, pushURL, cred)
	}
	if err != nil {
		return "", nil, err
	}
	if opts.Verify {
		if err := verifyParity(ctx, r, d, pushURL, cred); err != nil {
			return "", nil, err
		}
	}
	return moved, forced, nil
}

// mirrorMessage says what one successful pair did.
func mirrorMessage(remote forge.Remote, moved string, forced []string, verified bool) string {
	msg := "mirrored"
	if remote.Created {
		msg = "created and mirrored"
	}
	if moved != "" {
		msg += "; default branch " + remote.DefaultBranch + " -> " + moved
	}
	if len(forced) > 0 {
		msg += "; forced " + strings.Join(capNames(forced, 5), ", ")
	}
	if verified {
		msg += "; verified"
	}
	return msg
}

// unknownVisibilityHint explains a private-by-default repository, so a
// refusal it causes says how to clear it.
func unknownVisibilityHint(r Repo) string {
	if r.VisibilityKnown {
		return ""
	}
	return "; no visibility is recorded for this clone, so it is treated as private: run `corralctl clone` for its owner to record the forge's answer"
}

// alignDefault repoints the destination's default branch and returns the
// branch it now names ("" when nothing changed). Without --exact it acts
// only when the mirror push is about to prune the current default: a
// forge refuses to delete its default branch and rejects the whole push
// over it, so a default deleted upstream would otherwise fail every run,
// and while the current default still exists locally the destination's
// choice is left alone. With --exact the destination follows the local
// default whenever the two differ.
func alignDefault(ctx context.Context, r Repo, d resolved, remote forge.Remote, pushURL string, cred *git.PushCredential, exact bool) (string, error) {
	setter, ok := d.Target.(forge.DefaultBranchSetter)
	if !ok || remote.DefaultBranch == "" {
		return "", nil
	}
	want, err := defaultToAlign(ctx, r.Path, remote.DefaultBranch, exact)
	if err != nil || want == "" {
		return "", err
	}
	if err := pushRef(ctx, r.Path, d.Name, want, pushURL, cred); err != nil {
		return "", err
	}
	if err := setter.SetDefaultBranch(ctx, d.Owner, r.Name, want, d.Options); err != nil {
		return "", fmt.Errorf("default branch %s -> %s: %w", remote.DefaultBranch, want, err)
	}
	return want, nil
}

// defaultToAlign returns the branch the destination's default should move
// to, or "" to leave it.
func defaultToAlign(ctx context.Context, path, current string, exact bool) (string, error) {
	kept, err := hasBranch(ctx, path, current)
	if err != nil || (kept && !exact) {
		return "", err
	}
	want, err := localDefault(ctx, path)
	switch {
	case err != nil && kept:
		return "", nil // nothing local to follow; the current default stays
	case err != nil:
		return "", fmt.Errorf("default branch %s is gone locally and would be pruned: %w", current, err)
	case want == current:
		return "", nil
	}
	return want, nil
}

// pushTarget picks the URL for the configured protocol and, for HTTPS,
// the credential git should present to it.
func (d resolved) pushTarget(remote forge.Remote) (string, *git.PushCredential) {
	if strings.EqualFold(d.Protocol, "ssh") {
		return remote.SSHURL, nil
	}
	user, secret := d.Target.PushAuth(d.Options)
	return remote.HTTPSURL, &git.PushCredential{Username: user, Secret: secret}
}

// hostOf is the lower-cased hostname of a remote URL, in either of the
// spellings git accepts, or "" when there is none — a local path, a
// file:// URL, a Windows drive.
func hostOf(remote string) string {
	remote = strings.TrimSpace(remote)
	if strings.Contains(remote, "://") {
		u, err := url.Parse(remote)
		if err != nil {
			return ""
		}
		return strings.ToLower(u.Hostname())
	}
	// scp-like: [user@]host:path. A slash before the colon is a path, as
	// git reads it, and a single character before it is a drive letter.
	colon := strings.IndexByte(remote, ':')
	if colon <= 0 || strings.Contains(remote[:colon], "/") {
		return ""
	}
	host := remote[:colon]
	if at := strings.LastIndexByte(host, '@'); at >= 0 {
		host = host[at+1:]
	}
	if len(host) <= 1 || strings.ContainsAny(host, " \\") {
		return ""
	}
	return strings.ToLower(host)
}

// ErrNoDestinations is returned by callers that were given nothing to
// mirror into.
var ErrNoDestinations = errors.New("no destinations: pass --to at least once")
