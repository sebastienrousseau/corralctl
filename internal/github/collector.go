// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package github

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	gh "github.com/google/go-github/v90/github"
)

// perPage is the listing page size. GitHub's maximum, so a large
// organisation costs the fewest possible round-trips.
const perPage = 100

// maxConcurrentPageFetches bounds how many listing pages are requested at
// once. Five keeps a large organisation responsive without tripping GitHub's
// secondary rate limits.
//
// A var rather than a const so a test can shrink it to zero, which makes the
// semaphore unacquirable and the cancellation branch in collectConcurrently
// deterministic instead of a scheduling race.
var maxConcurrentPageFetches = 5

// repoCollector accumulates mapped repositories, applying the language and
// visibility filters and stopping at the requested limit.
type repoCollector struct {
	repos       []Repo
	limit       int
	includeLang map[string]struct{}
	excludeLang map[string]struct{}
	opts        FetchOptions
}

// wants reports whether the collector can still take more repositories.
func (c *repoCollector) wants() bool {
	return c.limit == 0 || len(c.repos) < c.limit
}

// remaining reports how many more repositories the collector can accept,
// or 0 when it is unlimited. Used to decide how many pages are worth
// fetching at all.
func (c *repoCollector) remaining() int {
	if c.limit == 0 {
		return 0
	}
	if n := c.limit - len(c.repos); n > 0 {
		return n
	}
	return 0
}

// absorb maps and filters one page of API results into the collection.
func (c *repoCollector) absorb(page []*gh.Repository) {
	for _, r := range page {
		if !c.wants() {
			return
		}
		c.take(mapRepository(r))
	}
}

// absorbMapped filters an already-mapped page into the collection. The
// concurrent fetch maps inside its workers so it never holds a page of
// go-github Repository values longer than it must.
func (c *repoCollector) absorbMapped(page []Repo) {
	for _, repo := range page {
		if !c.wants() {
			return
		}
		c.take(repo)
	}
}

// take applies the filters and keeps the repository if it passes.
func (c *repoCollector) take(repo Repo) {
	if !matchesFilters(repo, c.includeLang, c.excludeLang, c.opts) {
		return
	}
	c.repos = append(c.repos, repo)
}

// collectConcurrently fetches pages 2..lastPage in parallel, bounded to five
// in flight, and absorbs them in page order so the result stays
// deterministic regardless of completion order.
func collectConcurrently(ctx context.Context, owner string, fetchPage pageFetcher, lastPage int, collector *repoCollector) error {
	lastPage, ok := pagesWorthFetching(collector, lastPage)
	if !ok {
		return nil
	}

	pages := &concurrentPages{
		results: make(map[int][]Repo),
		sem:     make(chan struct{}, maxConcurrentPageFetches),
	}
	var wg sync.WaitGroup
	for p := 2; p <= lastPage; p++ {
		wg.Go(func() { pages.fetch(ctx, fetchPage, p) })
	}
	wg.Wait()

	if len(pages.errs) > 0 {
		return fmt.Errorf("failed listing repositories for '%s' (concurrent fetch failed): %w", owner, pages.errs[0])
	}

	for p := 2; p <= lastPage; p++ {
		collector.absorbMapped(pages.results[p])
	}
	return nil
}

// pagesWorthFetching caps lastPage at the pages a limited collector can
// still use. ok is false when the collector needs nothing more.
func pagesWorthFetching(collector *repoCollector, lastPage int) (int, bool) {
	if collector.limit <= 0 {
		return lastPage, true
	}
	want := collector.remaining()
	if want == 0 {
		return lastPage, false
	}
	needed := (want+perPage-1)/perPage + 1
	return min(lastPage, 1+needed), true
}

// concurrentPages gathers the outcome of collectConcurrently's page fetches:
// the mapped repositories by page number, and every error in arrival order.
type concurrentPages struct {
	mu      sync.Mutex
	errs    []error
	results map[int][]Repo
	sem     chan struct{}
}

// fetch requests page pNum once a slot is free, mapping it outside the lock
// and recording the page or its error.
func (cp *concurrentPages) fetch(ctx context.Context, fetchPage pageFetcher, pNum int) {
	if err := acquirePageSlot(ctx, cp.sem); err != nil {
		cp.fail(err)
		return
	}
	defer func() { <-cp.sem }()

	pRepos, _, pErr := fetchPage(pNum)
	if pErr != nil {
		cp.fail(pErr)
		return
	}
	mapped := make([]Repo, 0, len(pRepos))
	for _, r := range pRepos {
		mapped = append(mapped, mapRepository(r))
	}

	cp.mu.Lock()
	defer cp.mu.Unlock()
	cp.results[pNum] = mapped
}

// fail records err under the lock.
func (cp *concurrentPages) fail(err error) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	cp.errs = append(cp.errs, err)
}

