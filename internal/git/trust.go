// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// A clone's own config can name programs that git runs on ordinary
// commands: a clean filter runs on `git status`, core.sshCommand on a
// fetch, a credential helper on a push. hardeningArgs disarms hooks and
// fsmonitor, but no -c override can disarm every filter driver or
// credential helper without also discarding the user's own global ones.
//
// So, like git's safe.directory, corralctl reads the clone's local config
// files itself (reading runs nothing), and refuses to run git there when
// they name a program, unless the user's global config trusts the path:
//
//	git config --global --add corral.trustLocalConfig /path/to/clone
//
// A value of * trusts every clone. The check covers the clones corralctl
// meets but did not create: an extracted archive, a discovered clone, a
// repository an agent asks it to adopt.

// TrustConfigKey is the global git config key listing trusted clones.
const TrustConfigKey = "corral.trustLocalConfig"

// UntrustedConfigError reports a clone whose local config names programs.
// Keys are normalised names such as "filter.<name>.clean": a subsection
// name or a value is chosen by whoever wrote the config and never
// appears in the message.
type UntrustedConfigError struct {
	Dir  string
	Keys []string
}

// Error names the clone, the risky keys and the global opt-in.
func (e *UntrustedConfigError) Error() string {
	return fmt.Sprintf("refusing to run git in %s: its local config names programs git would run (%s); "+
		"review them with `git config --local --list`, then trust the clone with "+
		"`git config --global --add %s <path>`",
		e.Dir, strings.Join(e.Keys, ", "), TrustConfigKey)
}

// riskyRule is one config key that makes git run a program. bang limits
// the rule to values starting with "!", the form submodule.<name>.update
// uses for a shell command.
type riskyRule struct {
	display string
	bang    bool
}

// riskyConfig is keyed by section.name, or section.*.name for a key that
// takes a subsection. Sections and names are lower-cased, as git treats
// them case-insensitively. gpg.*program is absent: corralctl never signs,
// and hardeningArgs turns signing off.
var riskyConfig = map[string]riskyRule{
	"core.sshcommand":            {display: "core.sshCommand"},
	"core.gitproxy":              {display: "core.gitProxy"},
	"core.pager":                 {display: "core.pager"},
	"core.editor":                {display: "core.editor"},
	"core.askpass":               {display: "core.askPass"},
	"core.alternaterefscommand":  {display: "core.alternateRefsCommand"},
	"sequence.editor":            {display: "sequence.editor"},
	"credential.helper":          {display: "credential.helper"},
	"credential.*.helper":        {display: "credential.<url>.helper"},
	"filter.*.clean":             {display: "filter.<name>.clean"},
	"filter.*.smudge":            {display: "filter.<name>.smudge"},
	"filter.*.process":           {display: "filter.<name>.process"},
	"diff.external":              {display: "diff.external"},
	"diff.*.textconv":            {display: "diff.<name>.textconv"},
	"diff.*.command":             {display: "diff.<name>.command"},
	"merge.*.driver":             {display: "merge.<name>.driver"},
	"remote.*.uploadpack":        {display: "remote.<name>.uploadpack"},
	"remote.*.receivepack":       {display: "remote.<name>.receivepack"},
	"uploadpack.packobjectshook": {display: "uploadpack.packObjectsHook"},
	"submodule.*.update":         {display: "submodule.<name>.update", bang: true},
	"include.path":               {display: "include.path"},
	"includeif.*.path":           {display: "includeIf.<condition>.path"},
}

// trustedLocalConfig returns the clones the user trusts, as cleaned
// absolute paths, or "*". A package variable so tests can stub it.
var trustedLocalConfig = loadTrustedLocalConfig

