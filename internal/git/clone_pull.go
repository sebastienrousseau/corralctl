// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/sebastienrousseau/corralctl/internal/diag"
)

// CredentialFunc returns the credential HTTPS clones and pulls present,
// and the origin it is scoped to ("https://gitlab.com/"), so private
// repositories on any forge can be cloned non-interactively. A nil
// credential means none. It is carried per call in CloneOptions and
// PullOptions, never in package state, so two runs in one process with
// different forges each present their own.
//
// The credential reaches git as an http.<origin>.extraheader in GIT_CONFIG_*
// environment variables, the same mechanism PushMirror uses: it is never
// written to a repository's .git/config, never part of a URL, and never in
// the process argument list. Scoping it to one origin means a clone URL
// that points at any other host is sent nothing.
type CredentialFunc func() (origin string, cred *PushCredential)

var updateSubmodulesFn = updateSubmodules

// authEnv returns the config entries that inject an Authorization header
// for requests to the credential's origin, or nil when there is no
// credential or its origin is not HTTPS. SSH remotes are unaffected.
func authEnv(credential CredentialFunc) []configPair {
	if credential == nil {
		return nil
	}
	origin, cred := credential()
	if cred == nil || cred.Secret == "" {
		return nil
	}
	pairs, err := pushAuthEnv(origin, cred)
	if err != nil {
		return nil
	}
	return pairs
}

// nonInteractiveEnv returns the environment variables that force git into
// strict non-interactive mode. They are applied unconditionally to every git
// invocation so unattended runs (cron, CI) never hang on a missing credential,
// askpass helper, or GPG pinentry.
func nonInteractiveEnv() []string {
	return []string{
		"GIT_TERMINAL_PROMPT=0", // disable interactive username/password prompts
		"GIT_ASKPASS=/bin/true", // suppress any askpass helper (GUI or CLI)
		"SSH_ASKPASS=/bin/true", // suppress SSH passphrase pinentry
		"GCM_INTERACTIVE=Never", // Git Credential Manager on macOS/Windows
	}
}

// withGitEnv attaches the credential's header (when there is one) plus the
// non-interactive env vars to cmd, replacing any prior cmd.Env. It always sets
// cmd.Env so the non-interactive guards apply even on anonymous clones, and
// it starts from childEnv so an inherited GIT_DIR cannot redirect the command.
func withGitEnv(cmd *exec.Cmd, credential CredentialFunc) {
	cmd.Env = withConfig(childEnv(), authEnv(credential)...)
	stopGently(cmd)
}

// gitStopDelay bounds how long a cancelled git may take to clean up, and
// its helpers to let go of the output, before both are cut off.
const gitStopDelay = 5 * time.Second

// stopGently makes cancelling cmd ask git to stop instead of killing it. A
// killed git leaves a half-made clone behind, which the next attempt
// refuses to overwrite; a git that is asked removes it. Either way its
// transport helper can live on with the output open, so without the delay
// the caller would wait for a transfer nobody wants.
func stopGently(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			// Windows has no such signal, and a finished process takes none.
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = gitStopDelay
}

// CloneOptions configures optional clone-time performance and layout flags.
type CloneOptions struct {
	// RecurseSubmodules, when true, clones submodules recursively by adding
	// the --recurse-submodules flag.
	RecurseSubmodules bool
	// SingleBranch, when true, clones only the history of the default branch
	// by adding the --single-branch flag.
	SingleBranch bool
	// Blobless, when true, performs a blobless partial clone by adding the
	// --filter=blob:none flag, deferring blob downloads until needed.
	Blobless bool
	// Depth, when greater than zero, creates a shallow clone truncated to the
	// given number of commits by adding the --depth flag.
	Depth int
	// Credential, when set, supplies the HTTPS credential the clone
	// presents, scoped to one origin. Nil clones anonymously.
	Credential CredentialFunc
}

