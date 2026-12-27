/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# Code search: `internal/search/candidates.go`

The trigram index narrows a search to candidate files. A file it leaves out is
never opened, so leaving out one that matches would be a silent wrong answer.
-/

namespace Corralctl.Search

/-- `intersect`, on two sorted lists of file numbers. -/
def intersect : List Nat → List Nat → List Nat
  | [], _ => []
  | _ :: _, [] => []
  | a :: as, b :: bs =>
    if a = b then a :: intersect as bs
    else if a < b then intersect as (b :: bs)
    else intersect (a :: as) bs
termination_by a b => a.length + b.length

/-- `mergeSorted`. -/
def mergeSorted : List Nat → List Nat → List Nat
  | [], bs => bs
  | a :: as, [] => a :: as
  | a :: as, b :: bs =>
    if a = b then a :: mergeSorted as bs
    else if a < b then a :: mergeSorted as (b :: bs)
    else b :: mergeSorted (a :: as) bs
termination_by a b => a.length + b.length

abbrev Sorted (l : List Nat) : Prop := l.Pairwise (· < ·)

theorem mem_intersect (a b : List Nat) (ha : Sorted a) (hb : Sorted b) (x : Nat) :
    x ∈ intersect a b ↔ x ∈ a ∧ x ∈ b := by
  induction a, b using intersect.induct with
  | case1 b => simp [intersect]
  | case2 a as => simp [intersect]
  | case3 as b bs ih =>
    have ha' := List.pairwise_cons.mp ha
    have hb' := List.pairwise_cons.mp hb
    simp only [intersect, ite_true, List.mem_cons, ih ha'.2 hb'.2]
    constructor
    · rintro (h | h)
      · exact ⟨.inl h, .inl h⟩
      · exact ⟨.inr h.1, .inr h.2⟩
    · rintro ⟨h1 | h1, h2 | h2⟩
      · exact .inl h1
      · exact .inl h1
      · exact .inl h2
      · exact .inr ⟨h1, h2⟩
  | case4 a as b bs hne hlt ih =>
    have ha' := List.pairwise_cons.mp ha
    have hb' := List.pairwise_cons.mp hb
    simp only [intersect, hne, hlt, ite_true, ite_false, ih ha'.2 hb]
    simp only [List.mem_cons]
    constructor
    · rintro ⟨h1, h2⟩; exact ⟨.inr h1, h2⟩
    · rintro ⟨h1 | h1, h2⟩
      · subst h1
        rcases h2 with h2 | h2
        · exact absurd h2 hne
        · have := hb'.1 _ h2; omega
      · exact ⟨h1, h2⟩
  | case5 a as b bs hne hgt ih =>
    have ha' := List.pairwise_cons.mp ha
    have hb' := List.pairwise_cons.mp hb
    simp only [intersect, hne, hgt, ite_false, ih ha hb'.2]
    simp only [List.mem_cons]
    constructor
    · rintro ⟨h1, h2⟩; exact ⟨h1, .inr h2⟩
    · rintro ⟨h1, h2 | h2⟩
      · subst h2
        rcases h1 with h1 | h1
        · exact absurd h1.symm hne
        · have := ha'.1 _ h1; omega
      · exact ⟨h1, h2⟩

theorem intersect_sublist (a b : List Nat) : (intersect a b).Sublist a := by
  induction a, b using intersect.induct with
  | case1 b => simp [intersect]
  | case2 a as => simp [intersect]
  | case3 as b bs ih => simp only [intersect, ite_true]; exact ih.cons_cons _
  | case4 a as b bs hne hlt ih => simp only [intersect, hne, hlt, ite_true, ite_false]; exact ih.cons _
  | case5 a as b bs hne hgt ih => simp only [intersect, hne, hgt, ite_false]; exact ih

theorem intersect_sorted (a b : List Nat) (ha : Sorted a) : Sorted (intersect a b) :=
  ha.sublist (intersect_sublist a b)

/-- Merging loses no file and adds none. -/
theorem mem_mergeSorted (a b : List Nat) (x : Nat) :
    x ∈ mergeSorted a b ↔ x ∈ a ∨ x ∈ b := by
  induction a, b using mergeSorted.induct with
  | case1 b => simp [mergeSorted]
  | case2 a as => simp [mergeSorted]
  | case3 as b bs ih => simp only [mergeSorted, ite_true, List.mem_cons, ih]; grind
  | case4 a as b bs hne hlt ih =>
    simp only [mergeSorted, hne, hlt, ite_true, ite_false, List.mem_cons, ih]; grind
  | case5 a as b bs hne hgt ih =>
    simp only [mergeSorted, hne, hgt, ite_false, List.mem_cons, ih]; grind

/-- The three-character windows of a text. -/
def trigrams {α : Type} : List α → List (α × α × α)
  | a :: b :: c :: rest => (a, b, c) :: trigrams (b :: c :: rest)
  | _ => []

theorem trigrams_append_right {α : Type} (pre d : List α) :
    ∀ t ∈ trigrams d, t ∈ trigrams (pre ++ d) := by
  induction pre with
  | nil => intro t h; exact h
  | cons p ps ih =>
    intro t h
    have := ih t h
    match hq : ps ++ d with
    | [] | [_] => simp [hq, trigrams] at this
    | a :: b :: rest => rw [hq] at this; simp [hq, trigrams, this]

theorem trigrams_append_left {α : Type} (d post : List α) :
    ∀ t ∈ trigrams d, t ∈ trigrams (d ++ post) := by
  induction d using trigrams.induct with
  | case1 a b c rest ih =>
    intro t h
    simp only [trigrams, List.mem_cons] at h
    simp only [List.cons_append, trigrams, List.mem_cons]
    rcases h with h | h
    · exact .inl h
    · exact .inr (ih t h)
  | case2 d h => intro t ht; unfold trigrams at ht; split at ht
                 · exact absurd rfl (h _ _ _ _)
                 · simp at ht

/-- A file that contains the pattern contains every trigram of it. -/
theorem trigrams_of_infix {α : Type} (pattern text : List α) (h : pattern <:+: text) :
    ∀ t ∈ trigrams pattern, t ∈ trigrams text := by
  obtain ⟨pre, post, rfl⟩ := h
  intro t ht
  exact trigrams_append_left _ _ t (trigrams_append_right pre pattern t ht)

/-- `intersectTrigrams` over the lists of the pattern's trigrams. -/
def narrow (first : List Nat) (lists : List (List Nat)) : List Nat := lists.foldl intersect first

theorem mem_narrow (lists : List (List Nat)) (x : Nat) :
    ∀ first, Sorted first → (∀ l ∈ lists, Sorted l) → x ∈ first → (∀ l ∈ lists, x ∈ l) →
      x ∈ narrow first lists := by
  induction lists with
  | nil => intro f _ _ hx _; exact hx
  | cons l ls ih =>
    intro f hf hs hx hl
    exact ih _ (intersect_sorted f l hf) (fun m hm => hs m (by simp [hm]))
      ((mem_intersect f l hf (hs l (by simp)) x).mpr ⟨hx, hl l (by simp)⟩)
      (fun m hm => hl m (by simp [hm]))

/-- **The index never hides a match.** `posting t` lists, in order, the files
that have trigram `t`. A file that contains the pattern is still a candidate
after every trigram of the pattern has narrowed the search. -/
theorem no_match_is_hidden {α : Type} (files : Nat → List α) (posting : α × α × α → List Nat)
    (sorted : ∀ t, Sorted (posting t))
    (complete : ∀ id t, t ∈ trigrams (files id) → id ∈ posting t)
    (pattern : List α) (id : Nat) (h : pattern <:+: files id)
    (t : α × α × α) (ts : List (α × α × α)) (ht : trigrams pattern = t :: ts) :
    id ∈ narrow (posting t) (ts.map posting) := by
  have hin : ∀ u ∈ trigrams pattern, id ∈ posting u := fun u hu =>
    complete id u (trigrams_of_infix pattern _ h u hu)
  rw [ht] at hin
  apply mem_narrow
  · exact sorted t
  · intro l hl; obtain ⟨u, _, rfl⟩ := List.mem_map.mp hl; exact sorted u
  · exact hin t (by simp)
  · intro l hl; obtain ⟨u, hu, rfl⟩ := List.mem_map.mp hl; exact hin u (by simp [hu])

end Corralctl.Search
