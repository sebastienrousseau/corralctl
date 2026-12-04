// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mcp

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The server starts whether or not its root exists. A client launched on a
// machine with no workspace yet (a registry's build check, a fresh laptop)
// gets the handshake and the tool list, and every tool call is answered
// with what is missing and how to point the server at a workspace. The
// root itself is resolved once, by the cmd layer, and never changes; only
// whether it is usable is checked, at each call, so creating the directory
// is enough and no restart is needed.

// statRoot is os.Stat, indirected so a test can produce the stat failure
// that is neither "missing" nor "not a directory".
var statRoot = os.Stat

// rootHint says how to give the server a workspace.
const rootHint = `create it, or start "corralctl mcp" with --root DIR or --base-dir DIR ` +
	`(or set "base-dir" in the "defaults" block of the config file)`

// rootProblem returns why root cannot serve as the workspace, or "" when it
// is a directory.
func rootProblem(root string) string {
	info, err := statRoot(root)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Sprintf("workspace root %q does not exist: %s", root, rootHint)
	case err != nil:
		return fmt.Sprintf("workspace root %q is not accessible (%v): %s", root, err, rootHint)
	case !info.IsDir():
		return fmt.Sprintf("workspace root %q is not a directory: %s", root, rootHint)
	}
	return ""
}

// rootMiddleware answers a call to any of this server's tools with a tool
// error while the root is unusable. Every tool reads or writes under the
// root, so none can do anything useful without it, and without this check
// each would fail with whichever stat or argument error it reached first.
func (s *Server) rootMiddleware() mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			call, ok := req.(*mcp.CallToolRequest)
			if !ok || !s.hasTool(call.Params.Name) {
				return next(ctx, method, req)
			}
			problem := rootProblem(s.opts.Root)
			if problem == "" {
				return next(ctx, method, req)
			}
			return &mcp.CallToolResult{
				IsError: true,
				Content: []mcp.Content{&mcp.TextContent{Text: problem}},
			}, nil
		}
	}
}
