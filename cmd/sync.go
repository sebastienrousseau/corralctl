// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/sebastienrousseau/corralctl/internal/diag"
	"github.com/sebastienrousseau/corralctl/internal/engine"
	"github.com/sebastienrousseau/corralctl/internal/forge"
	"github.com/sebastienrousseau/corralctl/internal/github"
	"github.com/sebastienrousseau/corralctl/internal/mirror"
	"github.com/spf13/cobra"
)

var (
	syncTo          []string
	syncProtocol    string
	syncConcurrency int
	syncTimeout     time.Duration
	syncOutput      string
	syncExact       bool
	syncVerify      bool
	syncCheck       bool
	syncWalk        = mirror.Walk
	syncRun         = mirror.Run
	syncCheckRun    = mirror.CheckDestinations
	syncToken       = forge.Token
	// asTarget is a seam: every registered forge is a Target today, so the
	// refusal below is unreachable without one, and an unreachable error
	// path is an untested error path.
	asTarget = forge.AsTarget
)

// syncCmd mirrors the organised tree out to other forges.
//
// It replaces the standalone corral-sync tool. That tool knew two
// destinations; this knows every forge corralctl can clone from, because
// the forge package now has a receiving side, and it reuses the same
// tokens, the same walk and the same non-interactive git as the rest of
// corralctl.
var syncCmd = &cobra.Command{
	Use:   "sync [base_dir]",
	Short: "Mirror the organised local tree to other forges",
	Long: `Pushes every repository under base_dir to each destination named with --to,
creating the destination repository when it does not exist and bringing its
branches and tags to parity with the local clone: everything local exists
there, and nothing else does. Branches are never forced unless --exact
is given.

--exact makes each destination a replica of the local clone: branches are
forced as well as tags, every overwritten ref is reported as old...new,
and the destination's default branch follows the local one. Use it on a
tree kept fresh from the source forge; a clone with a branch behind its
upstream is refused, since forcing it would rewind the destination.

--verify lists every branch and tag on the destination after the push and
fails the repository on any difference from the local clone, so exit 0
means parity was observed, not assumed.

--check pushes nothing: for each destination it confirms the token
authenticates, then that git can reach the forge, with a read-only
ls-remote of the URL a clone already records for it. A forge can answer
its API while its git transport is unreachable, as when it advertises an
SSH port its host no longer listens on. A destination no clone has been
mirrored to yet is reported as untested.

--dry-run creates, pushes and changes nothing, but reads each destination
repository and makes the same checks as a real run, so a repository the
real run would refuse (a wrong visibility, or a stale branch under
--exact) is reported as an error here too.

Local means the clone's own branches (refs/heads). An upstream branch the
clone holds only as origin/<name> is not pushed, and the prune deletes it
from a destination that has it; check a branch out locally to carry it.

A repository is never pushed to the forge its origin lives on, and a
destination that already holds a same-named repository with the wrong
visibility is refused rather than reused.

A destination is created public only when the source forge reported the
repository as public at the last 'corralctl clone' and the clone sits under
a Public directory. Anything else, including a clone with no recorded
visibility, is created private.

Destinations are named as <forge>[:<owner>][@<url>]:

  --to gitlab                          gitlab.com, under the token's own account
  --to gitlab:my-group                 gitlab.com, under a group
  --to codeberg --to bitbucket:work    two destinations
  --to gitea@https://git.example.com   a self-hosted instance

Credentials come from the environment: GITHUB_TOKEN or the gh CLI for
GitHub, GITLAB_TOKEN, BITBUCKET_TOKEN, and GITEA_TOKEN, FORGEJO_TOKEN or
CODEBERG_TOKEN for the Gitea family (each also accepts a CORRAL_-prefixed
name). Over HTTPS the same token authenticates the push; --protocol ssh
uses your keys instead.`,
	Args: cobra.MaximumNArgs(1),
	PreRunE: func(cmd *cobra.Command, _ []string) error {
		syncProtocol = strings.ToLower(strings.TrimSpace(syncProtocol))
		syncOutput = strings.ToLower(strings.TrimSpace(syncOutput))
		if len(syncTo) == 0 {
			return mirror.ErrNoDestinations
		}
		if syncProtocol != "https" && syncProtocol != "ssh" {
			return errors.New("--protocol must be either ssh or https")
		}
		if syncConcurrency < 1 {
			return errors.New("--concurrency must be >= 1")
		}
		if syncTimeout <= 0 {
			return errors.New("--timeout must be > 0")
		}
		if !validOperationalOutput(syncOutput) {
			return errors.New("--output must be text, json, or ndjson")
		}
		if _, err := parseDestinations(syncTo); err != nil {
			return err
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmdContext(cmd)
		specs, err := parseDestinations(syncTo)
		if err != nil {
			return err
		}
		dests, err := buildDestinations(ctx, specs)
		if err != nil {
			return err
		}
		root := resolvedBaseDir(args)
		repos, err := syncWalk(root)
		if err != nil {
			return fmt.Errorf("scanning %s: %w", root, err)
		}
		if syncCheck {
			return runSyncCheck(ctx, repos, dests)
		}
		if len(repos) == 0 {
			diag.Warnf("corralctl sync: no repositories under %s", root)
			return nil
		}
		names := make([]string, 0, len(dests))
		for _, d := range dests {
			names = append(names, d.Name+":"+d.Owner)
		}
		diag.Infof("corralctl sync: %d repositories under %s to %s", len(repos), root, strings.Join(names, ", "))

		printer := newSyncPrinter(syncOutput)
		summary := syncRun(ctx, mirror.Options{
			Repos:        repos,
			Destinations: dests,
			Concurrency:  syncConcurrency,
			Timeout:      syncTimeout,
			DryRun:       dryRun,
			Exact:        syncExact,
			Verify:       syncVerify,
			Report:       printer.report,
		})
		if err := printer.finish(summary); err != nil {
			return err
		}
		diag.Infof("corralctl sync: mirrored %d, skipped %d, errors %d", summary.Mirrored, summary.Skipped, summary.Errors)
		if summary.Errors > 0 {
			return fmt.Errorf("%d mirror operation(s) failed; see the ERROR lines above", summary.Errors)
		}
		return nil
	},
}

// runSyncCheck checks every destination and fails when any failed.
func runSyncCheck(ctx context.Context, repos []mirror.Repo, dests []mirror.Destination) error {
	printer := newSyncPrinter(syncOutput)
	summary := syncCheckRun(ctx, mirror.Options{Repos: repos, Destinations: dests, Report: printer.report})
	if err := printer.finish(summary); err != nil {
		return err
	}
	diag.Infof("corralctl sync --check: %d ok, %d untested, %d failed", summary.Checked, summary.Skipped, summary.Errors)
	if summary.Errors > 0 {
		return fmt.Errorf("%d destination(s) failed the check; see the ERROR lines above", summary.Errors)
	}
	return nil
}

// destinationSpec is one parsed --to value.
type destinationSpec struct {
	forge forge.Forge
	// name is the forge's registered name, which is also the remote name.
	name  string
	owner string
	// baseURL is the instance, when one was named.
	baseURL string
	// host is what the origin guard compares against.
	host string
}

// parseDestinations reads every --to value, refusing a forge that does not
// exist, one that cannot receive a mirror, a self-hosted family member
// with no instance, and the same forge twice — two destinations would
// share one remote name and the second push would prune the first.
func parseDestinations(values []string) ([]destinationSpec, error) {
	seen := map[string]bool{}
	out := make([]destinationSpec, 0, len(values))
	for _, raw := range values {
		spec, err := parseDestination(raw)
		if err != nil {
			return nil, err
		}
		if seen[spec.name] {
			return nil, fmt.Errorf("--to %s is given twice; a forge can be a destination once per run", spec.name)
		}
		seen[spec.name] = true
		out = append(out, spec)
	}
	return out, nil
}

// parseDestination parses <forge>[:<owner>][@<url>].
func parseDestination(raw string) (destinationSpec, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return destinationSpec{}, errors.New("--to must name a forge")
	}
	var baseURL string
	if at := strings.IndexByte(value, '@'); at >= 0 {
		value, baseURL = value[:at], strings.TrimSpace(value[at+1:])
	}
	name, owner, _ := strings.Cut(value, ":")
	name = strings.ToLower(strings.TrimSpace(name))
	owner = strings.TrimSpace(owner)

	f, err := forge.Get(name)
	if err != nil {
		return destinationSpec{}, fmt.Errorf("--to %q: %w", raw, err)
	}
	if _, ok := asTarget(f); !ok {
		return destinationSpec{}, fmt.Errorf("--to %q: %s can be listed from but not mirrored to", raw, f.Name())
	}
	host, err := destinationHost(raw, f, baseURL)
	if err != nil {
		return destinationSpec{}, err
	}
	return destinationSpec{forge: f, name: f.Name(), owner: owner, baseURL: baseURL, host: host}, nil
}

