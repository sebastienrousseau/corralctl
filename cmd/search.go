// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	corralmcp "github.com/sebastienrousseau/corralctl/internal/mcp"
	"github.com/sebastienrousseau/corralctl/internal/search"
	"github.com/spf13/cobra"
)

var (
	searchRepoFlag      string
	searchLangFlag      string
	searchRegex         bool
	searchCaseSensitive bool
	searchIncludeTests  bool
	searchMax           int
	searchPathGlob      string
	searchOutput        string
	searchJSON          bool

	searchScan   = corralmcp.Scan
	searchRepoOp = search.SearchRepo
)

// SearchHitDetail represents a single line match in a repository file.
type SearchHitDetail struct {
	Repo   string `json:"repo"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	Text   string `json:"text"`
}

// SearchResultReport contains the full search results for JSON output.
type SearchResultReport struct {
	Pattern       string            `json:"pattern"`
	TotalHits     int               `json:"total_hits"`
	ReposSearched int               `json:"repos_searched"`
	FilesSearched int               `json:"files_searched"`
	Truncated     bool              `json:"truncated"`
	Hits          []SearchHitDetail `json:"hits"`
}

var searchCmd = &cobra.Command{
	Use:   "search <pattern> [base_dir]",
	Short: "Search file contents across repositories in the workspace",
	Long:  "Search file contents across repositories in the Corral workspace, matching against source and documentation files.",
	Args:  cobra.RangeArgs(1, 2),
	PreRunE: func(cmd *cobra.Command, args []string) error {
		if searchOutput != "" && searchOutput != "text" && searchOutput != "json" {
			return errors.New("--output must be text or json")
		}
		if searchMax <= 0 {
			return errors.New("--max must be greater than 0")
		}
		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		pattern := args[0]
		root := resolvedBaseDir(nil)
		if len(args) > 1 {
			root = resolvedBaseDir(args[1:])
		}
		return runSearch(cmdContext(cmd), root, pattern)
	},
}

func runSearch(ctx context.Context, root, pattern string) error {
	idx, err := searchScan(root)
	if err != nil {
		return err
	}

	targets, err := selectSearchTargets(idx)
	if err != nil {
		return err
	}

	matcher, err := search.Compile(search.Query{
		Pattern:       pattern,
		Regex:         searchRegex,
		CaseSensitive: searchCaseSensitive,
		PathGlob:      searchPathGlob,
		IncludeTests:  searchIncludeTests,
		MaxHits:       searchMax,
	})
	if err != nil {
		return err
	}

	if len(targets) == 0 {
		if searchJSON || searchOutput == "json" {
			return writeJSON(os.Stdout, SearchResultReport{
				Pattern: pattern,
				Hits:    []SearchHitDetail{},
			})
		}
		fmt.Println("No repositories found to search.")
		return nil
	}

	report := searchTargets(ctx, targets, matcher)
	report.Pattern = pattern
	report.TotalHits = len(report.Hits)

	if searchJSON || searchOutput == "json" {
		return writeJSON(os.Stdout, report)
	}
	printSearchReport(report)
	return nil
}

// selectSearchTargets narrows the index to --repo, or to --language, or
// returns every repository. A language that matches nothing is an error.
func selectSearchTargets(idx *corralmcp.Index) ([]corralmcp.RepoEntry, error) {
	if searchRepoFlag != "" {
		match, findErr := idx.Find(searchRepoFlag)
		if findErr != nil {
			return nil, fmt.Errorf("repository %q: %w", searchRepoFlag, findErr)
		}
		return []corralmcp.RepoEntry{*match}, nil
	}
	if searchLangFlag == "" {
		return idx.Repos, nil
	}
	want := strings.ToLower(strings.TrimSpace(searchLangFlag))
	var filtered []corralmcp.RepoEntry
	for _, r := range idx.Repos {
		if strings.ToLower(strings.TrimSpace(r.Language)) == want {
			filtered = append(filtered, r)
		}
	}
	if len(filtered) == 0 {
		return nil, fmt.Errorf("no repositories found with language %q", searchLangFlag)
	}
	return filtered, nil
}

// searchTargets searches each target in turn until --max hits are
// collected, skipping repositories that cannot be searched. Pattern and
// TotalHits are left for the caller.
func searchTargets(ctx context.Context, targets []corralmcp.RepoEntry, matcher *search.Matcher) SearchResultReport {
	report := SearchResultReport{Hits: []SearchHitDetail{}}
	for _, repo := range targets {
		if len(report.Hits) >= searchMax {
			report.Truncated = true
			break
		}
		res, searchErr := searchRepoOp(ctx, repo.Path, matcher, corralmcp.FileAllowed)
		if searchErr != nil {
			continue
		}
		report.FilesSearched += res.Files
		report.ReposSearched++
		appendSearchHits(&report, repo.Name, res.Hits)
		if res.Truncated {
			report.Truncated = true
		}
	}
	return report
}

// appendSearchHits adds one repository's hits to report, stopping and
// marking it truncated once --max hits are collected.
func appendSearchHits(report *SearchResultReport, repoName string, hits []search.Hit) {
	for _, h := range hits {
		report.Hits = append(report.Hits, SearchHitDetail{
			Repo:   repoName,
			File:   h.File,
			Line:   h.Line,
			Column: h.Column,
			Text:   h.Text,
		})
		if len(report.Hits) >= searchMax {
			report.Truncated = true
			return
		}
	}
}

// printSearchReport prints the hits as text, with the truncation notice
// on stderr.
func printSearchReport(report SearchResultReport) {
	if len(report.Hits) == 0 {
		fmt.Println("No matches found.")
		return
	}

	for _, hit := range report.Hits {
		fmt.Printf("%s/%s:%d:%d: %s\n", hit.Repo, hit.File, hit.Line, hit.Column, hit.Text)
	}

	if report.Truncated {
		fmt.Fprintf(os.Stderr, "corralctl search: results truncated at %d matches\n", searchMax)
	}
}

func init() {
	searchCmd.Flags().StringVar(&searchRepoFlag, "repo", "", "Limit search to a single repository by name or relative path")
	searchCmd.Flags().StringVar(&searchLangFlag, "lang", "", "Filter repositories by primary language")
	searchCmd.Flags().BoolVar(&searchRegex, "regex", false, "Treat pattern as a regular expression")
	searchCmd.Flags().BoolVarP(&searchCaseSensitive, "case-sensitive", "s", false, "Enable case-sensitive matching")
	searchCmd.Flags().BoolVarP(&searchIncludeTests, "tests", "t", false, "Include test files in search")
	searchCmd.Flags().IntVar(&searchMax, "max", 50, "Maximum number of matching lines to report")
	searchCmd.Flags().StringVar(&searchPathGlob, "path-glob", "", "Filter files by path glob (e.g. *.go)")
	searchCmd.Flags().StringVar(&searchOutput, "output", "text", "Output format (text, json)")
	searchCmd.Flags().BoolVar(&searchJSON, "json", false, "Output search results as JSON (shorthand for --output json)")

	rootCmd.AddCommand(searchCmd)
}
