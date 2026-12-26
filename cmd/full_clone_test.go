// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package cmd

import "testing"

func TestFullClone(t *testing.T) {
	oldFull, oldBlobless := fullClone, cloneBlobless
	t.Cleanup(func() { fullClone, cloneBlobless = oldFull, oldBlobless })

	fullClone, cloneBlobless = false, true
	if err := resolveFullClone(nil); err != nil || !cloneBlobless {
		t.Errorf("without --full-clone, blobless stands: %v", err)
	}
	fullClone = true
	if err := resolveFullClone(nil); err != nil || cloneBlobless {
		t.Errorf("--full-clone should win over the config file: %v", err)
	}
	cmd := newSettingsCmd(t)
	if err := cmd.Flags().Parse([]string{"--full-clone", "--blobless"}); err != nil {
		t.Fatal(err)
	}
	if err := resolveFullClone(cmd); err == nil {
		t.Error("--full-clone --blobless should be refused")
	}
	if err := validateCommonFlags(cmd); err == nil {
		t.Error("validateCommonFlags should report it")
	}
}
