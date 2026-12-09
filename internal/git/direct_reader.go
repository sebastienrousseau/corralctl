// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// metadataTimeout bounds the quick, local metadata reads below.
//
// These used to run with no context and no deadline, so a stale NFS
// mount, a FUSE filesystem that stops responding, or a repository with a
// wedged index lock blocked them forever — and CurrentBranch sits on the
// sync decision path for every repository in a run. 30s is far beyond
// what `git rev-parse` needs locally while still bounding the hang.
const metadataTimeout = 30 * time.Second

// withMetadataTimeout derives a bounded context for a local metadata read,
// preserving cancellation from the caller's context.
func withMetadataTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(ctx, metadataTimeout)
}

// CurrentBranch retrieves the name of the currently checked-out branch.
// It first attempts a fast direct read of .git/HEAD to avoid subprocess
// execution overhead. If direct reading is not available, it falls back
// to git rev-parse --abbrev-ref HEAD.
func CurrentBranch(ctx context.Context, targetDir string) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	if branch, ok := readDirectBranch(targetDir); ok {
		return branch, nil
	}
	ctx, cancel := withMetadataTimeout(ctx)
	defer cancel()
	// #nosec G204 -- fixed "git" binary; targetDir is a local path, not shell input.
	cmd := exec.CommandContext(ctx, gitBinary, "-C", targetDir, "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Env = childEnv()
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// readDirectBranch attempts to read the current branch directly from .git/HEAD.
func readDirectBranch(targetDir string) (string, bool) {
	gitDir, err := resolveGitDir(targetDir)
	if err != nil {
		return "", false
	}
	data, err := readFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return "", false
	}
	s := strings.TrimSpace(string(data))
	const refPrefix = "ref: refs/heads/"
	if strings.HasPrefix(s, refPrefix) {
		branch := strings.TrimSpace(strings.TrimPrefix(s, refPrefix))
		if branch != "" {
			return branch, true
		}
	}
	if s == "HEAD" || (len(s) == 40 && isHex(s)) || (len(s) == 64 && isHex(s)) {
		return "HEAD", true
	}
	return "", false
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// HeadCommit retrieves the full commit hash of HEAD for the target repository.
// It uses fast direct reading of .git/HEAD, loose ref files, and .git/packed-refs
// to avoid subprocess invocation. If direct reading cannot resolve HEAD,
// it falls back to git rev-parse --verify HEAD.
func HeadCommit(ctx context.Context, targetDir string) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	if commit, ok := readDirectHeadCommit(targetDir); ok {
		return commit, nil
	}
	ctx, cancel := withMetadataTimeout(ctx)
	defer cancel()
	// #nosec G204 -- fixed binary; targetDir is a local path.
	cmd := exec.CommandContext(ctx, gitBinary, "-C", targetDir, "rev-parse", "--verify", "HEAD")
	cmd.Env = childEnv()
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// readDirectHeadCommit attempts to resolve the commit SHA of HEAD directly from
// repository metadata without spawning a git subprocess.
func readDirectHeadCommit(targetDir string) (string, bool) {
	h, ok := readHeadState(targetDir)
	if !ok {
		return "", false
	}
	if h.detached != "" {
		return h.detached, true
	}
	return resolveRefDirect(h.gitDir, h.refName)
}

// headState is what HEAD holds: a detached object ID, or the name of the
// ref it points at.
type headState struct {
	gitDir   string
	detached string
	refName  string
}

// readHeadState resolves targetDir's git directory and reads HEAD. It
// reports false when HEAD is unreadable or holds neither an object ID nor
// a non-empty `ref:` target.
func readHeadState(targetDir string) (headState, bool) {
	gitDir, err := resolveGitDir(targetDir)
	if err != nil {
		return headState{}, false
	}
	headData, err := readFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return headState{}, false
	}
	s := strings.TrimSpace(string(headData))
	if isObjectID(s) {
		return headState{gitDir: gitDir, detached: s}, true
	}
	const refPrefix = "ref:"
	if !strings.HasPrefix(s, refPrefix) {
		return headState{}, false
	}
	refName := strings.TrimSpace(strings.TrimPrefix(s, refPrefix))
	if refName == "" {
		return headState{}, false
	}
	return headState{gitDir: gitDir, refName: refName}, true
}

// isObjectID reports whether s is a full SHA-1 or SHA-256 object name.
func isObjectID(s string) bool {
	return (len(s) == 40 || len(s) == 64) && isHex(s)
}

// resolveRefDirect resolves refName to an object ID from the loose ref,
// then gitDir's packed-refs, then the common directory's packed-refs.
func resolveRefDirect(gitDir, refName string) (string, bool) {
	cleanRef := filepath.Clean(filepath.FromSlash(refName))
	if !strings.HasPrefix(cleanRef, "refs"+string(filepath.Separator)) {
		return "", false
	}

	// 1. Try loose ref file in <gitDir>/<refName>
	if data, err := readFile(filepath.Join(gitDir, cleanRef)); err == nil {
		if sha := strings.TrimSpace(string(data)); isObjectID(sha) {
			return sha, true
		}
	}

	// 2. Try packed-refs in gitDir
	if sha, ok := readPackedRef(filepath.Join(gitDir, "packed-refs"), refName); ok {
		return sha, true
	}

	// 3. For linked worktrees, check commondir for packed-refs
	common, ok := commonDir(gitDir)
	if !ok {
		return "", false
	}
	return readPackedRef(filepath.Join(common, "packed-refs"), refName)
}

