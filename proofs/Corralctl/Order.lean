/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# Dependency order: `computeTopologicalOrder` in `internal/graph/graph.go`

Repositories are numbered in alphabetical order. The Go code counts the
dependencies each one still waits for; this model asks directly whether they
have all been emitted, and the vectors check that the two agree on every
graph of up to three repositories.
-/

namespace Corralctl.Order

/-- The first repository whose dependencies have all been emitted. -/
def ready (deps : Nat → List Nat) (done todo : List Nat) : Option Nat :=
  todo.find? fun n => (deps n).all done.contains

/-- `kahnOrder`: the order, and what is left when nothing is ready. -/
def kahn (deps : Nat → List Nat) : Nat → List Nat → List Nat → List Nat × List Nat
  | 0, done, todo => (done, todo)
  | fuel + 1, done, todo =>
    match ready deps done todo with
    | none => (done, todo)
    | some n => kahn deps fuel (done ++ [n]) (todo.erase n)

def order (deps : Nat → List Nat) (nodes : List Nat) : List Nat × List Nat :=
  kahn deps nodes.length [] nodes

/-- Every repository in the list comes after all its dependencies. -/
def Ordered (deps : Nat → List Nat) (l : List Nat) : Prop :=
  ∀ pre n post, l = pre ++ n :: post → ∀ d ∈ deps n, d ∈ pre

theorem ordered_snoc (deps : Nat → List Nat) (l : List Nat) (n : Nat) (h : Ordered deps l)
    (hn : ∀ d ∈ deps n, d ∈ l) : Ordered deps (l ++ [n]) := by
  intro pre m post he d hd
  rcases List.eq_nil_or_concat post with rfl | ⟨post', x, rfl⟩
  · obtain ⟨rfl, h2⟩ := List.append_inj' he rfl
    cases h2
    exact hn d hd
  · rw [List.concat_eq_append, ← List.cons_append, ← List.append_assoc] at he
    obtain ⟨h1, _⟩ := List.append_inj' he rfl
    exact h pre m post' h1 d hd

/-- **Dependencies come first.** -/
theorem dependencies_come_first (deps : Nat → List Nat) (nodes : List Nat) :
    Ordered deps (order deps nodes).1 := by
  have key : ∀ fuel done todo, Ordered deps done → Ordered deps (kahn deps fuel done todo).1 := by
    intro fuel
    induction fuel with
    | zero => intro done todo h; exact h
    | succ k ih =>
      intro done todo h
      simp only [kahn]
      split
      · exact h
      · rename_i n hr
        apply ih
        apply ordered_snoc deps done n h
        have := List.find?_some hr
        simpa using this
  exact key _ _ _ (by intro pre n post h; simp at h)

/-- **A reported cycle is one.** Everything left over waits for something else
that is left over, so following the dependencies never ends. -/
theorem leftovers_wait_for_leftovers (deps : Nat → List Nat) (nodes : List Nat)
    (closed : ∀ n ∈ nodes, ∀ d ∈ deps n, d ∈ nodes) :
    ∀ n ∈ (order deps nodes).2, ∃ d ∈ deps n, d ∈ (order deps nodes).2 := by
  have key : ∀ fuel done todo, todo.length ≤ fuel →
      (∀ n ∈ todo, ∀ d ∈ deps n, d ∈ done ∨ d ∈ todo) →
      ∀ n ∈ (kahn deps fuel done todo).2, ∃ d ∈ deps n, d ∈ (kahn deps fuel done todo).2 := by
    intro fuel
    induction fuel with
    | zero =>
      intro done todo hl _ n hn
      have : todo = [] := List.length_eq_zero_iff.mp (by omega)
      simp [kahn, this] at hn
    | succ k ih =>
      intro done todo hl hc
      simp only [kahn]
      split
      · rename_i hr
        intro n hn
        have := List.find?_eq_none.mp hr n hn
        simp only [List.all_eq_true, List.contains_iff_mem, Classical.not_forall] at this
        obtain ⟨d, hd, hnot⟩ := this
        exact ⟨d, hd, (hc n hn d hd).resolve_left hnot⟩
      · rename_i m hr
        have hm := List.mem_of_find?_eq_some hr
        apply ih
        · rw [List.length_erase_of_mem hm]; omega
        · intro n hn d hd
          rcases hc n (List.mem_of_mem_erase hn) d hd with h | h
          · exact .inl (by simp [h])
          · by_cases he : d = m
            · exact .inl (by simp [he])
            · exact .inr ((List.mem_erase_of_ne he).mpr h)
  exact key _ _ _ (Nat.le_refl _) (fun n hn d hd => .inr (closed n hn d hd))

end Corralctl.Order
