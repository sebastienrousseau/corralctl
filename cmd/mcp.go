// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sebastienrousseau/corralctl/internal/mcp"
	"github.com/sebastienrousseau/corralctl/internal/version"
	"github.com/spf13/cobra"
)

var (
	mcpRoot                       string
	mcpEnableMutations            bool
	mcpEnableDestructiveMutations bool
	mcpSymbolCache                string
	mcpAuditLog                   string
	mcpAllowFileExts              string
	mcpHTTP                       string
	mcpTransport                  string
	mcpHost                       string
	mcpPort                       int
	mcpAllowRemote                bool
	mcpNoConfirmDeletes           bool
	mcpToken                      string
	mcpTokenFile                  string
	mcpAllowedOrigins             string
	mcpWatch                      bool
	mcpMetricsAddr                string
	mcpMetricsPort                int
	mcpTraceFile                  string
	mcpForgeURLs                  []string
)

// mcpCmd registers the `corralctl mcp` subcommand. It runs a Model
// Context Protocol server over stdio so AI coding agents (Claude Code,
// Cursor, Cline, Codex CLI, etc.) can introspect the local Corral-
// organised workspace without making any network calls.
//
// Stdio is reserved for the JSON-RPC protocol stream by the MCP spec;
// every diagnostic this command emits goes to stderr.
var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Run the corral-mcp server (Model Context Protocol over stdio, HTTP or SSE).",
	Long: `Start the Corral MCP server on stdio, or over HTTP with --transport.

The server exposes the local Corral-organised workspace (cloned
repositories under the configured base directory) to AI coding agents
through eleven read-only tools and four resources. No network calls are
made and no forge API is contacted.

Tools:
  corral_find_symbol        - where a symbol is defined, across EVERY clone
  corral_search_code        - where text appears, across EVERY clone
  corral_repo_overview      - one repository's shape in a single call
  corral_list_repos         - filter clones by visibility/language/name
  corral_find_repo          - resolve a fuzzy name to one clone
  corral_get_repo_metadata  - detailed info incl. current branch
  corral_status_summary     - aggregate counts by visibility + language
  corral_workspace_index    - full workspace index as JSON
  corral_graph_dependencies - analyze cross-repo package dependencies
  corral_doctor             - audit workspace health and git status
  corral_discover_repos     - find unmanaged and untracked repositories

The root is --root, then --base-dir, then $HOME/Code. It need not exist
when the server starts: initialize and tools/list still answer, and each
tool call returns an error naming the missing directory until it is
created.

corral_find_symbol is the one a single-repository code index cannot
offer: it resolves a function, method, type, interface, constant or
variable across the whole workspace at once. Go, Python, TypeScript,
JavaScript, Rust, C, C++, Java, Kotlin, Swift and Protocol Buffers
sources are indexed.

corral_search_code is its counterpart: find_symbol answers where
something is declared, search_code answers where it is written - call
sites, configuration keys, the error string from a ticket. Only files
the file resource would serve are searched, so a credential file can
never match.

Write tools, registered only with --enable-mutations, and audited:
  corral_sync_repo         - git pull one clone
  corral_clone_repo        - clone into the workspace
  corral_adopt_repo        - adopt untracked repository into workspace
  corral_create_worktree   - create isolated worktree in .git/corral-worktrees
  corral_release_worktree  - remove isolated worktree after branch work
  corral_prune_worktrees   - prune stale or temporary agent worktrees
  corral_delete_repo       - remove one clone; additionally requires
                             --enable-destructive-mutations, and refuses
                             when the clone holds uncommitted, unpushed,
                             stashed, gitignored or submodule work

Those refusals stop mistakes, not intent: an agent talked into deleting
the one clone with no unpublished work passes every check. So each
deletion is also put to a person over MCP elicitation before it runs.
A client that cannot ask its user anything cannot delete.
--no-confirm-deletes removes this, and suits only an unattended
workspace you are willing to lose.

Transport:
  Default is stdio - the client launches this process and talks to it
  over the pipe; there is no listening port. The other two listen on
  --host and --port, for a client that connects to a server somebody
  else started:

    --transport streamable-http   Streamable HTTP at /mcp. One endpoint
                                  speaks both current protocol revisions:
                                  2026-07-28 (stateless, server/discover)
                                  and 2025-11-25 (initialize and
                                  Mcp-Session-Id).
    --transport sse               The legacy HTTP+SSE transport
                                  (protocol 2024-11-05) at /sse, for a
                                  host that still expects it.

  --http HOST:PORT is the older spelling of --transport streamable-http
  and still works; --host and --port are the way to say it now.

  The address must be on loopback. This server exposes every repository
  under its root, so --host 0.0.0.0 - or --http :7777, which binds
  every interface - is refused. --allow-remote overrides that, and only
  with a bearer token (--token-file FILE or CORRAL_MCP_TOKEN): a
  request without it is answered 401. The server speaks plain HTTP, so
  a remote listener needs a TLS-terminating proxy in front of it.

Resources:
  corral://workspace/index
  corral://repo/{owner}/{name}/state
  corral://repo/{owner}/{name}/tree
  corral://repo/{owner}/{name}/file/{path}

Install in Claude Code:
  claude mcp add corral -- corralctl mcp

Install in Cursor / Cline (mcp.json snippet):
  {
    "mcpServers": {
      "corral": {
        "command": "corralctl",
        "args": ["mcp"]
      }
    }
  }`,
	RunE: runMCP,
}

