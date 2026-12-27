// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/sebastienrousseau/corralctl/internal/engine"
	"github.com/spf13/cobra"
)

var (
	migrateLayout string
	migrateOutput string

	runLayoutMigration = engine.MigrateLayout
)

var migrateCmd = &cobra.Command{
	Use:   "migrate [base_dir]",
	Short: "Move existing clones to another layout",
	Long: `Move the clones in a workspace to another layout.

The default layout is Collection/Language/Name. It has no place for the owner
or the hosting service, so clone refuses to bring a second one into it. Two
built-in layouts have:

  by-owner   acme/Public/Go/tool
  by-forge   Public/Go/gitlab.com/acme/platform/tool

by-owner gives each user or organisation a directory with the default layout
inside. by-forge also keeps apart an owner of one name on two services.

migrate works from the clones on disk and contacts no forge. It checks every
move before making the first: if two clones would share a directory, or a
target exists, nothing moves. A clone outside the layout, or without a
readable origin, stays where it is. A linked worktree filed among the clones
moves with its clone, and one elsewhere is kept working.

clone and plan recognise a workspace arranged by owner. For any other layout
pass the same --layout to them, or set "layout" in the configuration, or the
next run moves the clones back. A template can use Collection, Bucket,
Visibility, Language, Host, Namespace, Owner, Path, Name and FullName.`,
	Example: `  corralctl migrate --layout by-owner --dry-run
  corralctl migrate --dry-run
  corralctl migrate --yes
  corralctl migrate ~/Code --layout '{{.Host}}/{{.Path}}' --dry-run`,
	Args: cobra.MaximumNArgs(1),
	PreRunE: func(_ *cobra.Command, _ []string) error {
		if migrateOutput != "text" && migrateOutput != "json" {
			return errors.New("--output must be text or json")
		}
		if !dryRun && !assumeYes {
			return errors.New("migrate requires --yes; use --dry-run to preview")
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		moves, err := runLayoutMigration(cmdContext(cmd), resolvedBaseDir(args), migrateLayout, dryRun)
		if moves == nil && err != nil {
			return err
		}
		if migrateOutput == "json" {
			return errors.Join(writeJSON(os.Stdout, moves), err)
		}
		printLayoutMoves(moves)
		return err
	},
}

// printLayoutMoves writes one line per clone and a total.
func printLayoutMoves(moves []engine.LayoutMove) {
	counts := map[string]int{}
	for _, m := range moves {
		counts[m.Action]++
		line := fmt.Sprintf("%-8s %s", m.Action, m.From)
		if m.To != "" {
			line += " -> " + m.To
		}
		if m.Message != "" {
			line += ": " + m.Message
		}
		fmt.Println(line)
	}
	fmt.Printf("%d to move, %d moved, %d kept, %d failed\n",
		counts["DRY-RUN"], counts["MOVE"], counts["KEEP"], counts["ERROR"])
}

func init() {
	migrateCmd.Flags().StringVar(&migrateLayout, "layout", engine.ByForgeLayout,
		"layout to move to: by-owner, by-forge, or a template")
	migrateCmd.Flags().StringVar(&migrateOutput, "output", "text", "output format: text or json")
	migrateCmd.Flags().BoolVarP(&assumeYes, "yes", "y", false, "move the clones")
	rootCmd.AddCommand(migrateCmd)
}
