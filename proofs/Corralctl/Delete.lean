/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# Deleting a clone: `handleDeleteRepo` in `internal/mcp/mutations_delete.go`

The one operation that cannot be undone. The clone is checked, a person is
asked, the intent is recorded, the clone is renamed aside and checked again
under its new name, and only then removed. Each field below says how one of
those steps went.
-/

namespace Corralctl.Delete

inductive Answer where
  | approved | denied
  /-- nobody has answered yet -/
  | asked
  /-- there is nobody to ask -/
  | unavailable
  deriving DecidableEq, Repr

structure Steps where
  /-- `deleteGuards` found nothing, before the rename -/
  firstChecks : Bool
  /-- false with `--no-confirm-deletes` -/
  confirmNeeded : Bool
  answer : Answer
  /-- the audit log took the intent -/
  recorded : Bool
  renamed : Bool
  /-- `stagedGuards` found nothing, after the rename -/
  secondChecks : Bool
  removed : Bool
  /-- renaming the clone back works -/
  restorable : Bool

inductive Outcome where
  | deleted
  /-- the clone is where it was -/
  | inPlace
  /-- the clone is still under its temporary name, which the error gives -/
  | aside
  deriving DecidableEq, Repr

def putBack (s : Steps) : Outcome := if s.restorable then .inPlace else .aside

/-- `handleDeleteRepo`. -/
def run (s : Steps) : Outcome :=
  if !s.firstChecks then .inPlace
  else if s.confirmNeeded && s.answer ≠ .approved then .inPlace
  else if !s.recorded then .inPlace
  else if !s.renamed then .inPlace
  else if !s.secondChecks then putBack s
  else if !s.removed then putBack s
  else .deleted

/-- **Nothing is deleted unless every step agreed**: both rounds of checks,
the person if one is to be asked, and the audit log. -/
theorem deletion_needs_every_step (s : Steps) (h : run s = .deleted) :
    s.firstChecks = true ∧ (s.confirmNeeded = true → s.answer = .approved) ∧ s.recorded = true ∧
      s.renamed = true ∧ s.secondChecks = true ∧ s.removed = true := by
  unfold run putBack at h
  repeat' split at h
  all_goals simp_all

/-- **A refusal costs nothing**: without a deletion the clone is where it was,
unless it could not be renamed back. -/
theorem refusal_leaves_the_clone (s : Steps) (h : run s ≠ .deleted) (hr : s.restorable = true) :
    run s = .inPlace := by
  revert h
  unfold run putBack
  repeat' split
  all_goals simp_all

/-- Silence is not consent. -/
theorem no_answer_no_deletion (s : Steps) (hc : s.confirmNeeded = true)
    (ha : s.answer ≠ .approved) : run s = .inPlace := by
  simp [run, hc, ha]

end Corralctl.Delete
