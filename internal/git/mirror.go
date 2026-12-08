// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strings"
	"unicode"
)

// The push side, for `corralctl sync`.
//
// Everything else in this package pulls. The functions in this file push,
// and they are the only ones that do, so the security model's claim that
// corral forces a branch only under `sync --exact` (PushMirrorExact) can
// be checked by reading one file.

// mirrorRefspecs is the whole of what a mirror pushes, in one round trip.
//
// Branches are pushed without force: a non-fast-forward is refused and
// surfaced, which is the safety net that stops a stale local clobbering
// the remote. Tags carry the `+` that forces them, because git refuses to
// move an existing tag by default and a tag re-pointed at origin — the
// canonical source — would otherwise fail forever with "already exists".
//
// `--prune` applies per refspec, so a remote branch or tag with no local
// counterpart is deleted. That is what "mirror" means.
var mirrorRefspecs = []string{
	"refs/heads/*:refs/heads/*",
	"+refs/tags/*:refs/tags/*",
}

// exactRefspecs force branches as well as tags: the destination becomes a
// replica of the local clone, rewinding any branch that moved there.
// Only `sync --exact` uses them, and it first refuses a clone with a
// branch behind its upstream (StaleBranches), the case in which forcing
// would rewind the destination to an older state.
var exactRefspecs = []string{
	"+refs/heads/*:refs/heads/*",
	"+refs/tags/*:refs/tags/*",
}

// PushCredential is an HTTP basic-auth pair git presents when pushing to
// one origin over HTTPS. It reaches git as a scoped http.extraheader in
// the environment, never as part of the URL and never in .git/config.
type PushCredential struct {
	// Username and Secret form the basic-auth pair.
	Username string
	Secret   string
}

// EnsureRemote points the named remote at url, adding it when absent and
// updating it when it exists with a different URL, so the local state
// converges on every run.
func EnsureRemote(ctx context.Context, targetDir, name, url string) error {
	if err := validateRemoteName(name); err != nil {
		return err
	}
	current, err := runGitOutput(ctx, targetDir, "config", "--get", "remote."+name+".url")
	if err == nil {
		if strings.TrimSpace(current) == url {
			return nil
		}
		return runMirror(ctx, targetDir, nil, "remote set-url "+name, "remote", "set-url", "--", name, url)
	}
	// `git config --get` exits 1 when the key is absent. Anything else is
	// a real failure and must not be papered over with `remote add`.
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		return err
	}
	return runMirror(ctx, targetDir, nil, "remote add "+name, "remote", "add", "--", name, url)
}

// PushMirror brings the named remote's branches and tags to parity with
// the local repository in a single push:
//
//	git push --prune --no-verify <remote> refs/heads/*:refs/heads/* +refs/tags/*:refs/tags/*
//
// Branches are never forced, tags are, both namespaces are pruned, and a
// local pre-push hook is skipped so a hook that cannot pass unattended
// cannot block the mirror. pushURL is the remote's URL, used only to
// scope the credential: git is told to send it to that origin and no
// other, so a credential for one forge cannot reach a second.
func PushMirror(ctx context.Context, targetDir, remote, pushURL string, cred *PushCredential) error {
	if err := validateRemoteName(remote); err != nil {
		return err
	}
	env, err := pushAuthEnv(pushURL, cred)
	if err != nil {
		return err
	}
	args := append([]string{"push", "--prune", "--no-verify", remote}, mirrorRefspecs...)
	return runMirror(ctx, targetDir, env, "push to "+remote, args...)
}

// PushMirrorExact pushes like PushMirror but forces branches too, and
// returns each forced update as "<ref> <old>...<new>", so a caller can
// report every ref it overwrote.
func PushMirrorExact(ctx context.Context, targetDir, remote, pushURL string, cred *PushCredential) ([]string, error) {
	if err := validateRemoteName(remote); err != nil {
		return nil, err
	}
	env, err := pushAuthEnv(pushURL, cred)
	if err != nil {
		return nil, err
	}
	args := append([]string{"push", "--porcelain", "--prune", "--no-verify", remote}, exactRefspecs...)
	out, err := runMirrorOutput(ctx, targetDir, env, "push to "+remote, args...)
	if err != nil {
		return nil, err
	}
	return forcedUpdates(out), nil
}

// forcedUpdates reads `git push --porcelain` output: a line whose flag is
// "+" is a forced update, "<flag>\t<from>:<to>\t<old>...<new>".
func forcedUpdates(out string) []string {
	var forced []string
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) < 3 || fields[0] != "+" {
			continue
		}
		_, to, _ := strings.Cut(fields[1], ":")
		to = strings.TrimSpace(to)
		summary := strings.Fields(fields[2])
		// A ref name cannot hold whitespace; a line that yields one is
		// not a ref update.
		if to == "" || strings.ContainsAny(to, " \t") || len(summary) == 0 {
			continue
		}
		forced = append(forced, to+" "+summary[0])
	}
	return forced
}

// RemoteRefs lists the branches and tags at pushURL as ref -> object id,
// asking with the credential scoped to that origin, as a push would.
// Peeled tag entries are left out, matching LocalRefs.
func RemoteRefs(ctx context.Context, targetDir, pushURL string, cred *PushCredential) (map[string]string, error) {
	env, err := pushAuthEnv(pushURL, cred)
	if err != nil {
		return nil, err
	}
	out, err := runMirrorOutput(ctx, targetDir, env, "ls-remote", "ls-remote", "--refs", "--heads", "--tags", "--", pushURL)
	if err != nil {
		return nil, err
	}
	return parseRefLines(out), nil
}