// mcpServer is the subset of the internal/mcp.Server API runMCP touches.
// Extracted as an interface so the unit test can stand up a stub without
// spinning up a real stdio server that would block forever on the
// test's os.Stdin.
type mcpServer interface {
	Root() string
	MutationsEnabled() bool
	AuditLogPath() string
	TraceLogPath() string
	ServeStdio() error
	ServeHTTP(ctx context.Context, addr string) error
	ServeSSE(ctx context.Context, addr string) error
}

// mcpNewServer is indirected through a package var so unit tests can
// exercise runMCP's validation, wiring, and error-propagation paths
// without depending on the mcp-go library's stdio loop. Production
// callers get the real constructor.
var mcpNewServer = func(opts mcp.ServerOptions) (mcpServer, error) {
	return mcp.NewServer(opts)
}

var (
	absMCPPath = filepath.Abs
	statMCP    = os.Stat
)

func runMCP(cmd *cobra.Command, args []string) error {
	abs, err := resolveMCPRoot()
	if err != nil {
		return err
	}

	kind, addr, err := resolveTransport(mcpTransport, mcpHTTP, mcpHost, mcpPort)
	if err != nil {
		return err
	}

	token, err := resolveMCPToken()
	if err != nil {
		return err
	}

	metricsAddr := resolveMetricsAddr()
	if err := checkBinds(kind, addr, metricsAddr, abs, token); err != nil {
		return err
	}

	srv, err := mcpNewServer(mcp.ServerOptions{
		Root:                       abs,
		Version:                    Version,
		EnableMutations:            mcpEnableMutations,
		EnableDestructiveMutations: mcpEnableDestructiveMutations,
		ConfirmDeletes:             !mcpNoConfirmDeletes,
		AuditLogPath:               mcpAuditLog,
		AllowFileExts:              parseCSV(mcpAllowFileExts),
		SymbolCacheDir:             mcpSymbolCache,
		AuthToken:                  token,
		AllowedOrigins:             parseCSV(mcpAllowedOrigins),
		WatchWorkspace:             mcpWatch,
		MetricsAddr:                metricsAddr,
		TraceLogPath:               mcpTraceFile,
		ForgeURLs:                  mcpForgeURLs,
	})
	if err != nil {
		return fmt.Errorf("constructing mcp server: %w", err)
	}

	printMCPBanner(srv, metricsAddr)
	if err := serveMCP(cmd, srv, kind, addr); err != nil {
		return fmt.Errorf("mcp server: %w", err)
	}
	return nil
}

