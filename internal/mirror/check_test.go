// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mirror

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/sebastienrousseau/corralctl/internal/forge"
	"github.com/sebastienrousseau/corralctl/internal/git"
)

// withRemoteURL stubs the recorded remote URL per repository path.
func withRemoteURL(t *testing.T, urls map[string]string) {
	t.Helper()
	old := remoteURL
	t.Cleanup(func() { remoteURL = old })
	remoteURL = func(_ context.Context, path, name string) (string, error) {
		if u, ok := urls[path]; ok {
			return u, nil
		}
		return name, nil // git prints the name back for a missing remote
	}
}

func checkDest(target forge.Target) Destination {
	return Destination{Name: "gitea", Target: target, Options: forge.TargetOptions{Token: "tok"}}
}

func runCheck(t *testing.T, target forge.Target, repos []Repo) (Summary, []Result) {
	t.Helper()
	var got []Result
	s := CheckDestinations(context.Background(), Options{
		Repos: repos, Destinations: []Destination{checkDest(target)},
		Report: func(r Result) { got = append(got, r) },
	})
	return s, got
}

func TestCheckDestinationsOKOverSSH(t *testing.T) {
	withSeams(t)
	withRemoteURL(t, map[string]string{"/b": "git@git.hub:me/b.git"})
	var cred *git.PushCredential
	remoteRefs = func(_ context.Context, dir, url string, c *git.PushCredential) (map[string]string, error) {
		if dir != "/b" || url != "git@git.hub:me/b.git" {
			t.Fatalf("probe = %s %s", dir, url)
		}
		cred = c
		return nil, nil
	}
	s, got := runCheck(t, &fakeTarget{login: "me"}, []Repo{{Name: "a", Path: "/a"}, {Name: "b", Path: "/b"}})
	if s.Checked != 1 || s.Errors != 0 || len(got) != 1 || got[0].Action != ActionOK || got[0].Repo != "b" {
		t.Fatalf("summary %+v, results %+v", s, got)
	}
	if cred != nil {
		t.Fatalf("an SSH probe carries no token, got %+v", cred)
	}
}

func TestCheckDestinationsHTTPSCarriesToken(t *testing.T) {
	withSeams(t)
	withRemoteURL(t, map[string]string{"/a": "HTTPS://git.example/me/a.git"})
	var cred *git.PushCredential
	remoteRefs = func(_ context.Context, _, _ string, c *git.PushCredential) (map[string]string, error) {
		cred = c
		return nil, nil
	}
	if s, _ := runCheck(t, &fakeTarget{login: "me"}, []Repo{{Name: "a", Path: "/a"}}); s.Checked != 1 {
		t.Fatalf("summary %+v", s)
	}
	if cred == nil || cred.Secret != "tok" {
		t.Fatalf("an HTTPS probe carries the token, got %+v", cred)
	}
}

func TestCheckDestinationsUnreachable(t *testing.T) {
	withSeams(t)
	withRemoteURL(t, map[string]string{"/a": "git@git.hub:me/a.git"})
	remoteRefs = func(context.Context, string, string, *git.PushCredential) (map[string]string, error) {
		return nil, errors.New("git ls-remote failed: exit status 128: ssh: connect to host git.hub port 22: Connection refused")
	}
	s, got := runCheck(t, &fakeTarget{login: "me"}, []Repo{{Name: "a", Path: "/a"}})
	if s.Errors != 1 || got[0].Action != ActionError ||
		!strings.Contains(got[0].Message, "cannot reach gitea") || !strings.Contains(got[0].Message, "--protocol https") {
		t.Fatalf("summary %+v, results %+v", s, got)
	}
}

func TestCheckDestinationsHTTPSUnreachableHasNoSSHHint(t *testing.T) {
	withSeams(t)
	withRemoteURL(t, map[string]string{"/a": "https://git.example/me/a.git"})
	remoteRefs = func(context.Context, string, string, *git.PushCredential) (map[string]string, error) {
		return nil, errors.New("fatal: unable to access: Could not resolve host: git.example")
	}
	_, got := runCheck(t, &fakeTarget{login: "me"}, []Repo{{Name: "a", Path: "/a"}})
	if !strings.Contains(got[0].Message, "cannot reach") || strings.Contains(got[0].Message, "SSH port") {
		t.Fatalf("results %+v", got)
	}
}

func TestCheckDestinationsOtherProbeFailure(t *testing.T) {
	withSeams(t)
	withRemoteURL(t, map[string]string{"/a": "git@git.hub:me/a.git"})
	remoteRefs = func(context.Context, string, string, *git.PushCredential) (map[string]string, error) {
		return nil, errors.New("fatal: repository not found\nmore detail")
	}
	_, got := runCheck(t, &fakeTarget{login: "me"}, []Repo{{Name: "a", Path: "/a"}})
	if got[0].Action != ActionError || !strings.HasSuffix(got[0].Message, "failed: fatal: repository not found") {
		t.Fatalf("results %+v", got)
	}
}

func TestCheckDestinationsUntested(t *testing.T) {
	withSeams(t)
	withRemoteURL(t, nil)
	s, got := runCheck(t, &fakeTarget{login: "me"}, []Repo{{Name: "a", Path: "/a"}})
	if s.Skipped != 1 || s.Errors != 0 || got[0].Action != ActionSkip || !strings.Contains(got[0].Message, "untested") {
		t.Fatalf("summary %+v, results %+v", s, got)
	}
}

func TestCheckDestinationsCannotAuthenticate(t *testing.T) {
	withSeams(t)
	s, got := runCheck(t, &fakeTarget{loginErr: errors.New("401")}, nil)
	if s.Errors != 1 || !strings.HasPrefix(got[0].Message, "cannot authenticate: 401") {
		t.Fatalf("summary %+v, results %+v", s, got)
	}
}
