/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/
import Corralctl.Config
import Corralctl.Paths

/-!
# What an agent may read and clone

`blockedRepoFile` (`internal/mcp/resources.go`), `fileAllowed` and
`validateCloneURL` (`internal/mcp/filepolicy.go`). The tables of names are
parameters, so the theorems hold whatever is added to them; the vectors use
the tables Go has.
-/

namespace Corralctl.Policy

open Corralctl.Paths (hasPrefix)

structure Tables where
  /-- `.git` and `credentialDirs` -/
  dirs : List String
  /-- `blockedRepoFileNames` and `deniedAllowedExtNames` -/
  names : List String
  /-- `blockedRepoFileSuffixes` -/
  suffixes : List String
  /-- `allowedFileNames` -/
  allowedNames : List String
  /-- `allowedFileExts` -/
  allowedExts : List String

def hasSuffix (s p : String) : Bool := p.toList.isSuffixOf s.toList

/-- `filepath.Ext`: from the last dot on, or empty. -/
def ext (base : String) : String :=
  if '.' ∈ base.toList then
    String.ofList ('.' :: (base.toList.reverse.takeWhile (· ≠ '.')).reverse)
  else ""

/-- `blockedRepoFile`, on a path below the clone. -/
def blocked (t : Tables) (path : List String) : Bool :=
  let segs := (Paths.clean ("" :: path)).2.map String.toLower
  let base := segs.getLast?.getD ""
  segs.isEmpty || segs.any t.dirs.contains || t.names.contains base ||
    hasPrefix base ".env." || t.suffixes.any (hasSuffix base)

/-- `fileAllowed`, on a file name; `extra` is from `--allow-file-ext`. -/
def allowed (t : Tables) (extra : List String) (name : String) : Bool :=
  let base := name.toLower
  let e := ext base
  base ≠ "" && base ≠ "." &&
    (t.allowedNames.contains base || (e ≠ base && (t.allowedExts.contains e || extra.contains e)))

/-- A file is served when nothing blocks it and its name is allowed. -/
def served (t : Tables) (extra : List String) (path : List String) : Bool :=
  !blocked t path && allowed t extra ((Paths.clean ("" :: path)).2.getLast?.getD "")

/-- **Nothing inside a blocked directory is served**, in any letter case, and
`--allow-file-ext` does not change that. -/
theorem blocked_dir_is_never_served (t : Tables) (extra path : List String) (seg : String)
    (hs : seg ∈ (Paths.clean ("" :: path)).2) (hd : seg.toLower ∈ t.dirs) :
    served t extra path = false := by
  have : ((Paths.clean ("" :: path)).2.map String.toLower).any t.dirs.contains = true := by
    simp only [List.any_eq_true, List.contains_iff_mem]
    exact ⟨_, List.mem_map_of_mem hs, hd⟩
  simp [served, blocked, this]

/-- **A credential file is never served**, whatever its extension. -/
theorem credential_name_is_never_served (t : Tables) (extra path : List String)
    (h : (((Paths.clean ("" :: path)).2.map String.toLower).getLast?.getD "") ∈ t.names) :
    served t extra path = false := by
  have hc := List.contains_iff_mem.mpr h
  simp only [served, blocked, hc, Bool.or_true, Bool.true_or, Bool.not_true, Bool.false_and]

/-- **Only what is allowed is served**: by its name, or by an extension that
is in the table or that the user added. -/
theorem served_is_allowlisted (t : Tables) (extra path : List String)
    (h : served t extra path = true) :
    let base := ((Paths.clean ("" :: path)).2.getLast?.getD "").toLower
    base ∈ t.allowedNames ∨ ext base ∈ t.allowedExts ∨ ext base ∈ extra := by
  simp only [served, allowed, Bool.and_eq_true, Bool.or_eq_true, List.contains_iff_mem] at h
  rcases h.2.2 with h | h
  · exact .inl h
  · exact .inr h.2

/-! ## Clone URLs -/

open Corralctl.Config (trim)

/-- The text before and after the first `pat`. -/
def cut (pat : List Char) : List Char → Option (List Char × List Char)
  | [] => if pat = [] then some ([], []) else none
  | c :: cs =>
    if pat.isPrefixOf (c :: cs) then some ([], (c :: cs).drop pat.length)
    else (cut pat cs).map fun r => (c :: r.1, r.2)

def isLetter (c : Char) : Bool := ('a' ≤ c && c ≤ 'z') || ('A' ≤ c && c ≤ 'Z')
def isTail (c : Char) : Bool := ('0' ≤ c && c ≤ '9') || c = '+' || c = '.' || c = '-'

/-- `isTransportToken`. -/
def isTransport : List Char → Bool
  | [] => false
  | c :: cs => isLetter c && cs.all fun d => isLetter d || isTail d

def schemes : List (List Char) := ["https".toList, "ssh".toList, "git".toList]

/-- The `user@host:path` form: an "@" that is not first, and a ":" after it. -/
def isScp (t : List Char) : Bool :=
  t.head? ≠ some '@' && (t.dropWhile (· ≠ '@')).contains ':'

/-- `validateCloneURL`, true when git may be given the URL. -/
def cloneAllowed (raw : List Char) : Bool :=
  let t := trim raw
  t ≠ [] && t.head? ≠ some '-' &&
    !((cut "::".toList t).any fun r => isTransport r.1) &&
    (match cut "://".toList t with
     | some (scheme, _) => schemes.contains (scheme.map Char.toLower)
     | none => isScp t)

/-- **No URL runs a command.** `ext::sh -c …` and every other
`transport::address` form is refused, and so is anything git could read as an
option. -/
theorem clone_url_runs_nothing (raw : List Char) (h : cloneAllowed raw = true) :
    (trim raw).head? ≠ some '-' ∧
      ∀ helper rest, cut "::".toList (trim raw) = some (helper, rest) → isTransport helper = false := by
  simp only [cloneAllowed, Bool.and_eq_true, decide_eq_true_eq, Bool.not_eq_true'] at h
  refine ⟨h.1.1.2, fun a b hc => ?_⟩
  have := h.1.2
  rw [hc] at this
  simpa using this

/-- **A scheme that is written is one of the three allowed**: not `file://`,
nor `http://`. -/
theorem clone_scheme_is_allowed (raw scheme rest : List Char) (h : cloneAllowed raw = true)
    (hs : cut "://".toList (trim raw) = some (scheme, rest)) :
    scheme.map Char.toLower ∈ schemes := by
  simp only [cloneAllowed, hs, Bool.and_eq_true, List.contains_iff_mem] at h
  exact h.2

end Corralctl.Policy