// checkBinds refuses a listener on a routable address unless the operator
// asked for one with --allow-remote and set a bearer token. Without the
// token, --allow-remote would publish every repository under the root to
// anyone who can reach the port. A routable listener that passes is still
// plain HTTP, and says so on stderr.
func checkBinds(kind transportKind, addr, metricsAddr, abs, token string) error {
	var routable []string
	if kind != transportStdio && !loopbackOnly(addr) {
		if !mcpAllowRemote {
			return fmt.Errorf(
				"listening on %s would accept connections from other machines: the server "+
					"exposes every repository under %s, and with mutations enabled it can "+
					"change them.\n\n"+
					"Use a loopback address (--host 127.0.0.1 or --host localhost), or pass "+
					"--allow-remote with a bearer token and put a TLS-terminating proxy in front of it",
				addr, abs)
		}
		routable = append(routable, addr)
	}
	if metricsAddr != "" && !loopbackOnly(metricsAddr) {
		if !mcpAllowRemote {
			return fmt.Errorf("metrics address %s must be on loopback (use --allow-remote with a bearer token to override)", metricsAddr)
		}
		routable = append(routable, metricsAddr)
	}
	if len(routable) == 0 {
		return nil
	}
	if token == "" {
		return fmt.Errorf(
			"--allow-remote needs a bearer token: listening on %s without one lets anyone "+
				"who can reach it read every repository under %s.\n\n"+
				"Set CORRAL_MCP_TOKEN or pass --token-file with a path to a file holding the token",
			strings.Join(routable, " and "), abs)
	}
	fmt.Fprintf(os.Stderr, "corral-mcp: %s is reachable from other machines over plain HTTP; "+
		"the bearer token and every response cross the network unencrypted. "+
		"Put a TLS-terminating proxy in front of it\n", strings.Join(routable, " and "))
	return nil
}

// resolveMCPToken reads the bearer token from --token-file, then
// CORRAL_MCP_TOKEN, then --token. --token still works, but anything on
// argv is readable by every user on the machine through ps, so it warns.
func resolveMCPToken() (string, error) {
	if mcpTokenFile != "" {
		if mcpToken != "" {
			return "", fmt.Errorf("--token and --token-file both name a token; pass only --token-file")
		}
		b, err := os.ReadFile(filepath.Clean(mcpTokenFile))
		if err != nil {
			return "", fmt.Errorf("reading --token-file: %w", err)
		}
		token := strings.TrimSpace(string(b))
		if token == "" {
			return "", fmt.Errorf("--token-file %s is empty", mcpTokenFile)
		}
		return token, nil
	}
	if mcpToken != "" {
		fmt.Fprintf(os.Stderr, "corral-mcp: --token is deprecated: other users can read it in the process list; "+
			"use --token-file or CORRAL_MCP_TOKEN\n")
		return mcpToken, nil
	}
	return os.Getenv("CORRAL_MCP_TOKEN"), nil
}

// resolveMCPRoot picks the directory the server sandboxes itself to
// (--root, then --base-dir, then the default) and checks that it is an
// accessible directory.
//
// A root that does not exist yet is not an error: the server starts, says
// so on stderr, and answers each tool call with what is missing (see
// internal/mcp/root_check.go). A client launched before the workspace is
// created then gets a handshake and an actionable tool error instead of a
// process that exits. A path that exists but is not a directory, or cannot
// be read, is still refused here: that is a mistake to fix, not a
// workspace still to come.
func resolveMCPRoot() (string, error) {
	root := mcpRoot
	if root == "" {
		root = baseDir
	}
	if root == "" {
		root = defaultBaseDir()
	}
	abs, err := absMCPPath(root)
	if err != nil {
		return "", fmt.Errorf("resolving root %q: %w", root, err)
	}
	info, err := statMCP(abs)
	if errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "corral-mcp: root %s does not exist; every tool call will say so until it is created "+
			"or --root/--base-dir names another directory\n", abs)
		return abs, nil
	}
	if err != nil {
		return "", fmt.Errorf("root %q is not accessible: %w", abs, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("root %q is not a directory", abs)
	}
	return abs, nil
}

// resolveMetricsAddr folds --metrics-addr and --metrics-port into one
// address; --metrics-port alone binds 127.0.0.1.
func resolveMetricsAddr() string {
	if mcpMetricsPort > 0 && mcpMetricsAddr == "" {
		return net.JoinHostPort("127.0.0.1", strconv.Itoa(mcpMetricsPort))
	}
	return mcpMetricsAddr
}

