// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mirror

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/forge"
)

// A dry run reads the destination and makes the real run's local checks,
// so what the real run would refuse it refuses too. It used to predict
// "would ensure ... and push" for every repository: a run against Gitea
// reported 0 errors and the real run then refused 11 repositories whose
// Gitea copy was private while the clone was public.

func TestDryRunRefusesWhatTheRealRunWould(t *testing.T) {
	withSeams(t)
	tg, d := exactDest("main")
	tg.remote.Private = false // the clone runOne mirrors is private
	dry := runOne(t, tg, Options{Destinations: []Destination{d}, DryRun: true})
	real := runOne(t, tg, Options{Destinations: []Destination{d}})
	if dry.Action != ActionError || dry.Message != real.Message || !strings.Contains(dry.Message, "wrong visibility") {
		t.Fatalf("dry run = %+v; the real run said %+v", dry, real)
	}
}

func TestDryRunNamesACreateAndAnExistingRepository(t *testing.T) {
	withSeams(t)
	tg, d := exactDest("main")
	if r := runOne(t, tg, Options{Destinations: []Destination{d}, DryRun: true}); r.Action != ActionDryRun ||
		r.Message != "would push every local branch and tag into the existing me/a (private)" {
		t.Fatalf("existing = %+v", r)
	}
	tg.missing = true
	if r := runOne(t, tg, Options{Destinations: []Destination{d}, DryRun: true}); r.Action != ActionDryRun ||
		r.Message != "would create me/a (private) and push every local branch and tag" {
		t.Fatalf("missing = %+v", r)
	}
	if tg.calls() != 0 || tg.lookups != 2 {
		t.Fatalf("a dry run created (%d) or did not read (%d lookups)", tg.calls(), tg.lookups)
	}
}

func TestDryRunReportsAnUnreadableDestination(t *testing.T) {
	withSeams(t)
	tg, d := exactDest("main")
	tg.lookupErr = errors.New("503 from gitea")
	if r := runOne(t, tg, Options{Destinations: []Destination{d}, DryRun: true}); r.Action != ActionError || r.Message != "503 from gitea" {
		t.Fatalf("result = %+v", r)
	}
}

func TestDryRunRefusesAStaleExactMirror(t *testing.T) {
	withSeams(t)
	staleOf = func(context.Context, string) ([]string, error) { return []string{"main"}, nil }
	tg, d := exactDest("main")
	r := runOne(t, tg, Options{Destinations: []Destination{d}, DryRun: true, Exact: true})
	if r.Action != ActionError || !strings.Contains(r.Message, "refusing --exact: 1 branch is behind") || tg.lookups != 0 {
		t.Fatalf("result = %+v, lookups %d", r, tg.lookups)
	}
}

// writeOnly is a forge.Target with no RepoLookup.
type writeOnly struct{ forge.Target }

func TestDryRunSaysWhenItCannotReadTheDestination(t *testing.T) {
	withSeams(t)
	tg, d := exactDest("main")
	d.Target = writeOnly{tg}
	r := runOne(t, tg, Options{Destinations: []Destination{d}, DryRun: true})
	if r.Action != ActionDryRun || !strings.HasSuffix(r.Message, "gitea cannot be read without writing, so the destination was not checked") {
		t.Fatalf("result = %+v", r)
	}
}
