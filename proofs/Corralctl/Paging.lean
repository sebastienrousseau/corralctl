/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# Paging: `paginate` in `internal/mcp/paging.go`

An agent reads a long list a page at a time. A gap between pages would be a
repository it never hears of.
-/

namespace Corralctl.Paging

def defaultPageSize : Nat := 50
def maxPageSize : Nat := 200

/-- The page size used for the limit an agent asked for. -/
def pageSize (limit : Int) : Nat :=
  if limit ≤ 0 then defaultPageSize else min limit.toNat maxPageSize

/-- `paginate`: the page, and the offset of the next one, or 0 at the end. -/
def paginate {α : Type} (xs : List α) (limit offset : Int) : List α × Nat :=
  let o := offset.toNat
  if o ≥ xs.length then ([], 0)
  else
    let stop := min (o + pageSize limit) xs.length
    ((xs.drop o).take (stop - o), if stop < xs.length then stop else 0)

theorem pageSize_pos (limit : Int) : 0 < pageSize limit := by
  unfold pageSize defaultPageSize maxPageSize; split <;> omega

/-- **No page is larger than the limit.** -/
theorem page_is_bounded {α : Type} (xs : List α) (limit offset : Int) :
    (paginate xs limit offset).1.length ≤ maxPageSize := by
  have : pageSize limit ≤ maxPageSize := by
    unfold pageSize defaultPageSize maxPageSize; split <;> omega
  unfold paginate; simp only; split <;> simp; omega

/-- **Paging always ends**: the next offset is past this one. -/
theorem next_makes_progress {α : Type} (xs : List α) (limit offset : Int)
    (h : (paginate xs limit offset).2 ≠ 0) : offset < (paginate xs limit offset).2 := by
  have := pageSize_pos limit
  revert h; unfold paginate; simp only; repeat' split
  all_goals first | (intro h; exact absurd rfl h) | (intro _; omega)

/-- **Nothing is lost or repeated between pages.** A page followed by
everything from its next offset is everything from this offset. -/
theorem pages_join_up {α : Type} (xs : List α) (limit offset : Int) :
    (paginate xs limit offset).1 ++
      (if (paginate xs limit offset).2 = 0 then [] else xs.drop (paginate xs limit offset).2)
      = xs.drop offset.toNat := by
  have hp := pageSize_pos limit
  unfold paginate; simp only
  split
  · rename_i h; simp [List.drop_eq_nil_of_le h]
  · rename_i h
    split
    · rename_i h2
      have hs : min (offset.toNat + pageSize limit) xs.length = offset.toNat + pageSize limit := by omega
      have h0 : offset.toNat + pageSize limit ≠ 0 := by omega
      simp only [hs, h0, ite_false, Nat.add_sub_cancel_left]
      rw [← List.drop_drop]; exact List.take_append_drop _ _
    · rename_i h2
      simp only [ite_true, List.append_nil]
      exact List.take_of_length_le (by simp; omega)

end Corralctl.Paging
