// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package git

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// A clone cancelled while the server says nothing must return within
// the delay and leave no folder behind. Without one, git's transport helper
// kept the output open and Clone waited for the server.
func TestCancelledCloneReturnsAndCleansUp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows has no signal that lets git clean up")
	}
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		conn, err := silent.Accept()
		cancel() // git is now waiting for an answer
		if err == nil {
			defer func() { _ = conn.Close() }()
			_, _ = conn.Read(make([]byte, 1<<16))
			_, _ = conn.Read(make([]byte, 1)) // until git hangs up
		}
	}()
	defer func() { _ = silent.Close() }()

	target := filepath.Join(t.TempDir(), "clone")
	start := time.Now()
	if err := Clone(ctx, "http://"+silent.Addr().String()+"/a.git", target, CloneOptions{}); err == nil {
		t.Error("a cancelled clone reported success")
	}
	if took := time.Since(start); took >= 3*gitStopDelay {
		t.Errorf("returned after %v", took)
	}
	if _, err := os.Stat(target); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the half-made clone is still there: %v", err)
	}
}

func TestStopGentlyOnAFinishedProcess(t *testing.T) {
	cmd := exec.CommandContext(context.Background(), gitBinary, "version")
	stopGently(cmd)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	// os.ErrProcessDone, or on Windows what killing a released handle says.
	if err := cmd.Cancel(); err == nil {
		t.Error("Cancel of a finished process reported success")
	}
}