// destinationHost resolves the host a destination mirrors to: the host of
// an explicit instance URL, else the forge's single public host.
func destinationHost(raw string, f forge.Forge, baseURL string) (string, error) {
	if baseURL != "" {
		u, err := url.Parse(baseURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return "", fmt.Errorf("--to %q: the instance must be an http(s) URL with a host", raw)
		}
		return strings.ToLower(u.Hostname()), nil
	}
	if hosts := f.Hosts(); len(hosts) > 0 {
		return hosts[0], nil
	}
	return "", fmt.Errorf("--to %q: %s has no single public instance; name yours as %s@https://your.instance", raw, f.Name(), f.Name())
}

// buildDestinations resolves a credential for each spec. A destination
// with no token is an error before anything runs: creating a repository
// is never anonymous, and the run should not discover that on the first
// repository after scanning a thousand.
func buildDestinations(ctx context.Context, specs []destinationSpec) ([]mirror.Destination, error) {
	out := make([]mirror.Destination, 0, len(specs))
	for _, s := range specs {
		token := syncToken(ctx, s.name, github.AuthMode(authMode), s.baseURL)
		if token == "" {
			return nil, fmt.Errorf("no credential for %s: set %s", s.name, tokenHint(s.name))
		}
		target, _ := asTarget(s.forge)
		out = append(out, mirror.Destination{
			Name:     s.name,
			Host:     s.host,
			Owner:    s.owner,
			Target:   target,
			Options:  forge.TargetOptions{Token: token, BaseURL: s.baseURL, RequestTimeout: apiRequestTimeout},
			Protocol: syncProtocol,
		})
	}
	return out, nil
}