// loadTrustedLocalConfig reads TrustConfigKey from the user's global
// config only: an entry in a clone's own config would let the clone
// trust itself. It runs only when a clone has already been found risky.
func loadTrustedLocalConfig() map[string]bool {
	// #nosec G204 -- fixed git binary and fixed arguments
	cmd := exec.Command(gitBinary, "config", "--global", "--get-all", TrustConfigKey)
	cmd.Env = childEnv()
	out, _ := cmd.Output() // exit 1 means the key is unset: nothing trusted
	trusted := make(map[string]bool)
	for _, line := range strings.Split(string(out), "\n") {
		if line = strings.TrimSpace(line); line == "*" {
			trusted["*"] = true
		} else if line != "" {
			trusted[cleanAbs(line)] = true
		}
	}
	return trusted
}

// absPath is filepath.Abs, a seam for its working-directory error.
var absPath = filepath.Abs

// cleanAbs makes path absolute and clean, falling back to Clean alone.
func cleanAbs(path string) string {
	if abs, err := absPath(path); err == nil {
		return abs
	}
	return filepath.Clean(path)
}

// checkLocalConfig refuses dir when its local config names a program and
// the user has not trusted it.
func checkLocalConfig(dir string) error {
	keys := localConfigRisks(dir)
	if len(keys) == 0 {
		return nil
	}
	trusted := trustedLocalConfig()
	if trusted["*"] || trusted[cleanAbs(dir)] {
		return nil
	}
	return &UntrustedConfigError{Dir: filepath.Base(dir), Keys: keys}
}

// localConfigRisks returns the normalised risky keys set in dir's local
// and worktree config files, sorted. An unreadable file is itself a
// risk: git might read what corralctl could not.
func localConfigRisks(dir string) []string {
	found := make(map[string]bool)
	for _, path := range localConfigFiles(dir) {
		data, err := os.ReadFile(path) // #nosec G304 -- a config file under the clone being checked
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			found["(unreadable local config)"] = true
			continue
		}
		for _, k := range riskyKeys(string(data)) {
			found[k] = true
		}
	}
	keys := make([]string, 0, len(found))
	for k := range found {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// localConfigFiles names the config files git reads for dir beyond the
// user's and the system's: the repository config and the worktree config.
// dir is a work tree with a .git directory, a linked worktree or
// submodule whose .git file points elsewhere, or a bare repository.
func localConfigFiles(dir string) []string {
	gitDir := filepath.Join(dir, ".git")
	info, err := os.Stat(gitDir)
	switch {
	case err == nil && info.IsDir():
	case err == nil:
		gitDir = readGitFile(dir, gitDir)
	default:
		gitDir = dir // bare repository, or not a repository at all
	}
	common := gitDir
	if data, err := os.ReadFile(filepath.Join(gitDir, "commondir")); err == nil { // #nosec G304 -- under the clone
		common = resolveFrom(gitDir, strings.TrimSpace(string(data)))
	}
	return []string{
		filepath.Join(common, "config"),
		filepath.Join(gitDir, "config.worktree"),
	}
}

// readGitFile follows a "gitdir: <path>" file, returning the path it
// names, or the file's own path when it cannot be read.
func readGitFile(dir, gitFile string) string {
	data, err := os.ReadFile(gitFile) // #nosec G304 -- the clone's own .git file
	if err != nil {
		return gitFile
	}
	target, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir:")
	if !ok {
		return gitFile
	}
	return resolveFrom(dir, strings.TrimSpace(target))
}

// resolveFrom resolves path against base when it is relative.
func resolveFrom(base, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(base, path)
}

// riskyKeys parses git config text far enough to name its risky keys. It
// reads what git's own parser reads: a value ends at a newline that no
// backslash continues, a comment is never continued, several headers may
// share a line, and a leading byte-order mark is skipped. Hiding a key from
// this function would let a clone run a program, so where the two could
// differ it errs towards reporting: a malformed header leaves the section
// empty, which matches no rule (git refuses a malformed file before running
// anything).
func riskyKeys(text string) []string {
	var keys []string
	section, hasSub := "", false
	text = strings.TrimPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "\ufeff")
	for {
		text = strings.TrimLeftFunc(text, unicode.IsSpace)
		switch {
		case text == "":
			return keys
		case text[0] == '#' || text[0] == ';':
			_, text, _ = strings.Cut(text, "\n")
		case text[0] == '[':
			section, hasSub, text = parseHeader(text)
		default:
			var name, value string
			name, value, text = parseEntry(text)
			if k := classifyEntry(section, hasSub, name, value); k != "" {
				keys = append(keys, k)
			}
		}
	}
}

