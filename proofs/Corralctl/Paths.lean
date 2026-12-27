/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# Where a clone may go

`cleanLayoutPath` (`internal/engine/layout.go`) turns a rendered layout into a
path below the workspace, or refuses it. `escapesRoot`
(`internal/safefs/safefs.go`) is the same question for a file an agent asks
for. `Locate` (`internal/workspace/place.go`) reads the path back. A path is a
list of the segments between its slashes, as on Linux and macOS.
-/

namespace Corralctl.Paths

/-- `strings.HasPrefix`, on characters so that Lean can compute it. -/
def hasPrefix (s p : String) : Bool := p.toList.isPrefixOf s.toList

/-- One segment of `filepath.Clean`, on a stack whose top is its head. -/
def push (rooted : Bool) (stack : List String) (seg : String) : List String :=
  if seg = "" || seg = "." then stack
  else if seg = ".." then
    match stack with
    | [] => if rooted then [] else [".."]
    | top :: below => if top = ".." then ".." :: stack else below
  else seg :: stack

/-- `filepath.Clean`: whether the path starts with a slash, and its segments.
No segments means "." or, when rooted, "/". -/
def clean (segs : List String) : Bool × List String :=
  let rooted := segs.length > 1 && segs.head? = some ""
  (rooted, (segs.foldl (push rooted) []).reverse)

/-- `escapesRoot` applied to a cleaned path. -/
def escapesRoot (segs : List String) : Bool :=
  let c := clean segs
  c.1 || c.2.head? = none || c.2.head? = some ".."

/-- `cleanLayoutPath`. It also refuses a name that starts with two dots, or a
layout that starts with a backslash, which is a root on Windows. -/
def cleanLayoutPath (segs : List String) : Option (List String) :=
  let c := clean segs
  if c.1 || c.2.head? = none || hasPrefix (c.2.head?.getD "") ".."
      || hasPrefix (segs.head?.getD "") "\\" then none
  else some c.2

/-- In a cleaned stack every ".." is below every name, and no segment is empty
or ".". -/
def Tidy (stack : List String) : Prop :=
  ∃ names ups, stack = names ++ List.replicate ups ".." ∧
    ∀ n ∈ names, n ≠ "" ∧ n ≠ "." ∧ n ≠ ".."

theorem push_tidy (rooted : Bool) (stack : List String) (seg : String) (h : Tidy stack) :
    Tidy (push rooted stack seg) := by
  obtain ⟨names, ups, rfl, hn⟩ := h
  unfold push
  split
  · exact ⟨names, ups, rfl, hn⟩
  · rename_i h1
    simp only [Bool.or_eq_true, decide_eq_true_eq, not_or] at h1
    split
    · cases names with
      | nil =>
        cases ups with
        | zero =>
          cases rooted
          · exact ⟨[], 1, by simp, by simp⟩
          · exact ⟨[], 0, by simp, by simp⟩
        | succ k => exact ⟨[], k + 2, by simp [List.replicate_succ], by simp⟩
      | cons n ns =>
        have := hn n (by simp)
        refine ⟨ns, ups, by simp [this.2.2], fun m hm => hn m (by simp [hm])⟩
    · rename_i h2
      exact ⟨seg :: names, ups, by simp, by
        intro m hm
        rcases List.mem_cons.mp hm with rfl | hm
        · exact ⟨h1.1, h1.2, h2⟩
        · exact hn m hm⟩

theorem foldl_tidy (rooted : Bool) (segs : List String) :
    ∀ stack, Tidy stack → Tidy (segs.foldl (push rooted) stack) := by
  induction segs with
  | nil => intro s h; exact h
  | cons a as ih => intro s h; exact ih _ (push_tidy rooted s a h)

/-- A cleaned path that does not start with ".." has none at all. -/
theorem no_dots_inside (segs : List String) (h : (clean segs).2.head? ≠ some "..") :
    ∀ s ∈ (clean segs).2, s ≠ "" ∧ s ≠ "." ∧ s ≠ ".." := by
  obtain ⟨names, ups, hs, hn⟩ := foldl_tidy (clean segs).1 segs [] ⟨[], 0, by simp, by simp⟩
  have hc : (clean segs).2 = List.replicate ups ".." ++ names.reverse := by
    show (segs.foldl (push (clean segs).1) []).reverse = _
    rw [hs]; simp
  cases ups with
  | succ k => rw [hc] at h; simp [List.replicate_succ] at h
  | zero => intro s hm; rw [hc] at hm; exact hn s (by simpa using hm)

/-- **A layout cannot leave the workspace.** The path it is given has at least
one segment, and none is empty, "." or "..": joined to the workspace it is
strictly below it. -/
theorem layout_stays_inside (segs path : List String) (h : cleanLayoutPath segs = some path) :
    path ≠ [] ∧ ∀ s ∈ path, s ≠ "" ∧ s ≠ "." ∧ s ≠ ".." := by
  unfold cleanLayoutPath at h
  simp only at h
  split at h
  · contradiction
  · rename_i hc
    simp only [Option.some.injEq] at h
    simp only [Bool.or_eq_true, decide_eq_true_eq, not_or] at hc
    subst h
    refine ⟨fun e => hc.1.1.2 (by simp [e]), no_dots_inside segs fun e => hc.1.2 ?_⟩
    rw [e]; decide

/-- **A file an agent names cannot leave the clone.** -/
theorem file_stays_inside (segs : List String) (h : escapesRoot segs = false) :
    (clean segs).1 = false ∧ (clean segs).2 ≠ [] ∧
      ∀ s ∈ (clean segs).2, s ≠ "" ∧ s ≠ "." ∧ s ≠ ".." := by
  unfold escapesRoot at h
  simp only [Bool.or_eq_false_iff, decide_eq_false_iff_not] at h
  exact ⟨h.1.1, fun e => h.1.2 (by simp [e]), no_dots_inside segs h.2⟩

/-! ## Reading a path back: `Locate` -/

structure Place where
  owner : List String := []
  collection : String := ""
  language : String := ""
  deriving DecidableEq, Repr

/-- `workspace.Collection(name) != ""`. -/
def isCollection (name : String) : Bool :=
  ["public", "private", "work", "forks"].contains name.toLower

/-- `ownedCollection`, where 0 means there is none. -/
def ownedCollection (dirs : List String) : Nat :=
  match dirs with
  | [] | [_] => 0
  | a :: b :: rest =>
    if isCollection a then (if rest ≠ [] && isCollection b then 1 else 0)
    else match (a :: b :: rest).findIdx? isCollection with
      | some i => i
      | none => 0

/-- `Locate`, on the directories above the clone. -/
def locate (dirs : List String) : Place :=
  let i := ownedCollection dirs
  if i > 0 then ⟨dirs.take i, dirs.getD i "", dirs.getD (i + 1) ""⟩
  else match dirs with
    | [] => {}
    | [l] => { language := l }
    | c :: l :: _ => { collection := c, language := l }

/-- **An owner's folder is read as the owner**, even for an owner whose name
is that of a collection. -/
theorem owner_layout_is_read_back (o c l : String) (hc : isCollection c = true) :
    locate [o, c, l] = ⟨[o], c, l⟩ := by
  cases ho : isCollection o <;>
    simp [locate, ownedCollection, ho, hc, List.findIdx?_cons]

/-- The default layout is read as before. -/
theorem classic_layout_is_read_back (c l : String) (hc : isCollection c = true) :
    locate [c, l] = ⟨[], c, l⟩ := by
  simp [locate, ownedCollection, hc]

end Corralctl.Paths
