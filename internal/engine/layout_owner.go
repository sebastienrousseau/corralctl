// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package engine

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/sebastienrousseau/corralctl/internal/diag"
	"github.com/sebastienrousseau/corralctl/internal/github"
	"github.com/sebastienrousseau/corralctl/internal/workspace"
)

// ByOwnerLayout names the built-in layout that gives each user or
// organisation a directory of its own, with the default layout inside. It
// is accepted wherever a layout template is.
const ByOwnerLayout = "by-owner"

// filed counts the clones in each of the two arrangements a run without a
// --layout can follow.
type filed struct{ classic, byOwner int }

func (f *filed) add(byOwner bool) {
	if byOwner {
		f.byOwner++
		return
	}
	f.classic++
}

// ownerSurvey is how a workspace files its clones: those of the owner being
// run, all of them, and which other owners the classic layout holds.
type ownerSurvey struct {
	own, all filed
	others   map[string]bool
}

// resolveLayout settles the layout of a run and refuses one that would mix
// what the default layout cannot tell apart. A run that names no layout
// follows the workspace, so moving to by-owner needs no configuration and
// no later run moves the clones back.
func resolveLayout(opts RunOptions, repos []github.Repo) (RunOptions, error) {
	if opts.Layout != "" || isSearchOwner(opts.Owner) {
		return opts, refuseSecondForge(opts, repos)
	}
	survey := surveyOwners(opts.BaseDir, opts.Owner)
	if survey.prefersByOwner(opts.ManyOwners) {
		opts.Layout = ByOwnerLayout
		return opts, nil
	}
	if err := refuseSecondForge(opts, repos); err != nil {
		return opts, err
	}
	return opts, survey.checkOwners(opts)
}

// prefersByOwner decides by majority, so that one clone filed the other way,
// by adopt or by hand, does not make a run move all the rest. The owner's
// own clones come first: a topic: search files its results by owner in a
// workspace that is otherwise classic.
func (s ownerSurvey) prefersByOwner(manyOwners bool) bool {
	for _, f := range []filed{s.own, s.all} {
		if f.classic+f.byOwner > 0 {
			return f.byOwner > f.classic
		}
	}
	return manyOwners
}

// checkOwners refuses to add an owner to a classic workspace that holds only
// others. One that already mixes owners keeps working and is told how to
// separate them.
func (s ownerSurvey) checkOwners(opts RunOptions) error {
	if len(s.others) == 0 {
		return nil
	}
	if s.own.classic > 0 {
		diag.Infof("%s holds clones of several owners side by side; `corralctl migrate --layout %s --dry-run` shows them with a directory each",
			opts.BaseDir, ByOwnerLayout)
		return nil
	}
	return fmt.Errorf(
		"refusing to add repositories of %s: %s already holds clones of %s, "+
			"and the default layout does not separate owners\n"+
			"Preview a directory for each owner with `corralctl migrate --layout %s --dry-run`, "+
			"apply it with --yes in place of --dry-run, then run this again. "+
			"To mix them anyway, pass --layout '%s'",
		opts.Owner, opts.BaseDir, nameList(s.others), ByOwnerLayout, defaultLayout)
}

func surveyOwners(baseDir, owner string) ownerSurvey {
	survey := ownerSurvey{others: map[string]bool{}}
	for _, paths := range discoverExistingRepos(baseDir) {
		for _, path := range paths {
			namespace, byOwner, ok := filedUnder(baseDir, path)
			if !ok {
				continue
			}
			survey.all.add(byOwner)
			switch {
			case belongsTo(namespace, owner):
				survey.own.add(byOwner)
			case !byOwner:
				survey.others[namespace] = true
			}
		}
	}
	return survey
}

// filedUnder reports the owner of a clone, from its origin, and whether it
// is filed below a directory of that name. ok is false for a clone that is
// in neither arrangement, or in Work, where adopt files repositories from
// anywhere.
func filedUnder(baseDir, path string) (namespace string, byOwner, ok bool) {
	rel, err := filepath.Rel(baseDir, path)
	if err != nil {
		return "", false, false
	}
	place := workspace.Locate(filepath.ToSlash(rel))
	if c := workspace.Collection(place.Collection); c == "" || c == "Work" {
		return "", false, false
	}
	origin, err := gitRemoteOrigin(path)
	if err != nil {
		return "", false, false
	}
	remote, err := splitRemoteURL(origin)
	if err != nil {
		return "", false, false
	}
	if place.Owner != "" {
		return remote.namespace, true, strings.EqualFold(place.Owner, remote.namespace)
	}
	classic := strings.Count(filepath.ToSlash(rel), "/") == 2
	return remote.namespace, false, classic
}

// belongsTo reports whether namespace is owner or a group inside it.
func belongsTo(namespace, owner string) bool {
	namespace, owner = strings.ToLower(namespace), strings.ToLower(strings.Trim(owner, "/"))
	return namespace == owner || strings.HasPrefix(namespace, owner+"/")
}