// parseHeader splits a section header off the start of text into its
// lower-cased section, whether it names a subsection, and the text after
// it, where git accepts an entry or another header on the same line. A
// quoted subsection may contain "]". The rest of the line of a malformed
// header is dropped.
func parseHeader(text string) (section string, hasSub bool, rest string) {
	line, after, _ := strings.Cut(text, "\n")
	end := headerEnd(line)
	if end < 0 {
		return "", false, after
	}
	header, rest := line[1:end], text[end+1:]
	if i := strings.IndexByte(header, '"'); i >= 0 {
		return strings.ToLower(strings.TrimSpace(header[:i])), true, rest
	}
	if i := strings.IndexByte(header, '.'); i >= 0 {
		return strings.ToLower(header[:i]), true, rest
	}
	return strings.ToLower(strings.TrimSpace(header)), false, rest
}

// parseEntry splits one entry off the start of text: its name in lower
// case, its value, and the text from the next line on.
func parseEntry(text string) (name, value, rest string) {
	end := strings.IndexAny(text, "=\n")
	if end < 0 {
		end = len(text)
	}
	name, rest = strings.ToLower(strings.TrimSpace(text[:end])), text[end:]
	if strings.HasPrefix(rest, "=") {
		value, rest = parseValue(rest[1:])
	}
	return name, value, rest
}

// parseValue reads a value and returns it unquoted with the text after the
// newline that ends it. A backslash takes the next character with it, so
// one before a newline carries the value on to the next line. An unquoted
// "#" or ";" starts a comment, in which a backslash means nothing. Escapes
// such as \n are not decoded: no rule depends on one.
func parseValue(text string) (value, rest string) {
	var r valueReader
	for i := range len(text) {
		if r.step(text[i]) {
			return r.value.String(), text[i+1:]
		}
	}
	return r.value.String(), ""
}

// valueReader is the state of parseValue between two characters.
type valueReader struct {
	value                    strings.Builder
	quoted, comment, escaped bool
}

// step reads one character and reports whether it ends the value.
func (r *valueReader) step(c byte) bool {
	switch {
	case r.escaped:
		r.escaped = false
		if c != '\n' {
			r.value.WriteByte(c)
		}
	case c == '\n':
		return true
	case r.comment:
	case c == '\\':
		r.escaped = true
	case c == '"':
		r.quoted = !r.quoted
	case !r.quoted && (c == '#' || c == ';'):
		r.comment = true
	default:
		r.value.WriteByte(c)
	}
	return false
}

// headerEnd returns the index of the "]" closing a header, ignoring one
// inside a quoted subsection, or -1.
func headerEnd(line string) int {
	quoted, escaped := false, false
	for i, c := range line {
		switch {
		case escaped:
			escaped = false
		case c == '\\':
			escaped = true
		case c == '"':
			quoted = !quoted
		case c == ']' && !quoted:
			return i
		}
	}
	return -1
}

// classifyEntry returns the display name of a risky entry, or "".
func classifyEntry(section string, hasSub bool, name, value string) string {
	if section == "" {
		return ""
	}
	key := section + "." + name
	if hasSub {
		key = section + ".*." + name
	}
	rule, ok := riskyConfig[key]
	if !ok {
		return ""
	}
	if rule.bang && !strings.HasPrefix(strings.TrimSpace(value), "!") {
		return ""
	}
	return rule.display
}
