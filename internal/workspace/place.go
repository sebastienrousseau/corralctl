// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

// Package workspace reads what a clone's path says about it. The engine
// writes the layouts; the index, exec, doctor, the manifest and migrate all
// read them back, and have to agree on what a directory means.
package workspace

import "strings"

var collections = []string{"Public", "Private", "Work", "Forks"}

// Collections returns the directories the layouts divide repositories into:
// Public, Private, Work and Forks. The returned slice is a copy, so a caller
// may modify it.
func Collections() []string {
	return append([]string(nil), collections...)
}

// Collection returns the canonical spelling of a collection directory's
// name, in any case, and "" for any other name.
func Collection(name string) string {
	for _, collection := range collections {
		if strings.EqualFold(name, collection) {
			return collection
		}
	}
	return ""
}

// Place is what the directories above a clone say about it. A field is
// empty when no directory says it, and is otherwise spelled as on disk.
type Place struct {
	// Owner is what stands above the collection: the account, with any
	// nested groups. Empty when the collection comes first.
	Owner string
	// Collection is normally Public, Private, Work or Forks. In a layout
	// without one it is the first of two or more directories.
	Collection string
	// Language is the directory below the collection.
	Language string
}

// Locate reads the place of the clone at rel, its slash-separated path
// below the workspace.
func Locate(rel string) Place {
	parts := strings.Split(rel, "/")
	dirs := parts[:len(parts)-1]
	if i := ownedCollection(dirs); i > 0 {
		p := Place{Owner: strings.Join(dirs[:i], "/"), Collection: dirs[i]}
		if i+1 < len(dirs) {
			p.Language = dirs[i+1]
		}
		return p
	}
	switch len(dirs) {
	case 0:
		return Place{}
	case 1:
		return Place{Language: dirs[0]}
	}
	return Place{Collection: dirs[0], Language: dirs[1]}
}

// ownedCollection is the index of a collection with an owner above it, or 0.
// A workspace that starts with a collection has no owners, whatever is
// further down: by-forge puts a host's groups there, and one may be called
// "work". The exception is an owner who is called that, which shows in the
// collection right below.
func ownedCollection(dirs []string) int {
	if len(dirs) < 2 {
		return 0
	}
	if Collection(dirs[0]) != "" {
		if len(dirs) >= 3 && Collection(dirs[1]) != "" {
			return 1
		}
		return 0
	}
	for i, dir := range dirs {
		if Collection(dir) != "" {
			return i
		}
	}
	return 0
}
