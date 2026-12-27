/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# Rolling an update out: `internal/deps/canary.go`, `fold.go`

`deps apply` merges one update into many repositories. One of them, the canary,
takes it first, and the others wait for its CI. A repository has one release
under way at a time. `settle` is `settleMissing` (`cmd/worktree.go`), which says
what became of worktrees git was asked to forget.
-/

namespace Corralctl.Rollout

/-- A `RepoFold`: the updates it merges, by number. -/
structure Fold where
  repo : Nat
  createBranch : Bool
  merges : List Nat
  deriving DecidableEq, Repr

def members (folds : List Fold) (k : Nat) : List Fold := folds.filter (·.merges.contains k)

/-- `pickCanary`: one whose release branch is new, or the first. -/
def pick (ms : List Fold) : Option Nat := ((ms.find? (·.createBranch)).or ms.head?).map (·.repo)

/-- `canaries`: only a fleet with two members or more has one. -/
def canary (folds : List Fold) (fleets : List Nat) (k : Nat) : Option Nat :=
  if fleets.contains k && 2 ≤ (members folds k).length then pick (members folds k) else none

def goesNow (folds : List Fold) (fleets : List Nat) (repo k : Nat) : Bool :=
  canary folds fleets k = none || canary folds fleets k = some repo

/-- What a repository merges in the first round of `Stage`. -/
def kept (folds : List Fold) (fleets : List Nat) (f : Fold) : List Nat :=
  f.merges.filter (goesNow folds fleets f.repo)

/-- The repositories that wait at the gate of an update. -/
def waiting (folds : List Fold) (fleets : List Nat) (k : Nat) : List Nat :=
  ((members folds k).filter (fun f => !goesNow folds fleets f.repo k)).map (·.repo)

/-- **Only the canary takes a gated update first.** -/
theorem only_canary_first {folds fleets f k c} (hc : canary folds fleets k = some c)
    (h : k ∈ kept folds fleets f) : f.repo = c := by
  simp [kept, goesNow, hc] at h; exact h.2.symm

/-- **No update is lost**: each is merged now, or its repository waits. -/
theorem none_lost {folds : List Fold} {fleets f k} (hf : f ∈ folds) (hk : k ∈ f.merges) :
    k ∈ kept folds fleets f ∨ f.repo ∈ waiting folds fleets k := by
  cases h : goesNow folds fleets f.repo k with
  | true => exact .inl (by simp [kept, hk, h])
  | false =>
    refine .inr ?_
    simp only [waiting, List.mem_map, List.mem_filter, members]
    exact ⟨f, ⟨⟨hf, by simpa using hk⟩, by simp [h]⟩, rfl⟩

/-- **Nothing is merged and made to wait at once.** -/
theorem not_both {folds : List Fold} {fleets f k} (h : k ∈ kept folds fleets f) :
    f.repo ∉ waiting folds fleets k := by
  simp only [kept, List.mem_filter] at h
  simp only [waiting, List.mem_map, List.mem_filter]
  rintro ⟨g, ⟨_, hg⟩, e⟩
  rw [e, h.2] at hg; contradiction

/-- **A canary is one of the repositories that take the update**, so waiting
for it is waiting for something that happens. -/
theorem canary_is_member {folds fleets k c} (h : canary folds fleets k = some c) :
    ∃ f ∈ folds, f.repo = c ∧ k ∈ f.merges := by
  unfold canary at h; split at h <;> try contradiction
  simp only [pick, Option.map_eq_some_iff] at h
  obtain ⟨f, hf, rfl⟩ := h
  have : f ∈ members folds k := by
    cases hfind : (members folds k).find? (·.createBranch) with
    | some g => simp [hfind] at hf; exact hf ▸ List.mem_of_find?_eq_some hfind
    | none => simp [hfind] at hf; exact List.mem_of_head? hf
  simp only [members, List.mem_filter, List.contains_iff_mem] at this
  exact ⟨f, this.1, rfl, this.2⟩

/-- What `target` reads of a `RepoState`. -/
structure Release where
  known : Bool
  tagged : Bool
  otherOpen : Bool
  mergedUntagged : Bool
  deriving DecidableEq, Repr

/-- `target` finds a branch to merge into. -/
def ready (r : Release) : Bool := r.known && r.tagged && !r.otherOpen && !r.mergedUntagged

/-- **A second release is never started** beside an open one, or over one that
was merged and is not tagged yet. -/
theorem one_release (r : Release) (h : ready r = true) : r.otherOpen = false ∧ r.mergedUntagged = false := by
  revert h; cases r with | mk a b c d => cases a <;> cases b <;> cases c <;> cases d <;> decide

/-- An entry: whether it is pruned, and whether it has an error. -/
abbrev Entry := Bool × Bool

/-- `settleMissing`. -/
def settle (gitFailed : Bool) (e : Entry) : Entry :=
  if e.1 || e.2 then e else if gitFailed then (false, true) else (true, false)

/-- **Everything is accounted for**: after settling, an entry is pruned or says
why not. -/
theorem settled (g : Bool) (e : Entry) : ((settle g e).1 || (settle g e).2) = true := by
  cases g <;> cases e with | mk a b => cases a <;> cases b <;> decide

/-- **Nothing is called pruned when git failed**, unless it was already. -/
theorem failure_is_told (e : Entry) (h : (settle true e).1 = true) : e.1 = true := by
  revert h; cases e with | mk a b => cases a <;> cases b <;> decide

end Corralctl.Rollout
