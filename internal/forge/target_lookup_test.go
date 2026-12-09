// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package forge

import (
	"context"
	"errors"
	"testing"
)

// TestLookupRepo: every forge that receives mirrors can read a repository
// without creating it, so a dry run can see what the real run would meet.
// found is true on success, false with no error only on a 404, and any
// other answer is an error.
func TestLookupRepo(t *testing.T) {
	cases := []struct {
		forge, route, body string
	}{
		{"gitea", "GET /api/v1/repos/me/repo", giteaRepoJSON},
		{"gitlab", "GET /api/v4/projects/me%2Frepo", gitlabProjectJSON},
		{"bitbucket", "GET /2.0/repositories/me/repo", bitbucketRepoJSON},
		{"github", "GET /api/v3/repos/me/repo", githubRepoJSON},
	}
	ctx := context.Background()
	for _, tc := range cases {
		t.Run(tc.forge, func(t *testing.T) {
			lk, ok := mustTarget(t, tc.forge).(RepoLookup)
			if !ok {
				t.Fatalf("%s cannot look a repository up", tc.forge)
			}
			base := serve(t, newJSONHandler(t).on(tc.route, 200, tc.body))
			got, found, err := lk.LookupRepo(ctx, "me", "repo", targetOpts(base))
			if err != nil || !found || !got.Private || got.Created {
				t.Errorf("existing = %+v, found %t, %v", got, found, err)
			}
			base = serve(t, newJSONHandler(t).on(tc.route, 404, `{"message":"Not Found"}`))
			if _, found, err := lk.LookupRepo(ctx, "me", "repo", targetOpts(base)); err != nil || found {
				t.Errorf("missing: found %t, %v; want false, nil", found, err)
			}
			base = serve(t, newJSONHandler(t).on(tc.route, 500, `{}`))
			if _, found, err := lk.LookupRepo(ctx, "me", "repo", targetOpts(base)); err == nil || found {
				t.Errorf("server error: found %t, %v; want an error", found, err)
			}
			if _, _, err := lk.LookupRepo(ctx, "me", "repo", TargetOptions{BaseURL: base}); !errors.Is(err, ErrNoToken) {
				t.Errorf("no token: %v", err)
			}
		})
	}
}
