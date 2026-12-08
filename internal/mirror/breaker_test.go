// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mirror

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sebastienrousseau/corralctl/internal/git"
)

const refused = "git push to gitea failed: exit status 128: ssh: connect to host git.hub port 22: Connection refused\n" +
	"fatal: Could not read from remote repository."

func manyRepos(n int) []Repo {
	repos := make([]Repo, n)
	for i := range repos {
		repos[i] = Repo{Name: fmt.Sprintf("r%02d", i), Path: "/x", Private: true, VisibilityKnown: true}
	}
	return repos
}

// TestBreakerStopsDiallingAnUnreachableDestination replays the night a
// forge kept advertising SSH port 22 after its host stopped listening
// there: every push was refused, and the run kept dialling.
func TestBreakerStopsDiallingAnUnreachableDestination(t *testing.T) {
	withSeams(t)
	var pushes atomic.Int32
	pushMirror = func(context.Context, string, string, string, *git.PushCredential) error {
		pushes.Add(1)
		return errors.New(refused)
	}
	report, results := collect()
	d := dest("gitea", "git.hub", &fakeTarget{login: "me", remote: okRemote()})
	d.Protocol = "ssh"
	sum := Run(context.Background(), Options{
		Repos: manyRepos(20), Destinations: []Destination{d},
		Concurrency: 1, Timeout: time.Second, Report: report,
	})

	if got := pushes.Load(); got != breakerThreshold {
		t.Fatalf("pushed %d times; want %d, then stop", got, breakerThreshold)
	}
	if sum.Errors != 21 {
		t.Fatalf("Errors = %d; want 20 repositories plus the destination", sum.Errors)
	}
	trip, ok := find(*results, "", "gitea")
	if !ok || !strings.Contains(trip.Message, "port 22: Connection refused") || !strings.Contains(trip.Message, "--protocol https") {
		t.Fatalf("destination result = %+v; want the cause and the HTTPS hint", trip)
	}
	if last, _ := find(*results, "r19", "gitea"); !strings.HasPrefix(last.Message, "not attempted: gitea is unreachable") {
		t.Fatalf("r19 = %q; want not attempted", last.Message)
	}
}

func TestBreakerResetsOnSuccessAndIgnoresRepositoryErrors(t *testing.T) {
	b := &breaker{}
	fail := Result{Action: ActionError, Message: refused}
	for i := 0; i < breakerThreshold-1; i++ {
		b.record(fail)
	}
	b.record(Result{Action: ActionMirror})
	b.record(Result{Action: ActionError, Message: "exists with the wrong visibility"})
	b.record(Result{Action: ActionSkip, Message: "connection refused, but a skip"})
	for i := 0; i < breakerThreshold-1; i++ {
		if cause := b.record(fail); cause != "" {
			t.Fatalf("tripped after %d failures since the success", i+1)
		}
	}
	if cause := b.record(fail); cause == "" {
		t.Fatal("did not trip at the threshold")
	}
	if cause := b.record(fail); cause != "" {
		t.Fatal("reported the trip twice")
	}
	if _, open := b.tripped(); !open {
		t.Fatal("tripped() = false after the trip")
	}
}

func TestTripMessageOverHTTPSHasNoSSHHint(t *testing.T) {
	d := resolved{Destination: Destination{Name: "gitlab", Protocol: "https"}}
	if msg := tripMessage(d, "Failed to connect to gitlab.example.com"); strings.Contains(msg, "--protocol") {
		t.Fatalf("an HTTPS trip suggested switching protocol: %q", msg)
	}
}

func TestBound(t *testing.T) {
	if got := bound("short", 10); got != "short" {
		t.Fatalf("bound short = %q", got)
	}
	if got := bound(strings.Repeat("a", 5)+"é", 6); got != "aaaaa…" {
		t.Fatalf("bound split a rune: %q", got)
	}
}
