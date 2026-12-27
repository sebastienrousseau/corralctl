/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# Dependency updates: `internal/deps`

`Classify` (`jump.go`), `Decide` (`tier.go`), `NextVersion` (`fold.go`) and
`MergeReady` (`settle.go`). The fast tier is folded into a release without a
person reading the change, so the theorems say what can reach it.
-/

namespace Corralctl.Updates

abbrev Version := Nat × Nat × Nat

inductive Jump where
  | patch | minor | major | digest | unknown
  deriving DecidableEq, Repr

/-- `compare`, on two versions that `numbers` could read. -/
def compare (a b : Version) : Jump :=
  if b.1 ≠ a.1 then (if b.1 > a.1 then .major else .unknown)
  else if b.2.1 ≠ a.2.1 then
    if b.2.1 > a.2.1 then (if a.1 = 0 then .major else .minor) else .unknown
  else if b.2.2 > a.2.2 then .patch
  else .unknown

/-- `Classify`: what `numbers` read from each side, and whether both look like
commits. -/
def classify (a b : Option Version) (bothDigests : Bool) : Jump :=
  match a, b with
  | some a, some b => compare a b
  | _, _ => if bothDigests then .digest else .unknown

/-- **A version that moves its major component is called major**, even when
both sides are also valid hexadecimal, as dates are. -/
theorem major_is_major (a b : Version) (digests : Bool) (h : a.1 < b.1) :
    classify (some a) (some b) digests = .major := by
  have : b.1 ≠ a.1 := by omega
  simp [classify, compare, this, h]

/-- A version that does not move forward is never patch, minor or major. -/
theorem backwards_is_unknown (a b : Version) (digests : Bool)
    (h : b.1 < a.1 ∨ (b.1 = a.1 ∧ (b.2.1 < a.2.1 ∨ (b.2.1 = a.2.1 ∧ b.2.2 ≤ a.2.2)))) :
    classify (some a) (some b) digests = .unknown := by
  simp only [classify, compare]
  repeat' split
  all_goals first | rfl | omega

inductive CI where
  | success | failure | pending | absent
  deriving DecidableEq, Repr

/-- What the group's name says is in it. -/
structure Group where
  minor : Bool
  patch : Bool
  major : Bool
  deriving DecidableEq, Repr

inductive Known where
  | nothing | badWithoutFix | badWithFix
  deriving DecidableEq, Repr

/-- What `Decide` looks at. -/
structure Update where
  titleRead : Bool
  known : Known
  group : Option Group
  jump : Jump
  actions : Bool
  ci : CI
  conflicts : Bool

inductive Tier where
  | fast | remediate | quarantine | close
  deriving DecidableEq, Repr

/-- `Decision.lowRisk`. -/
def lowRisk (u : Update) : Bool :=
  match u.group with
  | none => u.jump = .patch || u.jump = .minor || u.jump = .digest
  | some g => u.actions || (!g.major && (g.minor || g.patch))

/-- `Decide`. -/
def decide_ (u : Update) : Tier :=
  if !u.titleRead then .remediate
  else match u.known with
    | .badWithoutFix => .close
    | .badWithFix => .remediate
    | .nothing =>
      if u.group = none && u.jump = .major then .quarantine
      else if u.ci ≠ .success then .remediate
      else if !lowRisk u then .remediate
      else if u.conflicts then .remediate
      else .fast

/-- **The fast tier is earned**: the title was understood, no override names
the version, the checks passed, nothing conflicts and the update is low
risk. -/
theorem fast_is_earned (u : Update) (h : decide_ u = .fast) :
    u.titleRead = true ∧ u.known = .nothing ∧ u.ci = .success ∧ u.conflicts = false ∧
      lowRisk u = true := by
  unfold decide_ at h
  split at h
  · contradiction
  · split at h
    · contradiction
    · contradiction
    · repeat' split at h
      all_goals simp_all

/-- **A major move is never fast**, for one dependency. -/
theorem major_is_never_fast (u : Update) (a b : Version) (digests : Bool) (hg : u.group = none)
    (hj : u.jump = classify (some a) (some b) digests) (h : a.1 < b.1) : decide_ u ≠ .fast := by
  intro hf
  have := (fast_is_earned u hf).2.2.2.2
  rw [major_is_major a b digests h] at hj
  simp [lowRisk, hg, hj] at this

/-- **A group that says it holds majors is never fast**, unless its updates
are actions, which are pinned by commit. -/
theorem major_group_is_never_fast (u : Update) (g : Group) (hg : u.group = some g)
    (hm : g.major = true) (ha : u.actions = false) : decide_ u ≠ .fast := by
  intro hf
  have := (fast_is_earned u hf).2.2.2.2
  simp [lowRisk, hg, hm, ha] at this

/-- `NextVersion`: one patch on, where a component that reaches 1000 rolls
over. -/
def next (v : Version) : Version :=
  if v.2.2 + 1 = 1000 then
    if v.2.1 + 1 = 1000 then (v.1 + 1, 0, 0) else (v.1, v.2.1 + 1, 0)
  else (v.1, v.2.1, v.2.2 + 1)

/-- The order of versions. -/
def Older (a b : Version) : Prop :=
  a.1 < b.1 ∨ (a.1 = b.1 ∧ (a.2.1 < b.2.1 ∨ (a.2.1 = b.2.1 ∧ a.2.2 < b.2.2)))

/-- **Every release is newer than the one before it.** -/
theorem next_is_newer (v : Version) : Older v (next v) := by
  unfold next Older; repeat' split
  all_goals simp

/-- Minor and patch stay below 1000. -/
theorem next_stays_in_range (v : Version) (h1 : v.2.1 < 1000) (h2 : v.2.2 < 1000) :
    (next v).2.1 < 1000 ∧ (next v).2.2 < 1000 := by
  unfold next; repeat' split
  all_goals simp
  all_goals omega

inductive Commit where
  | release | dependabot | fold | branchUpdate | other
  deriving DecidableEq, Repr

/-- `MergeReady`. -/
def mergeReady (cs : List Commit) : Bool := !cs.contains .other && cs.contains .release

/-- **One commit nobody accounts for stops the merge.** -/
theorem unknown_commit_stops_merge (cs : List Commit) (h : .other ∈ cs) : mergeReady cs = false := by
  simp [mergeReady, h]

theorem merge_needs_release (cs : List Commit) (h : mergeReady cs = true) : .release ∈ cs := by
  simp [mergeReady] at h; exact h.2

end Corralctl.Updates