// commonDir reads gitDir/commondir, the pointer a linked worktree keeps to
// the repository's shared directory, resolving it against gitDir when
// relative. It reports false when the file cannot be read.
func commonDir(gitDir string) (string, bool) {
	b, err := readFile(filepath.Join(gitDir, "commondir"))
	if err != nil {
		return "", false
	}
	common := strings.TrimSpace(string(b))
	if !filepath.IsAbs(common) {
		common = filepath.Join(gitDir, common)
	}
	return common, true
}

// readPackedRef scans a packed-refs file for the target reference name.
func readPackedRef(packedPath, targetRef string) (string, bool) {
	f, err := os.Open(packedPath) // #nosec G304 -- path resolved from repository gitDir
	if err != nil {
		return "", false
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if sha, ok := packedRefLine(scanner.Text(), targetRef); ok {
			return sha, true
		}
	}
	return "", false
}

// packedRefLine returns the object ID one packed-refs line records for
// targetRef, skipping blanks, comments, peeled entries and short lines.
func packedRefLine(line, targetRef string) (string, bool) {
	line = strings.TrimSpace(line)
	if line == "" || line[0] == '#' || line[0] == '^' {
		return "", false
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return "", false
	}
	sha, ref := fields[0], fields[1]
	if ref == targetRef && isObjectID(sha) {
		return sha, true
	}
	return "", false
}

// directIsEmpty reports whether a repository has no commits without spawning git.
func directIsEmpty(targetDir string) (bool, bool) {
	h, ok := readHeadState(targetDir)
	if !ok {
		return false, false
	}
	if h.detached != "" {
		return false, true
	}
	if _, ok := readDirectHeadCommit(targetDir); ok {
		return false, true
	}
	return unbornHeadIsEmpty(h.gitDir, h.refName)
}

// unbornHeadIsEmpty decides a HEAD whose ref did not resolve: the repository
// is empty only when neither the loose ref nor any packed-refs file exists,
// and no other branch or tag is stored loose. HEAD naming a branch that was
// renamed away leaves the rest of the repository in place. Anything present
// but unresolvable is left undecided for git to answer.
func unbornHeadIsEmpty(gitDir, refName string) (bool, bool) {
	loosePath := filepath.Join(gitDir, filepath.Clean(filepath.FromSlash(refName)))
	_, looseErr := os.Stat(loosePath)
	packedPath := filepath.Join(gitDir, "packed-refs")
	_, packedErr := os.Stat(packedPath)

	if !errors.Is(looseErr, os.ErrNotExist) || !errors.Is(packedErr, os.ErrNotExist) {
		return false, false
	}
	if hasLooseRef(filepath.Join(gitDir, "refs", "heads")) || hasLooseRef(filepath.Join(gitDir, "refs", "tags")) {
		return false, false
	}
	// Also check commondir for linked worktrees
	if common, ok := commonDir(gitDir); ok {
		if _, commonPackedErr := os.Stat(filepath.Join(common, "packed-refs")); !errors.Is(commonPackedErr, os.ErrNotExist) {
			return false, false
		}
	}
	return true, true // Unborn HEAD with no packed refs -> empty repo
}

// hasLooseRef reports whether any file is stored under dir. A walk error
// counts as a ref, so an unreadable tree is left for git to decide.
func hasLooseRef(dir string) bool {
	found := false
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found || (err != nil && !errors.Is(err, os.ErrNotExist))
}

// IsEmpty reports whether the repo at targetDir has no commits.
//
// This is the local mirror of "an empty GitHub repository" — one that
// was created upstream but never pushed to. Its .git/refs/heads is
// empty and HEAD is unborn, so `git pull` fails with
// "no such ref was fetched". Detecting the state locally lets corral
// treat it as SKIP-with-reason instead of surfacing that git error to
// the user.
//
// A repository is empty when HEAD does not resolve to a commit and no
// branch or tag exists. HEAD alone is not enough: a clone whose HEAD
// names a branch the forge renamed away still holds every other branch
// and tag, and calling it empty would drop it from sync and from mirrors
// with a reason that is false. On any failure — corrupted refs, or the
// target not being a git repo at all — this returns true. Callers should
// have already established that targetDir *is* a git repo (via a
// .git-directory check) before calling; the "not a git repo" case is
// defence-in-depth.
func IsEmpty(ctx context.Context, targetDir string) bool {
	if empty, ok := directIsEmpty(targetDir); ok {
		return empty
	}
	ctx, cancel := withMetadataTimeout(ctx)
	defer cancel()
	// #nosec G204 -- fixed binary; targetDir is a local path.
	head := exec.CommandContext(ctx, gitBinary, "-C", targetDir, "rev-parse", "--verify", "-q", "HEAD^{commit}")
	head.Env = childEnv()
	if head.Run() == nil {
		return false
	}
	// #nosec G204 -- fixed binary and arguments; targetDir is a local path.
	refs := exec.CommandContext(ctx, gitBinary, "-C", targetDir, "for-each-ref", "--count=1", "--format=%(refname)", "refs/heads", "refs/tags")
	refs.Env = childEnv()
	out, err := refs.Output()
	return err != nil || len(bytes.TrimSpace(out)) == 0
}