// tokenHint names the environment variables a forge's credential is read
// from, in the order they are consulted.
func tokenHint(name string) string {
	switch name {
	case "github":
		return "GITHUB_TOKEN or GH_TOKEN, or sign in with `gh auth login`"
	case "gitlab":
		return "CORRAL_GITLAB_TOKEN or GITLAB_TOKEN"
	case "bitbucket":
		return "CORRAL_BITBUCKET_TOKEN or BITBUCKET_TOKEN"
	default:
		return "CORRAL_FORGE_TOKEN, FORGEJO_TOKEN, GITEA_TOKEN or CODEBERG_TOKEN"
	}
}

// newSyncPrinter renders mirror results in the selected output format.
func newSyncPrinter(format string) *resultPrinter[mirror.Result, mirror.Summary] {
	return newResultPrinter[mirror.Result, mirror.Summary](format, printSyncText)
}

// printSyncText writes one mirror result as an aligned text line.
func printSyncText(r mirror.Result) {
	repo := r.Repo
	if repo == "" {
		repo = "-"
	}
	fmt.Printf("%-8s %-10s %-32s %s\n", r.Action, r.Destination, repo, r.Message)
}

func init() {
	syncCmd.Flags().StringArrayVar(&syncTo, "to", nil, "destination forge as <forge>[:<owner>][@<url>]; repeatable")
	syncCmd.Flags().StringVarP(&syncProtocol, "protocol", "p", "https", "push transport: https (the token authenticates) or ssh (your keys do)")
	syncCmd.Flags().IntVarP(&syncConcurrency, "concurrency", "c", defaultConcurrency(), "repositories mirrored at once")
	syncCmd.Flags().DurationVar(&syncTimeout, "timeout", 5*time.Minute, "deadline for one repository on one destination")
	syncCmd.Flags().StringVar(&syncOutput, "output", string(engine.OutputText), "output format: text, json, ndjson")
	syncCmd.Flags().StringVar(&authMode, "auth", string(github.AuthModeAuto), "GitHub authentication mode: auto, token, gh")
	syncCmd.Flags().BoolVar(&syncExact, "exact", false, "force branches too, making each destination a replica of the local clone")
	syncCmd.Flags().BoolVar(&syncCheck, "check", false, "push nothing: check that each destination authenticates and that git can reach it")
	syncCmd.Flags().BoolVar(&syncVerify, "verify", false, "after pushing, compare every branch and tag on the destination with the local clone")
	syncCmd.Flags().DurationVar(&apiRequestTimeout, "api-request-timeout", 30*time.Second, "deadline for a single forge API request")
	rootCmd.AddCommand(syncCmd)
}
