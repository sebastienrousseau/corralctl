/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# Text from a repository: `Untrusted` in `internal/sanitize/sanitize.go`

Names, branches and messages are chosen by whoever owns the repository. What
reaches a terminal or a model must not carry escape sequences or characters
that reorder or hide text.
-/

namespace Corralctl.Sanitize

/-- The format characters of Unicode 15, `unicode.Cf`. -/
def formatRanges : List (Nat × Nat) :=
  [(0xAD, 0xAD), (0x600, 0x605), (0x61C, 0x61C), (0x6DD, 0x6DD), (0x70F, 0x70F), (0x890,
   0x891), (0x8E2, 0x8E2), (0x180E, 0x180E), (0x200B, 0x200F), (0x202A, 0x202E), (0x2060,
   0x2064), (0x2066, 0x206F), (0xFEFF, 0xFEFF), (0xFFF9, 0xFFFB), (0x110BD, 0x110BD),
   (0x110CD, 0x110CD), (0x13430, 0x1343F), (0x1BCA0, 0x1BCA3), (0x1D173, 0x1D17A), (0xE0001,
   0xE0001), (0xE0020, 0xE007F)]

def inRanges (rs : List (Nat × Nat)) (n : Nat) : Bool := rs.any fun r => r.1 ≤ n && n ≤ r.2

/-- `drop`: control characters, bidirectional controls, zero-width and format
characters. U+FFFD, which stands for invalid input, goes too. -/
def drop (c : Char) : Bool :=
  let n := c.toNat
  n < 0x20 || (0x7F ≤ n && n ≤ 0x9F) || (0x202A ≤ n && n ≤ 0x202E) || (0x2066 ≤ n && n ≤ 0x2069)
    || (0x200B ≤ n && n ≤ 0x200F) || n = 0xFEFF || n = 0xFFFD || inRanges formatRanges n

/-- `Untrusted` before the truncation marker: the text kept, and whether it
was cut. -/
def keep : Nat → List Char → List Char × Bool
  | _, [] => ([], false)
  | 0, _ :: _ => ([], true)
  | n + 1, c :: cs =>
    if drop c then keep (n + 1) cs
    else let r := keep n cs; (c :: r.1, r.2)

def marker : List Char := "…[truncated]".toList

/-- `Untrusted` with a limit above 0. -/
def untrusted (limit : Nat) (t : List Char) : List Char :=
  let r := keep limit t
  if r.2 then r.1 ++ marker else r.1

theorem keep_is_clean (t : List Char) : ∀ n, ∀ c ∈ (keep n t).1, drop c = false := by
  induction t with
  | nil => intro n; simp [keep]
  | cons a as ih =>
    intro n c hc
    match n with
    | 0 => simp [keep] at hc
    | n + 1 =>
      simp only [keep] at hc
      split at hc
      · exact ih _ c hc
      · rename_i h
        rcases List.mem_cons.mp hc with rfl | hc
        · simpa using h
        · exact ih _ c hc

theorem marker_is_clean : ∀ c ∈ marker, drop c = false := by decide

/-- **No control or invisible character gets through.** -/
theorem output_is_clean (limit : Nat) (t : List Char) :
    ∀ c ∈ untrusted limit t, drop c = false := by
  intro c hc
  simp only [untrusted] at hc
  split at hc
  · rcases List.mem_append.mp hc with h | h
    · exact keep_is_clean t limit c h
    · exact marker_is_clean c h
  · exact keep_is_clean t limit c hc

/-- No terminal escape sequence can start: there is no ESC to start it. -/
theorem no_escape_character (limit : Nat) (t : List Char) : '\x1b' ∉ untrusted limit t := by
  intro h
  have := output_is_clean limit t _ h
  revert this; decide

theorem keep_length (t : List Char) : ∀ n, (keep n t).1.length ≤ n := by
  induction t with
  | nil => intro n; simp [keep]
  | cons a as ih =>
    intro n
    match n with
    | 0 => simp [keep]
    | n + 1 =>
      simp only [keep]
      split
      · exact ih _
      · simpa using ih n

/-- **The output is no longer than the limit and the marker.** -/
theorem output_is_bounded (limit : Nat) (t : List Char) :
    (untrusted limit t).length ≤ limit + marker.length := by
  have := keep_length t limit
  simp only [untrusted]; split <;> simp <;> omega

/-- Clean text that fits is unchanged. -/
theorem clean_text_is_unchanged (limit : Nat) (t : List Char) (hl : t.length ≤ limit)
    (hc : ∀ c ∈ t, drop c = false) : untrusted limit t = t := by
  have key : ∀ (t : List Char) (n : Nat), t.length ≤ n → (∀ c ∈ t, drop c = false) →
      keep n t = (t, false) := by
    intro t
    induction t with
    | nil => intro n _ _; simp [keep]
    | cons a as ih =>
      intro n hl hc
      match n with
      | 0 => simp at hl
      | n + 1 =>
        have ha := hc a (by simp)
        simp [keep, ha, ih n (by simpa using hl) (fun c h => hc c (by simp [h]))]
  simp [untrusted, key t limit hl hc]

end Corralctl.Sanitize
