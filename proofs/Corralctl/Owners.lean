/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# One folder for each owner

`prefersByOwner` and `checkOwners` (`internal/engine/layout_owner.go`), and
`refuseLayoutConflicts` (`internal/engine/migrate_layout.go`).
-/

namespace Corralctl.Owners

/-- `filed`: how many clones are in each arrangement. -/
structure Filed where
  classic : Nat
  byOwner : Nat

/-- `prefersByOwner`: the owner's own clones decide, then all of them, then
whether the run has several owners. -/
def prefersByOwner (own all : Filed) (manyOwners : Bool) : Bool :=
  if own.classic + own.byOwner > 0 then own.byOwner > own.classic
  else if all.classic + all.byOwner > 0 then all.byOwner > all.classic
  else manyOwners

/-- **A stray clone does not move the rest.** An owner with more clones in the
default layout stays there. -/
theorem majority_stays (own all : Filed) (many : Bool) (h : own.byOwner < own.classic) :
    prefersByOwner own all many = false := by
  have : own.classic + own.byOwner > 0 := by omega
  simp [prefersByOwner, this]; omega

/-- **Migrated stays migrated.** Once most of an owner's clones are in its
folder, a run without `--layout` keeps them there. -/
theorem migrated_stays_migrated (own all : Filed) (many : Bool) (h : own.classic < own.byOwner) :
    prefersByOwner own all many = true := by
  have : own.classic + own.byOwner > 0 := by omega
  simp [prefersByOwner, this, h]

/-- `checkOwners`: whether a run in the default layout is refused. -/
def refused (others : Bool) (ownClassic : Nat) : Bool := others && ownClassic = 0

/-- **Two owners are never mixed silently**, and a workspace that already
mixes them keeps working. -/
theorem second_owner_is_refused (ownClassic : Nat) :
    refused true ownClassic = true ↔ ownClassic = 0 := by
  simp [refused]

/-! ## Migrations -/

/-- `refuseLayoutConflicts` on the targets alone, each a list of segments
already in lower case, because on macOS and Windows two spellings are one
directory. -/
def accepted : List (List String) → Bool
  | [] => true
  | t :: ts => ts.all (fun u => !t.isPrefixOf u && !u.isPrefixOf t) && accepted ts

/-- **No two clones end up in one place, and none inside another.** -/
theorem targets_are_apart (ts : List (List String)) (h : accepted ts = true) :
    ts.Pairwise fun t u => t ≠ u ∧ ¬ t <+: u ∧ ¬ u <+: t := by
  induction ts with
  | nil => exact .nil
  | cons t ts ih =>
    simp only [accepted, Bool.and_eq_true, List.all_eq_true] at h
    refine List.pairwise_cons.mpr ⟨fun u hu => ?_, ih h.2⟩
    have := h.1 u hu
    simp only [Bool.not_eq_true', ← Bool.not_eq_true, List.isPrefixOf_iff_prefix] at this
    exact ⟨fun e => this.1 (e ▸ List.prefix_refl t), this.1, this.2⟩

end Corralctl.Owners
