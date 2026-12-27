/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# Limits and bounds

The caps on what one call may ask for (`internal/mcp`, `internal/github`), the
offset table of an index read back from disk (`internal/search/ondisk.go`), and
where a long text is cut (`internal/mirror`, `internal/search`).
-/

namespace Corralctl.Limits

/-- `clampSearchLimit` and `symbolLimit`: nothing asked means the default. -/
def orDefault (default most n : Int) : Int :=
  if n ≤ 0 then default else if most < n then most else n

/-- `clampFanOut` and `clampWorkers`. -/
def atLeastOne (most n : Int) : Int := if n < 1 then 1 else if most < n then most else n

/-- **No request gets more than the cap, or nothing at all.** -/
theorem orDefault_bounded {d m : Int} (n : Int) (hd : 0 < d) (h : d ≤ m) :
    0 < orDefault d m n ∧ orDefault d m n ≤ m := by
  unfold orDefault; split <;> try split
  all_goals omega

theorem atLeastOne_bounded {m : Int} (n : Int) (h : 1 ≤ m) :
    1 ≤ atLeastOne m n ∧ atLeastOne m n ≤ m := by
  unfold atLeastOne; split <;> try split
  all_goals omega

/-- A request within the cap is met as asked. -/
theorem orDefault_exact {d m n : Int} (h : 0 < n) (h' : n ≤ m) : orDefault d m n = n := by
  unfold orDefault; split <;> try split
  all_goals omega

/-- `repoCollector.wants`; a limit of 0 means no limit. -/
def wants (limit have_ : Nat) : Bool := limit = 0 || have_ < limit

/-- `repoCollector.remaining`; 0 when there is no limit or nothing is left. -/
def remaining (limit have_ : Nat) : Nat := if limit = 0 then 0 else limit - have_

/-- **Fetching stops exactly at the limit**: more is wanted when there is no
limit or some of it remains. -/
theorem wants_iff (l h : Nat) : wants l h = true ↔ l = 0 ∨ 0 < remaining l h := by
  unfold wants remaining; simp only [Bool.or_eq_true, decide_eq_true_eq]; split <;> omega

/-- Taking what remains never passes the limit. -/
theorem remaining_within (l h : Nat) (hl : l ≠ 0) (hh : h ≤ l) : h + remaining l h = l := by
  unfold remaining; simp [hl]; omega

/-- `backoff`, in seconds. -/
def backoff (attempt : Nat) : Nat := if 8 < 2 ^ (attempt - 1) then 8 else 2 ^ (attempt - 1)

/-- **A retry always waits, and never longer than eight seconds.** -/
theorem backoff_bounded (a : Nat) : 1 ≤ backoff a ∧ backoff a ≤ 8 := by
  have : 0 < 2 ^ (a - 1) := Nat.pow_pos (by decide)
  unfold backoff; split <;> omega

/-! ## The offset table of an index file -/

/-- `checkOffsets`: one more offset than lists, closed by the number of
postings, and never decreasing. -/
def offsetsOk (offs : List Nat) (lists posts : Nat) : Bool :=
  offs.length = lists + 1 && (lists = 0 || offs.getD lists 0 = posts) &&
    (List.range lists).all fun i => offs.getD i 0 ≤ offs.getD (i + 1) 0 && offs.getD (i + 1) 0 ≤ posts

/-- **A corrupt index file cannot make a lookup read out of bounds.** For
every list, both ends are in the table, in order, and inside the postings. -/
theorem slices_in_bounds {offs : List Nat} {lists posts : Nat} (h : offsetsOk offs lists posts = true)
    {i : Nat} (hi : i < lists) :
    i + 1 < offs.length ∧ offs.getD i 0 ≤ offs.getD (i + 1) 0 ∧ offs.getD (i + 1) 0 ≤ posts := by
  simp only [offsetsOk, Bool.and_eq_true, decide_eq_true_eq, List.all_eq_true, List.mem_range] at h
  exact ⟨by omega, h.2 i hi⟩

/-! ## Cutting a text -/

/-- `isRuneStart` and `utf8Start`: not the inside of a character. -/
def starts (b : Nat) : Bool := !(128 ≤ b && b < 192)

/-- Where `bound` and `trimHitText` cut: back from `n` to the start of a
character. -/
def cut (bytes : List Nat) : Nat → Nat
  | 0 => 0
  | n + 1 => if starts (bytes.getD (n + 1) 0) then n + 1 else cut bytes n

theorem cut_le (b : List Nat) (n : Nat) : cut b n ≤ n := by
  induction n with
  | zero => simp [cut]
  | succ n ih => unfold cut; split <;> omega

/-- **A cut never falls inside a character**, so what is shown stays valid
text and no longer than allowed. -/
theorem cut_at_start (b : List Nat) (n : Nat) : cut b n = 0 ∨ starts (b.getD (cut b n) 0) = true := by
  induction n with
  | zero => simp [cut]
  | succ n ih =>
    unfold cut; split
    · right; assumption
    · exact ih

end Corralctl.Limits