// LocalRefs lists targetDir's branches and tags as ref -> object id: what
// a mirror push sends.
func LocalRefs(ctx context.Context, targetDir string) (map[string]string, error) {
	out, err := runGitOutput(ctx, targetDir, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads", "refs/tags")
	if err != nil {
		return nil, err
	}
	return parseRefLines(out), nil
}

// parseRefLines reads "<id> <ref>" or "<id>\t<ref>" lines.
func parseRefLines(out string) map[string]string {
	refs := make(map[string]string)
	for _, line := range strings.Split(out, "\n") {
		if fields := strings.Fields(line); len(fields) == 2 {
			refs[fields[1]] = fields[0]
		}
	}
	return refs
}

// StaleBranches names the local branches that are behind their upstream.
// Forcing such a branch onto a destination would rewind it.
func StaleBranches(ctx context.Context, targetDir string) ([]string, error) {
	out, err := runGitOutput(ctx, targetDir, "for-each-ref", "--format=%(refname:short)%09%(upstream:track)", "refs/heads")
	if err != nil {
		return nil, err
	}
	var stale []string
	for _, line := range strings.Split(out, "\n") {
		name, track, _ := strings.Cut(line, "\t")
		if strings.Contains(track, "behind") {
			stale = append(stale, name)
		}
	}
	return stale, nil
}

// PushBranch pushes a branch to remote and configures upstream tracking.
func PushBranch(ctx context.Context, targetDir, remote, branch, pushURL string, cred *PushCredential) error {
	if err := validateRemoteName(remote); err != nil {
		return err
	}
	branch = strings.TrimSpace(branch)
	if err := validatePushBranch(branch); err != nil {
		return err
	}
	env, err := pushAuthEnv(pushURL, cred)
	if err != nil {
		return err
	}
	args := []string{"push", "-u", "--no-verify", "--", remote, branch}
	return runMirror(ctx, targetDir, env, "push to "+remote, args...)
}

// PushRef pushes one local branch to the branch of the same name on
// remote. Like PushMirror it never forces, and unlike PushBranch it leaves
// upstream tracking alone: sync uses it to put a branch on a destination
// before naming it the default there, and a mirror's clone tracks origin.
func PushRef(ctx context.Context, targetDir, remote, branch, pushURL string, cred *PushCredential) error {
	if err := validateRemoteName(remote); err != nil {
		return err
	}
	if err := validatePushBranch(branch); err != nil {
		return err
	}
	env, err := pushAuthEnv(pushURL, cred)
	if err != nil {
		return err
	}
	ref := "refs/heads/" + branch
	return runMirror(ctx, targetDir, env, "push to "+remote, "push", "--no-verify", "--", remote, ref+":"+ref)
}

// validatePushBranch refuses a branch name git would read as an option.
func validatePushBranch(branch string) error {
	if branch == "" || strings.HasPrefix(branch, "-") {
		return fmt.Errorf("invalid branch name %q", branch)
	}
	return nil
}

// pushAuthEnv renders a credential as the config entry, passed to git
// through GIT_CONFIG_*, that injects an Authorization header scoped to
// pushURL's origin. A nil
// credential, or a non-HTTPS URL, yields nothing: SSH authenticates
// itself.
func pushAuthEnv(pushURL string, cred *PushCredential) ([]configPair, error) {
	if cred == nil || !strings.HasPrefix(pushURL, "https://") {
		return nil, nil
	}
	u, err := url.Parse(pushURL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("cannot scope a credential to %q", pushURL)
	}
	origin := "https://" + u.Host + "/"
	pair := base64.StdEncoding.EncodeToString([]byte(cred.Username + ":" + cred.Secret))
	return []configPair{{"http." + origin + ".extraheader", "Authorization: Basic " + pair}}, nil
}

// validateRemoteName refuses a remote name git would misread as an option
// or a path, or that could not be a config key.
func validateRemoteName(name string) error {
	if name == "" || strings.HasPrefix(name, "-") || strings.ContainsAny(name, "./\\\r\n\x00") {
		return fmt.Errorf("invalid remote name %q", name)
	}
	for _, r := range name {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return fmt.Errorf("invalid remote name %q", name)
		}
	}
	return nil
}

// runMirror runs one git command in targetDir with the non-interactive
// environment plus extra, and reports failure as what (the subcommand and
// remote name) with the command's stderr.
//
// The message names the operation, never the argv: the argv of
// `remote add` and `remote set-url` carries the URL, and an error reaches
// terminal output, JSON results and the MCP audit log. Pull stopped
// echoing its argv for the same reason.
//
// It deliberately does not go through withGitEnv: that attaches the
// GitHub token to every invocation, and a push to another forge should
// carry exactly one credential, the one meant for it.
func runMirror(ctx context.Context, targetDir string, extra []configPair, what string, args ...string) error {
	_, err := runMirrorOutput(ctx, targetDir, extra, what, args...)
	return err
}

// runMirrorOutput is runMirror returning stdout, for the commands whose
// answer is printed there (ls-remote, push --porcelain). A failure's
// message carries stderr and stdout both, since porcelain push reports a
// rejected ref on stdout.
func runMirrorOutput(ctx context.Context, targetDir string, extra []configPair, what string, args ...string) (string, error) {
	if err := checkLocalConfig(targetDir); err != nil {
		return "", err
	}
	fullArgs := append(hardened("-C", targetDir), args...)
	cmd := exec.CommandContext(ctx, gitBinary, fullArgs...) // #nosec G204 -- fixed git binary and structured arguments
	cmd.Env = withConfig(childEnv(), extra...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(strings.TrimSpace(stderr.String()) + "\n" + strings.TrimSpace(stdout.String()))
		return "", fmt.Errorf("git %s failed: %w: %s", what, err, detail)
	}
	return stdout.String(), nil
}
