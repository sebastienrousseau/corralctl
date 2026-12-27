/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# Names handed to git

A repository, remote or branch name that begins with a dash is an option to
git, and one with a separator leaves its directory. `ValidateRepoName`,
`validateSCPPushURL` (`internal/forge`), `validateRemoteName`,
`validatePushBranch`, `isObjectID` (`internal/git`), `cleanBranch` and
`isValidHex` (`internal/mcp`).
-/

namespace Corralctl.Names

abbrev Text := List Char

def dashed (s : Text) : Bool := s.head? = some '-'

/-- `ValidateRepoName`, on a name without characters beyond ASCII, where a
character is a byte. -/
def repoOk (s : Text) : Bool :=
  s ≠ [] && s ≠ ['.'] && s ≠ ['.', '.'] && s.length ≤ 100 && !dashed s &&
    !s.any fun c => c ∈ ['/', '\\', ' ', '\t', '\r', '\n', '\x00']

/-- The ASCII characters `unicode.IsSpace` or `unicode.IsControl` name. -/
def blank (c : Char) : Bool := c.toNat ≤ 32 || c.toNat = 127

/-- `validateRemoteName`. -/
def remoteOk (s : Text) : Bool :=
  s ≠ [] && !dashed s && !s.any fun c => c ∈ ['.', '/', '\\'] || blank c

/-- `validatePushBranch`. -/
def pushBranchOk (s : Text) : Bool := s ≠ [] && !dashed s

def dotdot : Text → Bool
  | '.' :: '.' :: _ => true
  | _ :: s => dotdot s
  | [] => false

/-- `cleanBranch`, on a name without outer spaces. -/
def branchOk (s : Text) : Bool := s ≠ [] && !dashed s && !dotdot s

/-- **No accepted name is read by git as an option.** -/
theorem never_an_option (s : Text)
    (h : repoOk s = true ∨ remoteOk s = true ∨ pushBranchOk s = true ∨ branchOk s = true) :
    s.head? ≠ some '-' ∧ s ≠ [] := by
  rcases h with h | h | h | h <;>
    simp_all [repoOk, remoteOk, pushBranchOk, branchOk, dashed]

/-- **A repository is one directory below its owner**: its name holds no
separator, and is neither of the names that mean another directory. -/
theorem repo_is_one_directory {s : Text} (h : repoOk s = true) :
    '/' ∉ s ∧ '\\' ∉ s ∧ s ≠ ['.'] ∧ s ≠ ['.', '.'] := by
  simp only [repoOk, Bool.and_eq_true, decide_eq_true_eq, Bool.not_eq_true', List.any_eq_false] at h
  obtain ⟨⟨⟨⟨⟨_, h1⟩, h2⟩, _⟩, _⟩, h3⟩ := h
  exact ⟨fun m => h3 _ m (by decide), fun m => h3 _ m (by decide), h1, h2⟩

/-- **A remote name cannot address another section of the git config**, whose
keys are split at dots and lines. -/
theorem remote_stays_in_its_section {s : Text} (h : remoteOk s = true) : '.' ∉ s ∧ '\n' ∉ s := by
  simp only [remoteOk, Bool.and_eq_true, Bool.not_eq_true', List.any_eq_false] at h
  exact ⟨fun m => h.2 _ m (by decide), fun m => h.2 _ m (by decide)⟩

theorem dotdot_append (a b : Text) : dotdot (a ++ '.' :: '.' :: b) = true := by
  induction a with
  | nil => rfl
  | cons c a ih =>
    show dotdot (c :: (a ++ '.' :: '.' :: b)) = true
    unfold dotdot; split
    · rfl
    · next heq => cases heq; exact ih
    · contradiction

/-- **A branch names no parent directory**, so its worktree stays under the
clone that owns it. -/
theorem branch_has_no_parent {s : Text} (h : branchOk s = true) (a b : Text) :
    s ≠ a ++ '.' :: '.' :: b := by
  intro e; subst e; simp [branchOk, dotdot_append] at h

/-! ## Object ids and trace ids -/

/-- `isHex`, `isHexChar`. -/
def hexDigit (c : Char) : Bool :=
  ('0' ≤ c && c ≤ '9') || ('a' ≤ c && c ≤ 'f') || ('A' ≤ c && c ≤ 'F')

/-- `isObjectID`: SHA-1 or SHA-256. -/
def objectID (s : Text) : Bool := (s.length = 40 || s.length = 64) && s.all hexDigit

/-- `isValidHex`. -/
def hexOf (s : Text) (n : Nat) : Bool := s.length = n && s.all hexDigit

/-- **An object id holds only hex digits**: no option, path, or expression git
would resolve to something else. -/
theorem object_id_is_plain {s : Text} (h : objectID s = true) :
    s ≠ [] ∧ '-' ∉ s ∧ '/' ∉ s ∧ '^' ∉ s ∧ '~' ∉ s ∧ ':' ∉ s := by
  simp only [objectID, Bool.and_eq_true, Bool.or_eq_true, decide_eq_true_eq, List.all_eq_true] at h
  refine ⟨by rintro rfl; simp at h, ?_, ?_, ?_, ?_, ?_⟩ <;>
    exact fun m => absurd (h.2 _ m) (by decide)

/-! ## `user@host:path` push addresses -/

/-- `validateSCPPushURL`: a user, a host after it, and a relative path. -/
def scpOk (s : Text) : Bool :=
  let at_ := s.idxOf '@'
  let colon := s.idxOf ':'
  '@' ∈ s && ':' ∈ s && 0 < at_ && at_ + 1 < colon && colon + 1 ≠ s.length &&
    s[colon + 1]? ≠ some '/'

/-- **An accepted address has a user, a host and a path, none of them empty.** -/
theorem scp_parts {s : Text} (h : scpOk s = true) :
    0 < s.idxOf '@' ∧ s.idxOf '@' + 1 < s.idxOf ':' ∧ s.idxOf ':' + 1 < s.length := by
  simp only [scpOk, Bool.and_eq_true, decide_eq_true_eq] at h
  obtain ⟨⟨⟨⟨⟨_, hc⟩, h1⟩, h2⟩, h3⟩, _⟩ := h
  have := List.idxOf_lt_length_of_mem hc
  exact ⟨h1, h2, by omega⟩

end Corralctl.Names