// printMCPBanner writes the startup lines to stderr; stdout is the
// protocol stream. The audit-log path is surfaced so an operator setting
// up the flow can immediately grep it for the first mutation.
func printMCPBanner(srv mcpServer, metricsAddr string) {
	auditNote := "off"
	if p := srv.AuditLogPath(); p != "" {
		auditNote = p
	}
	traceNote := "off"
	if p := srv.TraceLogPath(); p != "" {
		traceNote = p
	}
	fmt.Fprintf(os.Stderr, "corral-mcp %s starting; root=%s mutations=%t destructive=%t audit=%s trace=%s\n",
		version.Display(Version), srv.Root(), srv.MutationsEnabled(), mcpEnableDestructiveMutations, auditNote, traceNote)

	if metricsAddr != "" {
		fmt.Fprintf(os.Stderr, "corral-mcp: metrics listener running on http://%s%s\n",
			metricsAddr, mcp.MetricsEndpoint)
	}

	if mcpHTTP != "" {
		fmt.Fprintf(os.Stderr, "corral-mcp: --http is deprecated; use --transport streamable-http --host HOST --port PORT\n")
	}
}

// serveMCP runs the chosen transport until it stops.
func serveMCP(cmd *cobra.Command, srv mcpServer, kind transportKind, addr string) error {
	switch kind {
	case transportStreamableHTTP:
		fmt.Fprintf(os.Stderr, "corral-mcp listening on http://%s%s (streamable HTTP; protocol 2026-07-28 and 2025-11-25)\n",
			addr, mcp.StreamableEndpoint)
		return srv.ServeHTTP(cmdContext(cmd), addr)
	case transportSSE:
		fmt.Fprintf(os.Stderr, "corral-mcp listening on http://%s%s (legacy HTTP+SSE; protocol 2024-11-05)\n",
			addr, mcp.SSEEndpoint)
		return srv.ServeSSE(cmdContext(cmd), addr)
	default:
		return srv.ServeStdio()
	}
}

// transportKind is which of the three ways in the server was asked for.
type transportKind string

const (
	transportStdio          transportKind = "stdio"
	transportStreamableHTTP transportKind = "streamable-http"
	transportSSE            transportKind = "sse"
)

// resolveTransport folds --transport, --host, --port and the older --http
// into one decision: which transport, and for a listening one, the address.
//
// --http predates the other three and is kept so a configured client keeps
// working. It names the streamable transport and its address in one flag,
// so it cannot be combined with --transport sse, and it takes the address
// over --host/--port rather than merging with them: a user who typed
// 127.0.0.1:7777 meant that, not port 7777 on whatever --host defaults to.
func resolveTransport(transport, httpAddr, host string, port int) (transportKind, string, error) {
	kind := transportKind(transport)
	switch kind {
	case transportStdio, transportStreamableHTTP, transportSSE:
	default:
		return "", "", fmt.Errorf("--transport %q is not one of stdio, streamable-http, sse", transport)
	}
	if httpAddr != "" {
		if kind == transportSSE {
			return "", "", fmt.Errorf("--http names the streamable-http transport and cannot be combined with --transport sse")
		}
		return transportStreamableHTTP, httpAddr, nil
	}
	if kind == transportStdio {
		return transportStdio, "", nil
	}
	if port < 1 || port > 65535 {
		return "", "", fmt.Errorf("--port %d is not a TCP port (1-65535)", port)
	}
	if host == "" {
		return "", "", fmt.Errorf("--host must name an interface; an empty host binds every one")
	}
	return kind, net.JoinHostPort(host, strconv.Itoa(port)), nil
}

