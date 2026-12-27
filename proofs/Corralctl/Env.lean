/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# Settings handed to git: `withConfig`, `inheritedConfigCount`

corralctl disarms hooks and scopes credentials through `GIT_CONFIG_COUNT`,
`GIT_CONFIG_KEY_n` and `GIT_CONFIG_VALUE_n`. The user may have set some too.
Numbering from the wrong place would lose theirs, or let theirs win.
-/

namespace Corralctl.Env

/-- The variables that matter; a value of the count that is no number is
`none`, as `strconv.Atoi` failing or giving less than zero. -/
inductive Var where
  | count (n : Option Nat)
  | entry (n : Nat) (key value : String)
  | other
  deriving DecidableEq, Repr

/-- `inheritedConfigCount`: the last one stands. -/
def inherited (env : List Var) : Nat :=
  env.foldl (fun acc v => match v with | .count n => n.getD 0 | _ => acc) 0

def number (base : Nat) (pairs : List (String × String)) : List Var :=
  (pairs.zipIdx base).map fun p => .entry p.2 p.1.1 p.1.2

/-- `withConfig`. -/
def withConfig (env : List Var) (pairs : List (String × String)) : List Var :=
  if pairs = [] then env else env ++ number (inherited env) pairs ++ [.count (some (inherited env + pairs.length))]

theorem inherited_append_count (env : List Var) (n : Nat) : inherited (env ++ [.count (some n)]) = n := by
  simp [inherited]

/-- **git reads every setting**: the count covers the user's and ours. -/
theorem count_covers_all (env : List Var) (pairs : List (String × String)) :
    inherited (withConfig env pairs) = inherited env + pairs.length := by
  unfold withConfig; split
  · simp_all
  · exact inherited_append_count _ _

/-- **Ours come after the user's**, and git lets the last one win: an entry we
add never takes the number of one that was there. -/
theorem ours_come_last (env : List Var) (pairs : List (String × String)) {n : Nat} {k v : String}
    (h : .entry n k v ∈ number (inherited env) pairs) :
    inherited env ≤ n ∧ n < inherited env + pairs.length := by
  simp only [number, List.mem_map] at h
  obtain ⟨⟨p, i⟩, hm, he⟩ := h
  have := List.mem_zipIdx hm
  simp at he; omega

/-- **Nothing the user set is dropped.** -/
theorem keeps_the_users (env : List Var) (pairs : List (String × String)) {v : Var} (h : v ∈ env) :
    v ∈ withConfig env pairs := by
  unfold withConfig; split <;> simp [h]

/-- Each of ours is there. -/
theorem adds_each (env : List Var) (pairs : List (String × String)) (i : Nat) (hi : i < pairs.length) :
    .entry (inherited env + i) pairs[i].1 pairs[i].2 ∈ withConfig env pairs := by
  have hne : pairs ≠ [] := by rintro rfl; simp at hi
  simp only [withConfig, hne, ite_false, List.mem_append, number, List.mem_map]
  refine .inl (.inr ⟨(pairs[i], inherited env + i), ?_, rfl⟩)
  rw [List.mem_iff_getElem]
  exact ⟨i, by simpa using hi, by simp⟩

end Corralctl.Env
