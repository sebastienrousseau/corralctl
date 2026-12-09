// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// Whoami implements Target.
func (g GitLab) Whoami(ctx context.Context, opts TargetOptions) (string, error) {
	c, err := g.targetClient(opts)
	if err != nil {
		return "", err
	}
	var user struct {
		Username string `json:"username"`
	}
	if _, err := c.call(ctx, http.MethodGet, "/api/v4/user", nil, &user); err != nil {
		return "", err
	}
	if user.Username == "" {
		return "", errors.New("gitlab: /user returned no username")
	}
	return user.Username, nil
}

// EnsureRepo implements Target.
//
// GitLab calls a repository a project and files it under a namespace. A
// personal namespace is the default when namespace_id is omitted, and it
// is omitted on purpose: the id from /user is the *user's* id, which on
// gitlab.com is not the id of their namespace, and sending it produces
// "namespace: is not valid". A group is looked up by path instead, which
// returns the id the create endpoint actually wants.
func (g GitLab) EnsureRepo(ctx context.Context, owner string, spec RepoSpec, opts TargetOptions) (Remote, error) {
	c, err := g.targetClient(opts)
	if err != nil {
		return Remote{}, err
	}
	if remote, found, err := g.lookup(ctx, c, owner, spec.Name); err != nil || found {
		return remote, err
	}
	path := gitlabProjectPath(owner, spec.Name)
	var p gitlabProject

	payload, err := gitlabCreatePayload(ctx, c, owner, spec, opts.Login)
	if err != nil {
		return Remote{}, err
	}
	_, err = c.call(ctx, http.MethodPost, "/api/v4/projects", payload, &p)
	switch {
	case err == nil:
		return g.remote(p, true), nil
	case lostCreateRace(err):
		if _, err := c.call(ctx, http.MethodGet, path, nil, &p); err != nil {
			return Remote{}, err
		}
		return g.remote(p, false), nil
	default:
		return Remote{}, err
	}
}

// LookupRepo implements RepoLookup.
func (g GitLab) LookupRepo(ctx context.Context, owner, name string, opts TargetOptions) (Remote, bool, error) {
	c, err := g.targetClient(opts)
	if err != nil {
		return Remote{}, false, err
	}
	return g.lookup(ctx, c, owner, name)
}

func (g GitLab) lookup(ctx context.Context, c *restClient, owner, name string) (Remote, bool, error) {
	var p gitlabProject
	_, err := c.call(ctx, http.MethodGet, gitlabProjectPath(owner, name), nil, &p)
	return lookupResult(g.remote(p, false), err)
}

func gitlabProjectPath(owner, name string) string {
	return "/api/v4/projects/" + url.PathEscape(owner+"/"+name)
}

// gitlabCreatePayload builds the create-project request for spec. A group
// owner, anything other than login, is resolved to its namespace id by
// path; a personal owner leaves namespace_id out (see EnsureRepo).
func gitlabCreatePayload(ctx context.Context, c *restClient, owner string, spec RepoSpec, login string) (map[string]any, error) {
	visibility := "public"
	if spec.Private {
		visibility = "private"
	}
	payload := map[string]any{
		"name":                   spec.Name,
		"path":                   spec.Name,
		"description":            spec.Description,
		"visibility":             visibility,
		"initialize_with_readme": false,
	}
	if owner == login {
		return payload, nil
	}
	var ns struct {
		ID int64 `json:"id"`
	}
	if _, err := c.call(ctx, http.MethodGet, "/api/v4/namespaces/"+url.PathEscape(owner), nil, &ns); err != nil {
		return nil, fmt.Errorf("resolving namespace %q: %w", owner, err)
	}
	if ns.ID == 0 {
		return nil, fmt.Errorf("namespace %q has no id", owner)
	}
	payload["namespace_id"] = ns.ID
	return payload, nil
}

// PushAuth implements Target. GitLab accepts a personal access token as
// the password for the fixed username oauth2.
func (GitLab) PushAuth(opts TargetOptions) (string, string) { return "oauth2", opts.Token }

func (GitLab) targetClient(opts TargetOptions) (*restClient, error) {
	base := opts.BaseURL
	if base == "" {
		base = DefaultGitLabURL
	}
	return targetClient(base, "PRIVATE-TOKEN", "", opts)
}

func (GitLab) remote(p gitlabProject, created bool) Remote {
	return Remote{
		HTTPSURL: p.HTTPURLToRepo,
		SSHURL:   p.SSHURLToRepo,
		Private:  p.Visibility != "public",
		Created:  created,
	}
}