// Clone executes a git clone command for the given URL into the target directory.
func Clone(ctx context.Context, url, targetDir string, opts CloneOptions) error {
	args := hardened("clone")
	if opts.RecurseSubmodules {
		args = append(args, "--recurse-submodules")
	}
	if opts.SingleBranch {
		args = append(args, "--single-branch")
	}
	if opts.Blobless {
		args = append(args, "--filter=blob:none")
	}
	if opts.Depth > 0 {
		args = append(args, "--depth", strconv.Itoa(opts.Depth))
	}
	// The "--" terminator prevents a URL or path beginning with "-" from being
	// interpreted as a git option.
	args = append(args, "--", url, targetDir)
	// #nosec G204 -- the executable is the fixed "git" binary and all arguments
	// are constructed internally from controlled options, not shell input.
	cmd := exec.CommandContext(ctx, gitBinary, args...)
	withGitEnv(cmd, opts.Credential)
	out, err := cmd.CombinedOutput()
	if err != nil {
		// Do not include args here: MCP callers may supply clone URLs with
		// embedded credentials, and errors are persisted to the audit log.
		return fmt.Errorf("git clone failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// PullOptions configures a `git pull` invocation.
type PullOptions struct {
	// RecurseSubmodules, when true, also updates submodules after the pull.
	// When IgnoreSubmoduleFailures is set, the submodule update runs as a
	// separate step so its failure does not abort the parent pull.
	RecurseSubmodules bool
	// IgnoreSubmoduleFailures, when true, logs (but does not propagate)
	// errors from the post-pull submodule update step. Useful when a
	// submodule has been deleted upstream or access has been revoked but
	// the parent repository's history should still update.
	IgnoreSubmoduleFailures bool
	// Credential, when set, supplies the HTTPS credential the pull and
	// its submodule update present, scoped to one origin.
	Credential CredentialFunc
}

// Pull executes a `git pull --rebase --autostash` in the target directory.
// It first refuses, with an error wrapping ErrPullRefused, when the clone has
// an operation in progress (rebase, merge, cherry-pick, revert, bisect), has
// commits its upstream lacks, or has no upstream (see pullRefusal).
// Signature verification (merge.verifySignatures / rebase.verifySignatures)
// and commit signing (commit.gpgsign) are explicitly disabled for this
// invocation so an unattended sync never aborts on unsigned commits or
// blocks on a GPG/SSH passphrase prompt for users who sign commits globally.
//
// When opts.RecurseSubmodules is true:
//   - if opts.IgnoreSubmoduleFailures is false, --recurse-submodules is
//     appended to the pull so failures abort the whole operation
//     (existing pre-v0.0.7 behaviour);
//   - if opts.IgnoreSubmoduleFailures is true, the pull runs without
//     --recurse-submodules and submodule updates are attempted in a
//     separate `git submodule update --init --recursive` step whose
//     error is logged but not returned.
func Pull(ctx context.Context, targetDir string, opts PullOptions) error {
	if err := checkLocalConfig(targetDir); err != nil {
		return err
	}
	if reason := pullRefusal(ctx, targetDir); reason != "" {
		return fmt.Errorf("%w in %s: %s", ErrPullRefused, filepath.Base(targetDir), reason)
	}
	args := hardened(
		"-c", "merge.verifySignatures=false",
		"-c", "rebase.verifySignatures=false",
		// Rebase replays commits, which respects the global commit.gpgsign
		// setting. Disabling it here prevents an unattended sync from blocking
		// on a GPG/SSH passphrase prompt for users who sign commits globally.
		"-c", "commit.gpgsign=false",
		"-c", "gpg.format=openpgp",
		"-C", targetDir, "pull", "--rebase", "--autostash",
	)
	if opts.RecurseSubmodules && !opts.IgnoreSubmoduleFailures {
		args = append(args, "--recurse-submodules")
	}
	// #nosec G204 -- the executable is the fixed "git" binary and all arguments
	// are constructed internally from controlled options, not shell input.
	cmd := exec.CommandContext(ctx, gitBinary, args...)
	withGitEnv(cmd, opts.Credential)
	out, err := cmd.CombinedOutput()
	if err != nil {
		// The operation, not the argv. Joining every argument put the
		// whole invocation into the message — eight internal -c flags and
		// an absolute path — which is noise in a terminal and worse in an
		// MCP tool result, where it reaches a model's context in place of
		// the actual git error.
		return fmt.Errorf("git pull failed in %s: %w: %s",
			filepath.Base(targetDir), err, strings.TrimSpace(string(out)))
	}

	if opts.RecurseSubmodules && opts.IgnoreSubmoduleFailures {
		if sErr := updateSubmodulesFn(ctx, targetDir, opts.Credential); sErr != nil {
			// Best-effort: log and swallow, matching the documented contract.
			diag.Warnf("submodule update failed in %s: %v (continuing)", targetDir, sErr)
		}
	}
	return nil
}

// updateSubmodules runs `git submodule update --init --recursive` in
// targetDir as a separate subprocess. Exposed indirectly via Pull's
// IgnoreSubmoduleFailures branch.
func updateSubmodules(ctx context.Context, targetDir string, credential CredentialFunc) error {
	if err := checkLocalConfig(targetDir); err != nil {
		return err
	}
	args := hardened("-C", targetDir, "submodule", "update", "--init", "--recursive")
	// #nosec G204 -- fixed binary; controlled args.
	cmd := exec.CommandContext(ctx, gitBinary, args...)
	withGitEnv(cmd, credential)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git submodule update failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
