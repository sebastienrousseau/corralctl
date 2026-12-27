// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"context"
	"testing"
)

// A worker with nothing left to read must still stop when the run does. In a
// whole run the queue closes at the same moment, and which of the two a
// worker sees is chance.
func TestExecWorkerStopsWithTheRun(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	execWorker(ctx, nil, execOptions{}, func(r execResult) { t.Errorf("ran %+v", r) })
}
