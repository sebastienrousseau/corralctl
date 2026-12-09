// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import "testing"

// TestValidateLayoutFlagAcceptsAValidTemplate covers the accepting path
// directly; it used to be reached only when an earlier test happened to
// leave --layout set, so a shuffled run could miss it.
func TestValidateLayoutFlagAcceptsAValidTemplate(t *testing.T) {
	orig := layout
	t.Cleanup(func() { layout = orig })
	layout = "{{.Collection}}/{{.Bucket}}/{{.Name}}"
	if err := validateLayoutFlag(); err != nil {
		t.Fatalf("a valid layout was refused: %v", err)
	}
}
