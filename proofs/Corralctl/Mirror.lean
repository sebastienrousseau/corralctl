/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# Mirroring: visibility, parity and the circuit breaker

`internal/mirror`: `privateFromPath` and `visibility` (`walk.go`),
`wrongVisibility` (`mirror.go`), `compareRefs` (`parity.go`) and `breaker`
(`breaker.go`).
-/

namespace Corralctl.Mirror

/-- `privateFromPath`, on the directories above the clone. -/
def privateFromPath (dirs : List String) : Bool :=
  let low := dirs.map String.toLower
  low.contains "private" || !low.contains "public"

/-- `visibility`: `recorded` is what the forge last said, if it is known. -/
def isPrivate (recorded : Option Bool) (dirs : List String) : Bool :=
  match recorded with
  | none => true
  | some r => r || privateFromPath dirs

/-- **Nothing is published on one witness.** A repository is public on the
destination only when the forge recorded it as public, a directory above it
says public and none says private. -/
theorem public_needs_two_witnesses (recorded : Option Bool) (dirs : List String) :
    isPrivate recorded dirs = false ↔
      recorded = some false ∧ "public" ∈ dirs.map String.toLower ∧
        "private" ∉ dirs.map String.toLower := by
  cases recorded with
  | none => simp [isPrivate]
  | some r => cases r <;> simp [isPrivate, privateFromPath, and_comm]

/-- `wrongVisibility` allows a push only where the two agree. -/
def mayPush (localPrivate remotePrivate : Bool) : Bool := remotePrivate == localPrivate

/-- **A private clone never goes into a public repository.** -/
theorem private_never_into_public : mayPush true false = false := rfl

/-! ## Parity -/

abbrev Refs := List (String × String)

/-- `diffAgainst`: the refs `b` lacks, and those it has elsewhere. -/
def diffAgainst (a b : Refs) : List String × List String :=
  ((a.filter fun r => (b.lookup r.1).isNone).map (·.1),
   (a.filter fun r => (b.lookup r.1).any (· != r.2)).map (·.1))

/-- `compareRefs(local, remote).empty()`. -/
def atParity (l r : Refs) : Bool :=
  (diffAgainst l r).1.isEmpty && (diffAgainst l r).2.isEmpty && (diffAgainst r l).1.isEmpty

theorem lookup_mem {m : Refs} {k v : String} (h : m.lookup k = some v) : (k, v) ∈ m := by
  induction m with
  | nil => simp at h
  | cons p ps ih =>
    obtain ⟨a, b⟩ := p
    rw [List.lookup_cons] at h
    split at h
    · rename_i hk; simp_all
    · exact List.mem_cons_of_mem _ (ih h)

/-- **Verified means identical.** When `sync --verify` finds no difference the
two sides hold the same refs at the same objects: none missing, none at
another object, none extra. -/
theorem parity_is_equality (l r : Refs) (h : atParity l r = true) :
    ∀ ref, l.lookup ref = r.lookup ref := by
  simp only [atParity, diffAgainst, Bool.and_eq_true, List.isEmpty_iff, List.map_eq_nil_iff,
    List.filter_eq_nil_iff] at h
  obtain ⟨⟨h1, h2⟩, h3⟩ := h
  intro ref
  cases hl : l.lookup ref with
  | none =>
    cases hr : r.lookup ref with
    | none => rfl
    | some v => have := h3 _ (lookup_mem hr); simp [hl] at this
  | some v =>
    have hm := lookup_mem hl
    have a := h1 _ hm
    have b := h2 _ hm
    cases hr : r.lookup ref with
    | none => simp [hr] at a
    | some w => simp [hr] at b; simp [b]

/-! ## The circuit breaker -/

/-- What one push told the breaker. -/
inductive Event where
  /-- the repository was mirrored -/
  | mirrored
  /-- the connection failed -/
  | unreachable
  /-- anything else: a refusal or an error about this repository -/
  | other
  deriving DecidableEq, Repr

structure Breaker where
  run : Nat := 0
  tripped : Bool := false
  deriving DecidableEq, Repr

def threshold : Nat := 5

/-- `breaker.record`. -/
def Breaker.record (b : Breaker) : Event → Breaker
  | .mirrored => { b with run := 0 }
  | .other => b
  | .unreachable =>
    if b.tripped then b
    else if b.run + 1 < threshold then { b with run := b.run + 1 }
    else ⟨b.run + 1, true⟩

def runAll (es : List Event) : Breaker := es.foldl Breaker.record {}

/-- An open breaker stays open. -/
theorem stays_open (es : List Event) (b : Breaker) (h : b.tripped = true) :
    (es.foldl Breaker.record b).tripped = true := by
  induction es generalizing b with
  | nil => exact h
  | cons e es ih => apply ih; cases e <;> simp [Breaker.record, h]

/-- **It never trips early**: not before five connection failures. -/
theorem needs_five_failures (es : List Event) (h : es.count .unreachable < threshold) :
    (runAll es).tripped = false := by
  have key : ∀ (es : List Event) (b : Breaker), b.tripped = false →
      b.run + es.count .unreachable < threshold →
      (es.foldl Breaker.record b).tripped = false := by
    intro es
    induction es with
    | nil => intro b hb _; exact hb
    | cons e es ih =>
      intro b hb hlt
      cases e with
      | mirrored =>
        refine ih _ (by simpa [Breaker.record] using hb) ?_
        simp [Breaker.record] at hlt ⊢; omega
      | other =>
        refine ih _ (by simpa [Breaker.record] using hb) ?_
        simpa [Breaker.record] using hlt
      | unreachable =>
        simp only [List.count_cons_self] at hlt
        have hr : b.run + 1 < threshold := by omega
        refine ih _ (by simp [Breaker.record, hb, hr]) ?_
        simp only [Breaker.record, hb, hr]
        simp; omega
  exact key es {} rfl (by simpa using h)

/-- **It does trip**: five connection failures in a row open it. -/
theorem five_in_a_row_trip (b : Breaker) :
    ((List.replicate threshold Event.unreachable).foldl Breaker.record b).tripped = true := by
  obtain ⟨run, t⟩ := b
  cases t with
  | true => exact stays_open _ _ rfl
  | false =>
    match run with
    | 0 | 1 | 2 | 3 => rfl
    | n + 4 =>
      show ((List.replicate 4 Event.unreachable).foldl Breaker.record
        (Breaker.record ⟨n + 4, false⟩ .unreachable)).tripped = true
      apply stays_open
      have : ¬ n + 4 + 1 < 5 := by omega
      simp [Breaker.record, threshold, this]

end Corralctl.Mirror
