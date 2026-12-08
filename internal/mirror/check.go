// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mirror

import (
	"context"
	"fmt"
	"strings"

	"github.com/sebastienrousseau/corralctl/internal/git"
)

// remoteURL is the URL git uses for a named remote, a seam for tests.
var remoteURL = git.ResolvedRemoteURL

// CheckDestinations checks every destination without creating, pushing
// or changing anything, and reports one Result per destination: OK, an
// ERROR saying what failed, or a SKIP when the git transport could not
// be tried.
//
// Two things must work for a run to succeed. The forge's API must accept
// the credential, which Whoami shows. And git must reach the forge, which
// the API answering does not show: a forge can advertise an SSH port its
// host no longer listens on. The transport is tried with a read-only
// ls-remote against the URL a clone already records for the destination,
// so the probe takes the path the next push will; looking a repository
// up through the forge would need a call that creates one when missing.
func CheckDestinations(ctx context.Context, opts Options) Summary {
	c := &counters{report: opts.Report}
	for _, d := range opts.Destinations {
		c.emit(checkOne(ctx, d, opts.Repos))
	}
	return Summary{Errors: int(c.errors.Load()), Skipped: int(c.skipped.Load()), Checked: int(c.checked.Load())}
}

// checkOne checks one destination: authentication, then transport.
func checkOne(ctx context.Context, d Destination, repos []Repo) Result {
	res := Result{Destination: d.Name, Action: ActionError}
	login, err := d.Target.Whoami(ctx, d.Options)
	if err != nil {
		res.Message = "cannot authenticate: " + err.Error()
		return res
	}
	d.Options.Login = login
	probe, url := probeClone(ctx, d.Name, repos)
	if url == "" {
		res.Action = ActionSkip
		res.Message = fmt.Sprintf("authenticated as %s; no clone has been mirrored to %s yet, so its git transport is untested", login, d.Name)
		return res
	}
	res.Repo, res.URL = probe.Name, url
	if _, err := remoteRefs(ctx, probe.Path, url, probeCredential(d, url)); err != nil {
		res.Message = transportProblem(d.Name, url, err)
		return res
	}
	res.Action = ActionOK
	res.Message = fmt.Sprintf("authenticated as %s; git reached %s", login, d.Name)
	return res
}

// probeClone returns the first repository with a remote named for the
// destination, and that remote's URL, or "" when none has one. git
// prints the name back for a remote that does not exist.
func probeClone(ctx context.Context, name string, repos []Repo) (Repo, string) {
	for _, r := range repos {
		if url, err := remoteURL(ctx, r.Path, name); err == nil && url != "" && url != name {
			return r, url
		}
	}
	return Repo{}, ""
}

// probeCredential is the token pair for an HTTPS remote; SSH uses keys.
func probeCredential(d Destination, url string) *git.PushCredential {
	if !strings.HasPrefix(strings.ToLower(url), "https://") {
		return nil
	}
	user, secret := d.Target.PushAuth(d.Options)
	return &git.PushCredential{Username: user, Secret: secret}
}

// transportProblem words a failed probe: a connection failure as the
// destination being unreachable, with the SSH port hint where it
// applies, and anything else as git's own first line.
func transportProblem(name, url string, err error) string {
	if line := transportLine(err.Error()); line != "" {
		hint := ""
		if !strings.HasPrefix(strings.ToLower(url), "https://") {
			hint = sshPortHint
		}
		return fmt.Sprintf("authenticated, but git cannot reach %s: %s%s", name, line, hint)
	}
	first, _, _ := strings.Cut(strings.TrimSpace(err.Error()), "\n")
	return fmt.Sprintf("authenticated, but git's probe of %s failed: %s", name, bound(first, 200))
}
