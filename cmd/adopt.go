// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/sebastienrousseau/corralctl/internal/adopt"
	"github.com/sebastienrousseau/corralctl/internal/diag"
	"github.com/sebastienrousseau/corralctl/internal/discover"
	"github.com/sebastienrousseau/corralctl/internal/engine"
	"github.com/sebastienrousseau/corralctl/internal/forge"
	gitutil "github.com/sebastienrousseau/corralctl/internal/git"
	"github.com/sebastienrousseau/corralctl/internal/github"
	"github.com/sebastienrousseau/corralctl/internal/tui"
	"github.com/spf13/cobra"
)

var (
	adoptForge         string
	adoptForgeURL      string
	adoptOwner         string
	adoptVisibility    string
	adoptRelocate      bool
	adoptTargetDir     string
	adoptProtocol      string
	adoptOutput        string
	adoptUntrackedOnly bool
	adoptInteractive   bool
	adoptFinderTags    bool
	adoptTagOnly       bool
	adoptCollection    string
	adoptMaxDepth      int

	// Seams for testing
	adoptDiscoverRun        = discover.Discover
	adoptExecute            = adopt.Execute
	adoptResolveForge       = forge.Resolve
	adoptAsTarget           = forge.AsTarget
	adoptForgeToken         = forge.Token
	adoptFilepathAbs        = filepath.Abs
	adoptWizardRun          = tui.RunAdoptWizard
	adoptApplyCandidateTags = engine.ApplyCandidateFinderTags
	adoptResolveLayout      = engine.ResolveLayoutPath
)

