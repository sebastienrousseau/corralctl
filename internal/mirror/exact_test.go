// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mirror

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sebastienrousseau/corralctl/internal/git"
)

// runOne mirrors one repository into one destination with opts and
// returns its result.
func runOne(t *testing.T, tg interface{ calls() int }, opts Options) Result {
	t.Helper()
	report, results := collect()
	opts.Repos = []Repo{{Name: "a", Path: "/a", Private: true, VisibilityKnown: true}}
	opts.Timeout, opts.Report = time.Second, report
	Run(context.Background(), opts)
	r, ok := find(*results, "a", "gitea")
	if !ok {
		t.Fatalf("no result for a: %+v", *results)
	}
	return r
}

func exactDest(remoteDefault string) (*setterTarget, Destination) {
	rem := okRemote()
	rem.DefaultBranch = remoteDefault
	tg := &setterTarget{fakeTarget: fakeTarget{login: "me", remote: rem}}
	return tg, dest("gitea", "gitea.example.com", tg)
}

func TestExactForcesReportsAndFollowsTheLocalDefault(t *testing.T) {
	withSeams(t)
	var mirrored bool
	pushMirror = func(context.Context, string, string, string, *git.PushCredential) error {
		mirrored = true
		return nil
	}
	pushExact = func(context.Context, string, string, string, *git.PushCredential) ([]string, error) {
		return []string{"refs/heads/main abc...def"}, nil
	}
	tg, d := exactDest("develop") // still exists locally, but is not the local default
	r := runOne(t, tg, Options{Destinations: []Destination{d}, Exact: true, Verify: true})

	if mirrored {
		t.Fatal("--exact used the non-forcing push")
	}
	want := "mirrored; default branch develop -> main; forced refs/heads/main abc...def; verified"
	if r.Action != ActionMirror || r.Message != want {
		t.Fatalf("result = %+v; want %q", r, want)
	}
	if !reflect.DeepEqual(tg.set, []string{"me/a=main"}) {
		t.Fatalf("default set = %v", tg.set)
	}
}

func TestWithoutExactAKeptDefaultIsLeftAlone(t *testing.T) {
	withSeams(t)
	tg, d := exactDest("develop")
	if r := runOne(t, tg, Options{Destinations: []Destination{d}}); r.Message != "mirrored" || len(tg.set) != 0 {
		t.Fatalf("result = %+v, set = %v", r, tg.set)
	}
}

func TestExactLeavesADefaultThatAlreadyMatches(t *testing.T) {
	withSeams(t)
	tg, d := exactDest("main")
	if r := runOne(t, tg, Options{Destinations: []Destination{d}, Exact: true}); r.Message != "mirrored" || len(tg.set) != 0 {
		t.Fatalf("result = %+v, set = %v", r, tg.set)
	}
}

func TestExactWithNoLocalDefaultKeepsTheCurrentOne(t *testing.T) {
	withSeams(t)
	localDefault = func(context.Context, string) (string, error) { return "", errors.New("no HEAD") }
	tg, d := exactDest("develop")
	if r := runOne(t, tg, Options{Destinations: []Destination{d}, Exact: true}); r.Action != ActionMirror || len(tg.set) != 0 {
		t.Fatalf("result = %+v, set = %v", r, tg.set)
	}
}

func TestExactRefusesAStaleClone(t *testing.T) {
	withSeams(t)
	staleOf = func(context.Context, string) ([]string, error) { return []string{"main", "b", "c", "d", "e", "f"}, nil }
	tg, d := exactDest("main")
	r := runOne(t, tg, Options{Destinations: []Destination{d}, Exact: true})
	if r.Action != ActionError || !strings.Contains(r.Message, "6 branches are behind") || !strings.Contains(r.Message, "and 1 more") {
		t.Fatalf("result = %+v", r)
	}
	if tg.calls() != 0 {
		t.Fatal("a refused clone still created the destination repository")
	}
	staleOf = func(context.Context, string) ([]string, error) { return []string{"main"}, nil }
	if r := runOne(t, tg, Options{Destinations: []Destination{d}, Exact: true}); !strings.Contains(r.Message, "1 branch is behind") {
		t.Fatalf("result = %+v", r)
	}
	staleOf = func(context.Context, string) ([]string, error) { return nil, errors.New("boom") }
	if r := runOne(t, tg, Options{Destinations: []Destination{d}, Exact: true}); !strings.Contains(r.Message, "cannot check for stale branches") {
		t.Fatalf("result = %+v", r)
	}
}

func TestExactPushErrorAndVerifyFailures(t *testing.T) {
	withSeams(t)
	tg, d := exactDest("main")
	opts := Options{Destinations: []Destination{d}, Exact: true, Verify: true}
	pushExact = func(context.Context, string, string, string, *git.PushCredential) ([]string, error) {
		return nil, errors.New("rejected")
	}
	if r := runOne(t, tg, opts); r.Message != "rejected" {
		t.Fatalf("push error = %+v", r)
	}
	pushExact = func(context.Context, string, string, string, *git.PushCredential) ([]string, error) { return nil, nil }

	remoteRefs = func(context.Context, string, string, *git.PushCredential) (map[string]string, error) {
		return map[string]string{"refs/heads/main": "z", "refs/heads/extra": "e"}, nil
	}
	r := runOne(t, tg, opts)
	want := "pushed, but gitea differs from the local clone: 1 missing (refs/tags/v1); 1 different (refs/heads/main); 1 extra (refs/heads/extra)"
	if r.Action != ActionError || r.Message != want {
		t.Fatalf("parity = %q; want %q", r.Message, want)
	}

	remoteRefs = func(context.Context, string, string, *git.PushCredential) (map[string]string, error) {
		return nil, errors.New("down")
	}
	if r := runOne(t, tg, opts); !strings.HasPrefix(r.Message, "verify: cannot list gitea's refs") {
		t.Fatalf("remote list error = %+v", r)
	}
	localRefs = func(context.Context, string) (map[string]string, error) { return nil, errors.New("gone") }
	if r := runOne(t, tg, opts); !strings.HasPrefix(r.Message, "verify: cannot list local refs") {
		t.Fatalf("local list error = %+v", r)
	}
}

func TestDryRunDescribesExactAndVerify(t *testing.T) {
	withSeams(t)
	tg, d := exactDest("main")
	r := runOne(t, tg, Options{Destinations: []Destination{d}, DryRun: true, Exact: true, Verify: true})
	if r.Message != "would force every local branch and tag, then verify every ref into the existing me/a (private)" {
		t.Fatalf("dry run = %q", r.Message)
	}
}

func TestCapNames(t *testing.T) {
	if got := capNames([]string{"a"}, 5); !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("capNames short = %v", got)
	}
}