// collectSequentially walks the NextPage chain from firstPage until the
// listing is exhausted or the collector is full.
func collectSequentially(owner string, fetchPage pageFetcher, firstPage int, collector *repoCollector) error {
	page := firstPage
	for {
		pRepos, pResp, pErr := fetchPage(page)
		if pErr != nil {
			return fmt.Errorf("failed listing repositories for '%s' (fallback fetch failed): %w", owner, pErr)
		}
		collector.absorb(pRepos)
		if pResp.NextPage == 0 || !collector.wants() {
			return nil
		}
		page = pResp.NextPage
	}
}

// sortRepos applies the requested post-fetch ordering in place. An unknown
// or empty sort key leaves the API's own ordering untouched.
func sortRepos(repos []Repo, key string) {
	switch strings.ToLower(key) {
	case "name":
		sort.Slice(repos, func(i, j int) bool {
			return strings.ToLower(repos[i].Name) < strings.ToLower(repos[j].Name)
		})
	case "stars":
		sort.Slice(repos, func(i, j int) bool {
			return repos[i].Stars > repos[j].Stars
		})
	case "last updated", "updated":
		sort.Slice(repos, func(i, j int) bool {
			return repos[i].PushedAt.After(repos[j].PushedAt)
		})
	}
}

func acquirePageSlot(ctx context.Context, sem chan struct{}) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case sem <- struct{}{}:
		return nil
	}
}

func toLookupSet(values []string) map[string]struct{} {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]struct{}, len(values))
	for _, v := range values {
		norm := strings.ToLower(strings.TrimSpace(v))
		if norm == "" {
			continue
		}
		out[norm] = struct{}{}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func matchesFilters(repo Repo, includeLang, excludeLang map[string]struct{}, opts FetchOptions) bool {
	if !matchesBase(repo, opts) {
		return false
	}
	switch kind := strings.ToLower(opts.Type); kind {
	case "can be sponsored", "sponsored":
		return repo.CanBeSponsored
	default:
		if keep, known := typeFilters[kind]; known && !keep(repo) {
			return false
		}
	}
	return matchesLanguage(repo, includeLang, excludeLang)
}

// matchesBase applies the fork, archive and visibility options.
func matchesBase(repo Repo, opts FetchOptions) bool {
	switch {
	case !opts.IncludeForks && repo.Fork,
		!opts.IncludeArchived && repo.Archived,
		opts.Visibility == "public" && repo.Visibility != "Public",
		opts.Visibility == "private" && repo.Visibility != "Private":
		return false
	}
	return true
}

// typeFilters maps a lower-cased --type to the repositories it keeps. An
// unknown type keeps everything; validation rejects one before a fetch.
var typeFilters = map[string]func(Repo) bool{
	"public":    func(r Repo) bool { return r.Visibility == "Public" },
	"private":   func(r Repo) bool { return r.Visibility == "Private" },
	"sources":   func(r Repo) bool { return !r.Fork },
	"forks":     func(r Repo) bool { return r.Fork },
	"archived":  func(r Repo) bool { return r.Archived },
	"mirrors":   func(r Repo) bool { return r.IsMirror },
	"templates": func(r Repo) bool { return r.IsTemplate },
}

// matchesLanguage applies the include and exclude language sets, by the
// repository's lower-cased primary language.
func matchesLanguage(repo Repo, includeLang, excludeLang map[string]struct{}) bool {
	lang := strings.ToLower(strings.TrimSpace(repo.Language))
	if includeLang != nil {
		if _, ok := includeLang[lang]; !ok {
			return false
		}
	}
	_, excluded := excludeLang[lang]
	return !excluded
}

func mapRepository(r *gh.Repository) Repo {
	owner := r.GetOwner().GetLogin()
	return Repo{
		ID:             r.GetID(),
		Owner:          owner,
		FullName:       repoFullName(r, owner),
		Name:           r.GetName(),
		Language:       stringOr(r.Language, "Other"),
		Visibility:     repoVisibility(r),
		DefaultBranch:  stringOr(r.DefaultBranch, "main"),
		CloneURL:       r.GetCloneURL(),
		SSHURL:         r.GetSSHURL(),
		Fork:           r.GetFork(),
		Archived:       r.GetArchived(),
		PushedAt:       r.GetPushedAt().Time,
		Stars:          r.GetStargazersCount(),
		IsTemplate:     r.GetIsTemplate(),
		IsMirror:       r.GetMirrorURL() != "",
		CanBeSponsored: false,
	}
}

// repoFullName is the repository's full name, or owner/name when the API
// left it empty and both parts are known.
func repoFullName(r *gh.Repository, owner string) string {
	fullName := r.GetFullName()
	if fullName == "" && owner != "" && r.GetName() != "" {
		fullName = owner + "/" + r.GetName()
	}
	return fullName
}

// repoVisibility collapses the private flag and the visibility field to
// "Public" or "Private"; "internal" counts as private.
func repoVisibility(r *gh.Repository) string {
	if r.GetPrivate() {
		return "Private"
	}
	switch r.GetVisibility() {
	case "private", "internal":
		return "Private"
	default:
		return "Public"
	}
}

// stringOr dereferences p, or returns fallback when p is nil. Unlike the
// go-github getters, a present empty string is kept.
func stringOr(p *string, fallback string) string {
	if p == nil {
		return fallback
	}
	return *p
}