// adoptCmd scans for untracked local repositories, relocates them,
// and optionally provisions and links remote origins.
var adoptCmd = &cobra.Command{
	Use:   "adopt [path]",
	Short: "Discover untracked local repositories and link them to remotes",
	Long: `Scans the filesystem for untracked or unmanaged Git repositories, optionally
relocates them into the corralctl workspace layout, creates remote repositories on
the requested forge (GitHub, GitLab, Gitea, Forgejo, Codeberg, Bitbucket), and
links local repositories to their new remote origin.`,
	Args: cobra.MaximumNArgs(1),
	PreRunE: func(cmd *cobra.Command, args []string) error {
		adoptProtocol = strings.ToLower(strings.TrimSpace(adoptProtocol))
		if adoptProtocol != "https" && adoptProtocol != "ssh" {
			return errors.New("--protocol must be either https or ssh")
		}
		adoptVisibility = strings.ToLower(strings.TrimSpace(adoptVisibility))
		if adoptVisibility != "private" && adoptVisibility != "public" {
			return errors.New("--visibility must be private or public")
		}
		adoptOutput = strings.ToLower(strings.TrimSpace(adoptOutput))
		if !validOperationalOutput(adoptOutput) {
			return errors.New("--output must be text, json, or ndjson")
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmdContext(cmd)
		searchRoot := "."
		if len(args) > 0 {
			searchRoot = args[0]
		}

		absRoot, err := adoptFilepathAbs(searchRoot)
		if err != nil {
			return fmt.Errorf("resolving root directory: %w", err)
		}

		diag.Infof("Scanning for repositories under %s...", absRoot)
		candidates, err := adoptDiscoverRun(ctx, discover.Options{
			BaseDir:       absRoot,
			UntrackedOnly: adoptUntrackedOnly,
			MaxDepth:      adoptMaxDepth,
		})
		if err != nil {
			return fmt.Errorf("discovery failed: %w", err)
		}

		if len(candidates) == 0 {
			diag.Infof("No unmanaged repositories discovered under %s", absRoot)
			return nil
		}

		if adoptFinderTags {
			for _, cand := range candidates {
				isNew := isAdoptCandidateNew(cand, adoptOwner, adoptForge, adoptForgeURL)
				_ = adoptApplyCandidateTags(cand.Path, isNew, cand.DetectedLang)
			}
		}

		if adoptTagOnly {
			taggedCount := 0
			for _, cand := range candidates {
				isNew := isAdoptCandidateNew(cand, adoptOwner, adoptForge, adoptForgeURL)
				if isNew {
					taggedCount++
					diag.Infof("Tagged in macOS Finder [Orange / New Repo]: %s (%s)", cand.Name, cand.Path)
				}
			}
			diag.Infof("Tagged %d repositories in macOS Finder", taggedCount)
			return nil
		}

		if adoptInteractive {
			selected, proceed, wizardErr := adoptWizardRun(ctx, candidates)
			if wizardErr != nil {
				return wizardErr
			}
			if !proceed || len(selected) == 0 {
				return nil
			}
			candidates = selected
		}

		return processAdoption(ctx, candidates)
	},
}

func processAdoption(ctx context.Context, candidates []discover.Candidate) error {
	var targetForge forge.Target
	var targetOpts forge.TargetOptions

	if adoptForge != "" {
		f, err := adoptResolveForge(adoptForge, adoptForgeURL)
		if err != nil {
			return err
		}
		tf, ok := adoptAsTarget(f)
		if !ok {
			return fmt.Errorf("forge %s does not support repository creation", adoptForge)
		}
		targetForge = tf

		tok := adoptForgeToken(ctx, f.Name(), github.AuthModeAuto, adoptForgeURL)
		if tok == "" && !dryRun {
			return fmt.Errorf("no authentication token found for forge %s", f.Name())
		}
		targetOpts = forge.TargetOptions{
			Token:   tok,
			BaseURL: adoptForgeURL,
		}
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetEscapeHTML(false)
	var aggregateResults []adopt.Result

	for _, cand := range candidates {
		newPath := cand.Path
		if adoptRelocate && adoptTargetDir != "" {
			col := adoptCollection
			if col == "" {
				if adoptVisibility == "private" {
					col = "Private"
				} else {
					col = "Public"
				}
			}
			newPath = adoptResolveLayout(adoptTargetDir, col, cand.DetectedLang, cand.Name)
		}

		opts := adopt.Options{
			LocalPath:     cand.Path,
			NewTargetDir:  newPath,
			Forge:         targetForge,
			ForgeOptions:  targetOpts,
			Owner:         adoptOwner,
			RepoName:      cand.Name,
			Private:       adoptVisibility == "private",
			Protocol:      adoptProtocol,
			RelocateLocal: adoptRelocate,
			DryRun:        dryRun,
		}

		res, err := adoptExecute(ctx, opts)
		if err != nil {
			diag.Errorf("Failed to adopt %s: %v", cand.Name, err)
			continue
		}

		switch adoptOutput {
		case string(engine.OutputJSON):
			aggregateResults = append(aggregateResults, res)
		case string(engine.OutputNDJSON):
			_ = encoder.Encode(res)
		default:
			fmt.Printf("✓ [%s] %s -> %s (%s)\n", res.Action, res.RepoName, res.FinalPath, res.RemoteURL)
		}
	}

	if adoptOutput == string(engine.OutputJSON) {
		encoder.SetIndent("", "  ")
		_ = encoder.Encode(aggregateResults)
	}

	return nil
}

func isAdoptCandidateNew(cand discover.Candidate, owner, forgeName, forgeURL string) bool {
	if !cand.HasRemote || strings.TrimSpace(cand.RemoteURL) == "" {
		return true
	}
	if strings.TrimSpace(owner) == "" {
		return false
	}
	identity := gitutil.CanonicalRemote(cand.RemoteURL)
	if identity == "" {
		return true
	}
	var prefixes []string
	if forgeName != "" {
		f, _ := adoptResolveForge(forgeName, forgeURL)
		prefixes = forge.OwnerPrefixes(f, owner, forgeURL, nil)
	} else {
		for _, name := range forge.Names() {
			f, _ := forge.Get(name)
			prefixes = append(prefixes, forge.OwnerPrefixes(f, owner, "", nil)...)
		}
	}
	return !forge.MatchesOwner(identity, prefixes)
}

func init() {
	adoptCmd.Flags().StringVar(&adoptForge, "forge", "", "Destination forge (github, gitlab, gitea, forgejo, codeberg, bitbucket)")
	adoptCmd.Flags().StringVar(&adoptForgeURL, "forge-url", "", "Custom instance URL for self-hosted forges")
	adoptCmd.Flags().StringVar(&adoptOwner, "owner", "", "Target user or organization on the remote forge")
	adoptCmd.Flags().StringVar(&adoptVisibility, "visibility", "private", "Repository visibility (private or public)")
	adoptCmd.Flags().BoolVar(&adoptRelocate, "relocate", false, "Relocate repository into target directory")
	adoptCmd.Flags().StringVar(&adoptCollection, "collection", "", "Target collection directory: Public, Private, Forks, Work (default depends on visibility)")
	adoptCmd.Flags().StringVar(&adoptTargetDir, "target-dir", "", "Target directory when relocating")
	adoptCmd.Flags().StringVar(&adoptProtocol, "protocol", "https", "Transport protocol (https or ssh)")
	adoptCmd.Flags().StringVar(&adoptOutput, "output", "text", "Output format (text, json, ndjson)")
	adoptCmd.Flags().BoolVar(&adoptUntrackedOnly, "untracked-only", true, "Limit discovery to repositories without an origin remote")
	adoptCmd.Flags().IntVar(&adoptMaxDepth, "max-depth", 0, "Maximum directory depth to search for repositories (0 for unlimited)")
	adoptCmd.Flags().BoolVarP(&adoptInteractive, "interactive", "i", false, "display an interactive selector dashboard to pick repositories to adopt")
	adoptCmd.Flags().BoolVar(&adoptFinderTags, "finder-tags", runtime.GOOS == "darwin", "Apply managed macOS Finder Tags to discovered repositories")
	adoptCmd.Flags().BoolVar(&adoptTagOnly, "tag-only", false, "Apply macOS Finder Tags to discovered repositories without relocating or creating remotes")
	adoptCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Report intended actions without making changes")

	rootCmd.AddCommand(adoptCmd)
}