// loopbackOnly reports whether addr binds only to the local machine.
//
// The server exposes a developer's entire workspace (and, with mutations
// on, writes to it), and its only authentication is an optional bearer
// token over plain HTTP. Binding that to a routable interface publishes
// it, so a non-loopback address has to be
// asked for rather than arrived at by typing ":7777" and not thinking
// about the empty host.
func loopbackOnly(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	switch host {
	case "localhost":
		return true
	case "":
		// ":7777" binds every interface, which is the case most likely to
		// be typed by accident.
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func init() {
	mcpCmd.Flags().StringVar(&mcpRoot, "root", "", "absolute path the server sandboxes itself to (defaults to --base-dir, then $HOME/Code)")
	mcpCmd.Flags().BoolVar(&mcpEnableMutations, "enable-mutations", false, "unlock the write tools (corral_sync_repo, corral_clone_repo, corral_adopt_repo, corral_create_worktree, corral_release_worktree, corral_prune_worktrees). Every mutation is logged to the audit trail")
	mcpCmd.Flags().BoolVar(&mcpEnableDestructiveMutations, "enable-destructive-mutations", false, "additionally unlock corral_delete_repo. Refuses when uncommitted or unpushed changes exist. Requires --enable-mutations")
	mcpCmd.Flags().StringVar(&mcpTransport, "transport", string(transportStdio),
		"how clients reach the server: stdio, streamable-http (/mcp) or sse (/sse, the legacy HTTP+SSE transport)")
	mcpCmd.Flags().StringVar(&mcpHost, "host", "127.0.0.1",
		"interface to listen on for an HTTP transport")
	mcpCmd.Flags().IntVar(&mcpPort, "port", 8000,
		"TCP port to listen on for an HTTP transport")
	mcpCmd.Flags().StringVar(&mcpHTTP, "http", "",
		"deprecated: serve Streamable HTTP on this HOST:PORT; the same as --transport streamable-http with --host and --port")
	mcpCmd.Flags().BoolVar(&mcpAllowRemote, "allow-remote", false,
		"permit a non-loopback --host, --http or --metrics-addr address. Requires a bearer token (--token-file or CORRAL_MCP_TOKEN); serves plain HTTP, so put a TLS-terminating proxy in front")
	mcpCmd.Flags().BoolVar(&mcpNoConfirmDeletes, "no-confirm-deletes", false,
		"delete without asking a person to confirm. Only for an unattended workspace you are willing to lose")
	mcpCmd.Flags().StringVar(&mcpAllowFileExts, "allow-file-ext", "",
		"comma-separated extra file extensions the file resource may serve (e.g. \"tpl,hbs\"). Cannot re-enable credential files")
	mcpCmd.Flags().StringVar(&mcpSymbolCache, "symbol-cache", "",
		"where to persist the symbol index between runs (defaults to $XDG_CACHE_HOME/corral/symbols; \"off\" disables it)")
	mcpCmd.Flags().StringArrayVar(&mcpForgeURLs, "forge-url", nil,
		"self-hosted forge instance corral_adopt_repo may target (repeatable). Without it, only each forge's public instance is accepted")
	mcpCmd.Flags().StringVar(&mcpAuditLog, "audit-log", "", "path to the mutation audit log (defaults to $XDG_STATE_HOME/corral/mutations.log or ~/.local/state/corral/mutations.log)")
	mcpCmd.Flags().StringVar(&mcpToken, "token", "",
		"deprecated: bearer token required for HTTP and SSE requests. Visible to other users in the process list; use --token-file or CORRAL_MCP_TOKEN")
	mcpCmd.Flags().StringVar(&mcpTokenFile, "token-file", "",
		"file holding the bearer token required for HTTP and SSE requests (or set CORRAL_MCP_TOKEN). Required with --allow-remote")
	mcpCmd.Flags().StringVar(&mcpAllowedOrigins, "allowed-origins", "",
		"comma-separated origins a browser client may connect from over HTTP and SSE (e.g. http://localhost:6274). No origin is allowed by default, loopback included")
	mcpCmd.Flags().BoolVar(&mcpWatch, "watch", true,
		"watch the workspace for filesystem changes and invalidate the cache in real time")
	mcpCmd.Flags().StringVar(&mcpMetricsAddr, "metrics-addr", "",
		"host:port for dedicated Prometheus telemetry listener (e.g. 127.0.0.1:9090)")
	mcpCmd.Flags().IntVar(&mcpMetricsPort, "metrics-port", 0,
		"TCP port for dedicated Prometheus telemetry listener on 127.0.0.1")
	mcpCmd.Flags().StringVar(&mcpTraceFile, "trace-file", "",
		"path to write structured JSONL interaction traces (empty disables tracing)")
	rootCmd.AddCommand(mcpCmd)
}
