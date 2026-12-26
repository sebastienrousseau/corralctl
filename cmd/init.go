// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/sebastienrousseau/corralctl/internal/engine"
	"github.com/sebastienrousseau/corralctl/internal/forge"
	"github.com/sebastienrousseau/corralctl/internal/github"
	"github.com/spf13/cobra"
)

var (
	initAbs        = filepath.Abs
	initToken      = forge.Token
	initRun        = engine.RunE
	initMkdirAll   = os.MkdirAll
	initLookPath   = exec.LookPath
	initExecutable = os.Executable
)

var initCmd = &cobra.Command{
	Use:   "init [owner]",
	Short: "Set up a workspace and connect an agent to it",
	Long: `Check credentials, choose a workspace, and print how to connect an agent.

Without --yes nothing is created or cloned: with an owner, init lists what a
first sync would clone. With --yes it creates the workspace, and clones the
owner's repositories into it.`,
	Example: `  corralctl init
  corralctl init acme
  corralctl init acme --forge gitlab --base-dir ~/src --yes`,
	Args: cobra.MaximumNArgs(1),
	PreRunE: func(cmd *cobra.Command, _ []string) error {
		if err := validateCommonFlags(cmd); err != nil {
			return err
		}
		_, err := forge.Resolve(forgeName, forgeURL)
		return err
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		root, err := initAbs(baseDir)
		if err != nil {
			return fmt.Errorf("resolving --base-dir: %w", err)
		}
		create := assumeYes && !dryRun
		if err := initWorkspace(root, create); err != nil {
			return err
		}
		printCredentials(cmdContext(cmd))
		var runErr error
		if len(args) > 0 {
			runErr = firstSync(cmdContext(cmd), args[0], root, create)
		}
		// Printed after a failed sync too: the server works on whatever is
		// in the workspace, and it is what the user came for.
		printConnect(root)
		return runErr
	},
}

// initWorkspace reports the workspace directory, creating it if allowed.
func initWorkspace(root string, create bool) error {
	state := "exists"
	if _, err := os.Stat(root); err != nil {
		state = "does not exist yet; --yes creates it"
		if create {
			if err := initMkdirAll(root, 0o750); err != nil {
				return fmt.Errorf("creating the workspace: %w", err)
			}
			state = "created"
		}
	}
	fmt.Printf("Workspace: %s (%s)\n\n", root, state)
	return nil
}

// printCredentials says which forges a credential was found for, and how to
// supply the one the selected forge lacks. It never prints a credential.
func printCredentials(ctx context.Context) {
	selected, _ := forge.Resolve(forgeName, forgeURL) // checked in PreRunE
	fmt.Println("Credentials:")
	for _, name := range forge.Names() {
		found := initToken(ctx, name, github.AuthMode(authMode), selfHostedURL(name, selected.Name())) != ""
		switch {
		case found:
			fmt.Printf("  %-10s found\n", name)
		case name == selected.Name():
			fmt.Printf("  %-10s none: %s\n", name, credentialHint(name))
		default:
			fmt.Printf("  %-10s none\n", name)
		}
	}
	fmt.Println()
}

// selfHostedURL is --forge-url for the forge it was given for.
func selfHostedURL(name, selected string) string {
	if name == selected {
		return forgeURL
	}
	return ""
}

// credentialHint says what a missing credential costs and how to supply it.
// GitHub is not listed anonymously: private repositories would be missing
// from the listing, and prune would take their clones for orphans.
func credentialHint(name string) string {
	if names := forge.EnvTokenNames(name); len(names) > 0 {
		return "public repositories only, under the anonymous rate limit; set " + names[0]
	}
	return "needed to list repositories; run `gh auth login` or set GITHUB_TOKEN"
}

// firstSync previews the owner's first sync, or performs it.
func firstSync(ctx context.Context, owner, root string, create bool) error {
	opts := operationalRunOptions(owner, !create, engine.OutputText)
	opts.BaseDir = root
	if err := initRun(ctx, opts); err != nil {
		fmt.Println()
		return fmt.Errorf("first sync of %s: %w", owner, err)
	}
	if !create {
		fmt.Printf("\nNothing was cloned. To clone these, run the same command with --yes.\n")
	}
	fmt.Println()
	return nil
}

// printConnect prints how to register the MCP server with an agent.
func printConnect(root string) {
	command := mcpCommand(root)
	// Strings in maps and slices always encode.
	config, _ := json.MarshalIndent(map[string]any{
		"mcpServers": map[string]any{
			"corral": map[string]any{"command": command[0], "args": command[1:]},
		},
	}, "", "  ")
	quoted := make([]string, len(command))
	for i, word := range command {
		quoted[i] = shellQuote(word)
	}
	fmt.Printf("Connect Claude Code:\n\n  claude mcp add corral -- %s\n\n", strings.Join(quoted, " "))
	fmt.Printf("Connect Cursor, Cline or another MCP client (mcp.json):\n\n%s\n\n", config)
	fmt.Println("Then ask the agent to list your repositories.")
}

// mcpCommand is the server's command line for root. It names this binary by
// path when `corralctl` alone would not find it, and always names the root:
// the client may start the server with another home directory or config.
func mcpCommand(root string) []string {
	name := "corralctl"
	if _, err := initLookPath(name); err != nil {
		if self, err := initExecutable(); err == nil {
			name = self
		}
	}
	return []string{name, "mcp", "--root", root}
}

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// shellQuote quotes a word for a POSIX shell when it needs it.
func shellQuote(word string) string {
	if shellSafe.MatchString(word) {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

func init() {
	initCmd.Flags().StringVar(&forgeName, "forge", "",
		"hosting service to sync from: "+strings.Join(forge.Names(), ", ")+" (default github)")
	initCmd.Flags().StringVar(&forgeURL, "forge-url", "", "base URL of a self-hosted instance")
	initCmd.Flags().BoolVarP(&assumeYes, "yes", "y", false, "create the workspace and clone the owner's repositories")
	rootCmd.AddCommand(initCmd)
}
