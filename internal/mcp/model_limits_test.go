// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mcp

import (
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/sebastienrousseau/corralctl/internal/leanvec"
)

// proofs/Corralctl/Tasks.lean: a task ends as what happened, stays that way,
// and is offered only to a client that asked.
func TestTasksMatchModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "task-end", 4) {
		if got := taskOutcome(r.Bool(0), r.Bool(1), r.Bool(2)); string(got) != r.Cols[3] {
			t.Errorf("%q: taskOutcome = %s", r.Cols, got)
		}
	}
	for _, r := range leanvec.Rows(t, "task-kept", 3) {
		if got := taskExpired(taskStatus(r.Cols[0]), time.Duration(r.Int(1))*time.Second); got != r.Bool(2) {
			t.Errorf("%q: taskExpired = %t", r.Cols, got)
		}
	}
	for _, r := range leanvec.Rows(t, "task-client", 3) {
		caps := &mcp.ClientCapabilities{}
		if r.Bool(1) {
			caps.Extensions = map[string]any{tasksExtension: struct{}{}}
		}
		if got := declaresTasks(r.Text(0), caps); got != r.Bool(2) {
			t.Errorf("%q: declaresTasks = %t", r.Cols, got)
		}
	}
}

// proofs/Corralctl/Limits.lean: no request passes its cap.
func TestClampsMatchModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "clamps", 4) {
		n := r.Int(0)
		if s, y, f, w := clampSearchLimit(n), symbolLimit(n), clampFanOut(n), clampWorkers(n); s != r.Int(1) || y != r.Int(1) || f != r.Int(2) || w != r.Int(3) {
			t.Errorf("%q: search %d, symbols %d, fan-out %d, workers %d", r.Cols, s, y, f, w)
		}
	}
}

// proofs/Corralctl/Names.lean: no branch is an option or names a parent.
func TestBranchNamesMatchModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "names", 5) {
		name := r.Text(0)
		if strings.TrimSpace(name) != name {
			continue // cleanBranch trims first; the model starts after that
		}
		if got, err := cleanBranch(name); (err == nil) != r.Bool(4) || (err == nil && got != name) {
			t.Errorf("cleanBranch(%q) = %q, %v; model %s", name, got, err, r.Cols[4])
		}
	}
}

func TestTraceIDsMatchModel(t *testing.T) {
	for _, r := range leanvec.Rows(t, "hex", 4) {
		if got := isValidHex(r.Text(0), 40); got != r.Bool(2) {
			t.Errorf("isValidHex(%q) = %t", r.Text(0), got)
		}
	}
}
