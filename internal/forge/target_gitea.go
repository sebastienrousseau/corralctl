// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package forge

import (
	"context"
	"errors"
	"net/http"
	"net/url"
)

// Whoami implements Target.
func (g gitea) Whoami(ctx context.Context, opts TargetOptions) (string, error) {
	c, err := g.targetClient(opts)
	if err != nil {
		return "", err
	}
	var user struct {
		Login string `json:"login"`
	}
	if _, err := c.call(ctx, http.MethodGet, "/api/v1/user", nil, &user); err != nil {
		return "", err
	}
	if user.Login == "" {
		return "", errors.New(g.name + ": /user returned no login")
	}
	return user.Login, nil
}

// EnsureRepo implements Target.
//
// The check comes before the create rather than relying on a 409: an
// instance with repository creation disabled, or a user at their quota,
// rejects the POST even when the mirror already exists and could simply
// be reused.
func (g gitea) EnsureRepo(ctx context.Context, owner string, spec RepoSpec, opts TargetOptions) (Remote, error) {
	c, err := g.targetClient(opts)
	if err != nil {
		return Remote{}, err
	}
	if remote, found, err := g.lookup(ctx, c, owner, spec.Name); err != nil || found {
		return remote, err
	}
	path := giteaRepoPath(owner, spec.Name)
	var r giteaRepo

	createPath := "/api/v1/user/repos"
	if owner != opts.Login {
		createPath = "/api/v1/orgs/" + url.PathEscape(owner) + "/repos"
	}
	payload := map[string]any{
		"name":        spec.Name,
		"description": spec.Description,
		"private":     spec.Private,
		"auto_init":   false,
	}
	_, err = c.call(ctx, http.MethodPost, createPath, payload, &r)
	switch {
	case err == nil:
		return g.remote(r, true), nil
	case lostCreateRace(err):
		if _, err := c.call(ctx, http.MethodGet, path, nil, &r); err != nil {
			return Remote{}, err
		}
		return g.remote(r, false), nil
	default:
		return Remote{}, err
	}
}

// LookupRepo implements RepoLookup.
func (g gitea) LookupRepo(ctx context.Context, owner, name string, opts TargetOptions) (Remote, bool, error) {
	c, err := g.targetClient(opts)
	if err != nil {
		return Remote{}, false, err
	}
	return g.lookup(ctx, c, owner, name)
}

func (g gitea) lookup(ctx context.Context, c *restClient, owner, name string) (Remote, bool, error) {
	var r giteaRepo
	_, err := c.call(ctx, http.MethodGet, giteaRepoPath(owner, name), nil, &r)
	return lookupResult(g.remote(r, false), err)
}

func giteaRepoPath(owner, name string) string {
	return "/api/v1/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name)
}

// SetDefaultBranch implements DefaultBranchSetter.
func (g gitea) SetDefaultBranch(ctx context.Context, owner, name, branch string, opts TargetOptions) error {
	c, err := g.targetClient(opts)
	if err != nil {
		return err
	}
	path := "/api/v1/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name)
	_, err = c.call(ctx, http.MethodPatch, path, map[string]any{"default_branch": branch}, nil)
	return err
}

// PushAuth implements Target. Gitea, Forgejo and Codeberg take the token
// as the password for the account's own login.
func (gitea) PushAuth(opts TargetOptions) (string, string) { return opts.Login, opts.Token }

func (g gitea) targetClient(opts TargetOptions) (*restClient, error) {
	base := opts.BaseURL
	if base == "" {
		base = g.defaultURL
	}
	if base == "" {
		return nil, errors.New(g.name + " has no single public instance; name your instance's address in --to")
	}
	return targetClient(base, "Authorization", "token ", opts)
}

func (gitea) remote(r giteaRepo, created bool) Remote {
	out := Remote{
		HTTPSURL: r.CloneURL,
		SSHURL:   r.SSHURL,
		Private:  r.Private || r.Internal,
		Created:  created,
	}
	// An empty repository still reports the instance's default name for
	// the branch it will create, which is not a branch a push can delete.
	if !r.Empty {
		out.DefaultBranch = r.DefaultBranch
	}
	return out
}
