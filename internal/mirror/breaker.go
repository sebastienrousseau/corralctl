// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mirror

import (
	"fmt"
	"strings"
	"sync"
)

// breakerThreshold is how many consecutive connection failures stop a run
// from dialling a destination again. Whoami already proved the forge's API
// answers; this covers the git transport, which can fail on its own, as
// when a forge advertises an SSH port its host no longer listens on. One
// such night produced 307 identical errors over eleven minutes; five
// is enough to know.
const breakerThreshold = 5

// transportSignatures are the phrases, lower-cased, by which git and ssh
// report that the destination could not be reached at all, as opposed to
// a refusal about one repository.
var transportSignatures = []string{
	"connection refused",
	"connection timed out",
	"connection reset",
	"could not resolve host",
	"network is unreachable",
	"no route to host",
	"host key verification failed",
	"kex_exchange_identification",
	"failed to connect to",
}

// breaker counts one destination's consecutive connection failures. Any
// successful push resets it; a failure that is about the repository, not
// the connection, leaves it as it was.
type breaker struct {
	mu    sync.Mutex
	run   int
	cause string
}

// tripped reports the cause once the breaker has opened.
func (b *breaker) tripped() (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.cause, b.cause != ""
}

// record folds one outcome in and returns the cause when this outcome is
// the one that opens the breaker, so exactly one caller reports it.
func (b *breaker) record(res Result) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if res.Action == ActionMirror {
		b.run = 0
		return ""
	}
	line := transportLine(res.Message)
	if res.Action != ActionError || line == "" || b.cause != "" {
		return ""
	}
	b.run++
	if b.run < breakerThreshold {
		return ""
	}
	b.cause = line
	return line
}

// transportLine returns the line of msg that reports a connection
// failure, trimmed and bounded, or "".
func transportLine(msg string) string {
	for _, line := range strings.Split(msg, "\n") {
		lower := strings.ToLower(line)
		for _, sig := range transportSignatures {
			if strings.Contains(lower, sig) {
				return bound(strings.TrimSpace(line), 200)
			}
		}
	}
	return ""
}

// bound cuts s to at most n bytes on a rune boundary.
func bound(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !isRuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

func isRuneStart(b byte) bool { return b&0xC0 != 0x80 }

// sshPortHint follows a connection failure over SSH, where the usual
// cause is a forge advertising a port its host no longer listens on.
const sshPortHint = "; if the forge advertises an SSH port its host does not listen on, " +
	"push over HTTPS with --protocol https, or set the port for that host in ~/.ssh/config"

// tripMessage is the one destination-level line a tripped breaker emits.
func tripMessage(d resolved, cause string) string {
	hint := ""
	if d.Protocol == "ssh" {
		hint = sshPortHint
	}
	return fmt.Sprintf("stopped pushing to %s after %d consecutive connection failures; "+
		"its remaining repositories are not attempted: %s%s", d.Name, breakerThreshold, cause, hint)
}

// notAttempted is the result for a repository a tripped breaker skips.
func notAttempted(r Repo, d resolved, cause string) Result {
	return Result{Repo: r.Name, Destination: d.Name, Action: ActionError,
		Message: "not attempted: " + d.Name + " is unreachable (" + cause + ")"}
}
