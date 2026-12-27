// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package workspace

import "testing"

func TestLocate(t *testing.T) {
	for rel, want := range map[string]Place{
		"tool":                              {},
		"go/tool":                           {Language: "go"},
		"public/tool":                       {Language: "public"},
		"Public/Go/tool":                    {Collection: "Public", Language: "Go"},
		"public/go/tool":                    {Collection: "public", Language: "go"},
		"acme/Public/Go/tool":               {Owner: "acme", Collection: "Public", Language: "Go"},
		"acme/public/tool":                  {Owner: "acme", Collection: "public"},
		"group/sub/Forks/C/tool":            {Owner: "group/sub", Collection: "Forks", Language: "C"},
		"work/Public/Go/tool":               {Owner: "work", Collection: "Public", Language: "Go"},
		"Public/Go/gitlab.com/g/work/x/api": {Collection: "Public", Language: "Go"},
		"clients/acme/tool":                 {Collection: "clients", Language: "acme"},
	} {
		if got := Locate(rel); got != want {
			t.Errorf("Locate(%q) = %+v, want %+v", rel, got, want)
		}
	}
}

func TestCollections(t *testing.T) {
	got := Collections()
	got[0] = "changed"
	if Collections()[0] != "Public" {
		t.Error("a caller could change the collections")
	}
	if Collection("fORKS") != "Forks" || Collection("Go") != "" {
		t.Error("Collection should know the four names in any case, and no other")
	}
}
