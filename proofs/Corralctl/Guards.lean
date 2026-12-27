/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# Refusals

`HasUnpublishedWork` (`internal/git/git.go`), `pullRefusal`
(`internal/git/pull_guard.go`), `syncguard` and `pruneReason`
(`internal/mcp/mutations_worktree.go`). What git answered is the input here;
running git is not modelled.
-/

namespace Corralctl.Guards

/-- What one check found. -/
inductive Evidence where
  | clean
  | work
  /-- the check itself failed -/
  | unknown
  deriving DecidableEq, Repr

/-- The checks `HasUnpublishedWork` makes, in its order. -/
structure Clone where
  workingTree : Evidence
  stash : Evidence
  submodules : Evidence
  commits : Evidence
  sharedClones : Evidence
  worktrees : Evidence
  tags : Evidence

/-- `HasUnpublishedWork`: true keeps the clone. -/
def hasUnpublishedWork (c : Clone) : Bool :=
  c.workingTree ≠ .clean || c.stash ≠ .clean || c.submodules ≠ .clean || c.commits ≠ .clean ||
    c.sharedClones ≠ .clean || c.worktrees ≠ .clean || c.tags ≠ .clean

/-- **A clone is deletable only when every check ran and found nothing.** A
check that fails counts against deleting, never for it. -/
theorem delete_needs_all_evidence (c : Clone) :
    hasUnpublishedWork c = false ↔
      c.workingTree = .clean ∧ c.stash = .clean ∧ c.submodules = .clean ∧ c.commits = .clean ∧
        c.sharedClones = .clean ∧ c.worktrees = .clean ∧ c.tags = .clean := by
  simp [hasUnpublishedWork, and_assoc]

/-- What `pullRefusal` learns: whether git named its directory, whether an
operation is under way, and how many commits upstream lacks, if it can be
told. -/
structure Branch where
  gitDirRead : Bool
  inProgress : Bool
  ahead : Option Nat

def pullRefused (b : Branch) : Bool :=
  !b.gitDirRead || b.inProgress || b.ahead ≠ some 0

/-- **A pull never rebases local commits.** It runs only when upstream is
known to have every commit of the branch. -/
theorem pull_needs_a_published_branch (b : Branch) (h : pullRefused b = false) :
    b.gitDirRead = true ∧ b.inProgress = false ∧ b.ahead = some 0 := by
  simpa [pullRefused, and_assoc] using h

/-- `OriginMismatch`: the identity wanted, if the forge gave one, and the
origin found, if it could be read. -/
def originRefused (want origin : Option String) : Bool :=
  match want with
  | none => false
  | some w => origin ≠ some w

/-- **A clone of something else is never taken for this repository**, and nor
is one whose origin cannot be read. -/
theorem origin_must_match (want : String) (origin : Option String)
    (h : originRefused (some want) origin = false) : origin = some want := by
  simpa [originRefused] using h

/-- `BranchRefusal`. A branch git cannot name is let through here; the pull
that follows refuses it, having no upstream. -/
def branchRefused (empty : Bool) (current : Option String) (default_ : String) : Bool :=
  empty || (match current with | none => false | some b => b ≠ default_)

theorem other_branch_is_refused (current default_ : String) (h : current ≠ default_) :
    branchRefused false (some current) default_ = true := by
  simp [branchRefused, h]

/-- The two guards together: with no branch name there is no upstream, so
nothing is pulled. -/
theorem unnamed_branch_is_not_pulled (b : Branch) (h : b.ahead = none) : pullRefused b = true := by
  simp [pullRefused, h]

/-- `pruneReason`: whether a worktree is in scope. -/
def pruned (missing temporary tempOnly : Bool) : Bool :=
  !(tempOnly && !temporary) && (missing || temporary)

/-- **A worktree that exists at an ordinary path is never pruned.** -/
theorem ordinary_worktree_is_kept (tempOnly : Bool) : pruned false false tempOnly = false := by
  cases tempOnly <;> rfl

theorem temp_only_means_temp_only (missing : Bool) : pruned missing false true = false := by
  cases missing <;> rfl

/-- `runOutcomeError` and `exitStatus` (`internal/engine`). -/
def exitCode (canceled outputFailed : Bool) (failed : Nat) : Nat :=
  if canceled then 130 else if outputFailed || failed > 0 then 1 else 0

/-- **Exit 0 means that everything worked.** -/
theorem success_means_success (canceled outputFailed : Bool) (failed : Nat) :
    exitCode canceled outputFailed failed = 0 ↔
      canceled = false ∧ outputFailed = false ∧ failed = 0 := by
  cases canceled <;> cases outputFailed <;> simp [exitCode]

end Corralctl.Guards
