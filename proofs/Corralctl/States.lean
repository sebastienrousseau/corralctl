/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# What a clone, a repository or a check run is called

The combined result of CI (`internal/github/pulls.go`), the visibility and the
filters of a listing (`internal/forge`), and the Finder tag that says whether a
clone holds unfinished work (`internal/engine/finder_tags.go`).
-/

namespace Corralctl.States

/-! ## CI -/

inductive Run where
  | unfinished | bad | fine
  deriving DecidableEq, Repr

inductive Verdict where
  | none | success | pending | failure
  deriving DecidableEq, Repr

/-- `addRun` and `addStatus` over every run, then `String`. -/
def verdict (runs : List Run) : Verdict :=
  if runs.contains .bad then .failure
  else if runs.contains .unfinished then .pending
  else if runs = [] then .none else .success

/-- **CI is green only when something ran, all of it finished and none of it
failed.** `deps apply` merges on this word. -/
theorem green_means_all_fine {runs : List Run} (h : verdict runs = .success) :
    runs ≠ [] ∧ ∀ r ∈ runs, r = .fine := by
  unfold verdict at h
  split at h <;> try contradiction
  split at h <;> try contradiction
  split at h <;> try contradiction
  next hb hu hn =>
    refine ⟨hn, fun r hr => ?_⟩
    cases r with
    | fine => rfl
    | bad => simp_all
    | unfinished => simp_all

/-- The order in which results arrive does not matter. -/
theorem verdict_order {a b : List Run} (h : a.Perm b) : verdict a = verdict b := by
  have e : ∀ r, a.contains r = b.contains r := fun r => by
    rw [Bool.eq_iff_iff]; simp [h.mem_iff]
  have n : a = [] ↔ b = [] := ⟨fun x => by subst x; exact h.nil_eq.symm, fun x => by subst x; exact h.eq_nil⟩
  simp only [verdict, e, n]

/-! ## Visibility and filters -/

/-- `NormalizeVisibility`, on the word a forge gives in lower case without
outer spaces. True is private. -/
def isPrivate (flag : Bool) (word : String) : Bool := flag || word = "private" || word = "internal"

/-- **A repository its forge calls private is never filed as public.** -/
theorem private_is_private (f : Bool) (w : String) (h : f = true ∨ w = "private" ∨ w = "internal") :
    isPrivate f w = true := by
  rcases h with h | h | h <;> simp [isPrivate, h]

structure Repo where
  fork : Bool
  archived : Bool
  isPrivate : Bool

/-- `keepRepo`; the wanted visibility is none, or some value of `isPrivate`. -/
def keep (r : Repo) (forks archived : Bool) (want : Option Bool) : Bool :=
  !((!forks && r.fork) || (!archived && r.archived)) && (want = none || want = some r.isPrivate)

/-- **Asking for public repositories never brings a private one.** -/
theorem public_only (r : Repo) (f a : Bool) (h : keep r f a (some false) = true) : r.isPrivate = false := by
  revert h; cases hp : r.isPrivate <;> simp [keep, hp]

/-- Without any filter, everything is kept. -/
theorem no_filter_keeps_all (r : Repo) : keep r true true none = true := by simp [keep]

/-! ## The tag on a clone -/

structure Clone where
  failed : Bool
  conflict : Bool
  diverged : Bool
  dirty : Bool
  unpushed : Bool
  stash : Bool
  worktree : Bool
  archived : Bool
  experiment : Bool
  dormant : Bool

/-- `determineOperationalTag`. -/
def tag (c : Clone) : String :=
  if c.failed || c.conflict || c.diverged then "Needs Fix"
  else if c.dirty || c.unpushed || c.stash then "In-Flight"
  else if c.worktree then "Worktree"
  else if c.archived then "On Hold"
  else if c.experiment then "Experiment"
  else if c.dormant then "Dormant"
  else ""

/-- **A clone with unfinished work never looks idle**: no other state hides
uncommitted, unpushed or stashed changes. -/
theorem work_is_shown (c : Clone) (h : (c.dirty || c.unpushed || c.stash) = true) :
    tag c = "Needs Fix" ∨ tag c = "In-Flight" := by
  unfold tag; split
  · exact .inl rfl
  · exact .inr (by simp)

/-- **A failure is always shown.** -/
theorem failure_is_shown (c : Clone) (h : c.failed = true) : tag c = "Needs Fix" := by simp [tag, h]

/-! ## The tags of a folder -/

/-- What the loops of `mergeFinderTags` do: keep the first of each. -/
def firsts : List String → List String → List String
  | seen, [] => seen
  | seen, t :: ts => firsts (if seen.contains t then seen else seen ++ [t]) ts

/-- `mergeFinderTags`; `ours` is sorted, and `managed` says which are ours. -/
def merge (managed : String → Bool) (theirs ours : List String) : List String :=
  firsts (firsts [] (theirs.filter (!managed ·))) ours

theorem mem_firsts (seen ts : List String) (x : String) : x ∈ firsts seen ts ↔ x ∈ seen ∨ x ∈ ts := by
  induction ts generalizing seen with
  | nil => simp [firsts]
  | cons t ts ih =>
    rw [firsts, ih]; split <;> simp_all
    · constructor
      · rintro (h | h); exact .inl h; exact .inr (.inr h)
      · rintro (h | h | h); exact .inl h; exact .inl (h ▸ ‹_›); exact .inr h
    · constructor <;> rintro h <;> simp_all [or_assoc]

/-- **A tag the user gave a folder is never removed**, and a tag appears only
when the user or corralctl put it there. -/
theorem mem_merge (m : String → Bool) (theirs ours : List String) (x : String) :
    x ∈ merge m theirs ours ↔ (x ∈ theirs ∧ m x = false) ∨ x ∈ ours := by
  simp [merge, mem_firsts]

theorem firsts_nodup (seen ts : List String) (h : seen.Nodup) : (firsts seen ts).Nodup := by
  induction ts generalizing seen with
  | nil => exact h
  | cons t ts ih =>
    rw [firsts]; apply ih; split
    · exact h
    · next hc =>
      rw [List.nodup_append]
      refine ⟨h, by simp, fun a ha b hb => ?_⟩
      simp at hb hc; subst hb; exact fun e => hc (e ▸ ha)

/-- No tag appears twice. -/
theorem merge_nodup (m : String → Bool) (theirs ours : List String) : (merge m theirs ours).Nodup :=
  firsts_nodup _ _ (firsts_nodup _ _ List.nodup_nil)

end Corralctl.States