// RemoteOrigin retrieves the remote origin URL of the target directory by
// invoking `git remote get-url origin`. Prefer RemoteOriginFromConfig on hot
// paths (e.g. orphan detection over hundreds of clones) to avoid the
// per-call cost of spawning a subprocess.
func RemoteOrigin(ctx context.Context, targetDir string) (string, error) {
	ctx, cancel := withMetadataTimeout(ctx)
	defer cancel()
	// #nosec G204 -- fixed "git" binary; targetDir is a local path, not shell input.
	cmd := exec.CommandContext(ctx, gitBinary, "-C", targetDir, "remote", "get-url", "origin")
	cmd.Env = childEnv()
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// RemoteOriginFromConfig parses the `url =` entry under [remote "origin"]
// directly from <targetDir>/.git/config, avoiding the ~5-15ms per-call cost of
// spawning `git remote get-url origin`. Returns the wrapped os.ErrNotExist
// when the config file is absent, and a clear error when the section or key
// is missing. Tolerates blank lines, `#` / `;` comments, indented entries,
// and CRLF line endings.
func RemoteOriginFromConfig(targetDir string) (string, error) {
	gitDir, err := resolveGitDir(targetDir)
	if err != nil {
		return "", err
	}
	configPath := gitConfigPath(gitDir)
	f, err := os.Open(configPath) // #nosec G304 -- path is resolved from targetDir's .git metadata
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	url, found, err := scanOriginURL(f)
	if found {
		return url, nil
	}
	if err != nil {
		return "", err
	}
	return "", fmt.Errorf("origin url not found in %s", configPath)
}

// gitConfigPath returns gitDir/config, or the common directory's config
// when gitDir has none: linked worktrees keep config in the common
// repository directory.
func gitConfigPath(gitDir string) string {
	configPath := filepath.Join(gitDir, "config")
	if _, err := os.Stat(configPath); !errors.Is(err, os.ErrNotExist) {
		return configPath
	}
	if common, ok := commonDir(gitDir); ok {
		return filepath.Join(filepath.Clean(common), "config")
	}
	return configPath
}

// scanOriginURL returns the first `url =` value under [remote "origin"]
// in a git config. found is false when there is none, and err then
// carries any read failure.
func scanOriginURL(r io.Reader) (url string, found bool, err error) {
	var inOrigin bool
	s := bufio.NewScanner(r)
	for s.Scan() {
		if value, ok := originURLLine(strings.TrimSpace(s.Text()), &inOrigin); ok {
			return value, true, nil
		}
	}
	return "", false, s.Err()
}

// originURLLine interprets one trimmed config line, tracking in *inOrigin
// whether the current section is [remote "origin"], and returns the url
// value when the line is that section's url entry.
func originURLLine(line string, inOrigin *bool) (string, bool) {
	if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
		return "", false
	}
	if strings.HasPrefix(line, "[") {
		// A new section ends the previous one. The origin section header
		// can appear as `[remote "origin"]` or with extra whitespace.
		*inOrigin = strings.EqualFold(strings.Join(strings.Fields(line), " "), `[remote "origin"]`)
		return "", false
	}
	if !*inOrigin {
		return "", false
	}
	k, v, ok := strings.Cut(line, "=")
	if !ok || !strings.EqualFold(strings.TrimSpace(k), "url") {
		return "", false
	}
	value := strings.Trim(strings.TrimSpace(v), `"`)
	return strings.ReplaceAll(value, `\\`, `\`), true
}

// Dir resolves targetDir to its Git metadata directory, transparently
// following the `gitdir: ...` pointer that worktrees store in a regular .git
// file. Callers that need to keep a file out of the working tree (and so out
// of `git status`) should place it here rather than beside .git.
func Dir(targetDir string) (string, error) {
	return resolveGitDir(targetDir)
}

// resolveGitDir resolves targetDir/.git to the actual Git metadata directory.
// Worktrees store a `gitdir: ...` pointer in a regular .git file.
func resolveGitDir(targetDir string) (string, error) {
	dotGit := filepath.Join(targetDir, ".git")
	info, err := os.Stat(dotGit)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return dotGit, nil
	}
	b, err := readFile(dotGit) // #nosec G304 -- dotGit is scoped to targetDir
	if err != nil {
		return "", err
	}
	line := strings.TrimSpace(string(b))
	const prefix = "gitdir:"
	if !strings.HasPrefix(strings.ToLower(line), prefix) {
		return "", fmt.Errorf("invalid gitdir file %s", dotGit)
	}
	dir := strings.TrimSpace(line[len(prefix):])
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(targetDir, dir)
	}
	return filepath.Clean(dir), nil
}
