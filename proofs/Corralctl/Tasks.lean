/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# MCP tasks: `internal/mcp/tasks.go`

A long call becomes a task the client polls. What it is told at the end has to
be what happened: "cancelled" for a clone that is on disk would be a lie.
-/

namespace Corralctl.Tasks

inductive Status where
  | working | completed | failed | cancelled
  deriving DecidableEq, Repr

/-- `taskOutcome`. -/
def outcome (cancelled protocolError toolError : Bool) : Status :=
  if cancelled && (protocolError || toolError) then .cancelled
  else if protocolError then .failed
  else .completed

/-- `taskExpired`, with times as numbers. -/
def expired (retention : Int) (s : Status) (sinceUpdate : Int) : Bool :=
  s ≠ .working && retention ≤ sinceUpdate

/-- `declaresTasks`: revisions compare as text. -/
def declares (since revision : String) (named : Bool) : Bool := !(revision < since) && named

/-- **Work that succeeded is reported as completed**, whether or not somebody
asked for it to stop. -/
theorem success_is_completed (c : Bool) : outcome c false false = .completed := by
  cases c <;> rfl

/-- **Nothing is called cancelled unless somebody cancelled it**, and it did
not finish. -/
theorem cancelled_was_asked {c p t : Bool} (h : outcome c p t = .cancelled) :
    c = true ∧ (p || t) = true := by
  revert h; cases c <;> cases p <;> cases t <;> decide

/-- A tool that refused has answered: that is never a failed task. -/
theorem refusal_is_not_failure (c t : Bool) : outcome c false t ≠ .failed := by
  cases c <;> cases t <;> decide

/-- Every task ends. -/
theorem outcome_ends (c p t : Bool) : outcome c p t ≠ .working := by
  cases c <;> cases p <;> cases t <;> decide

/-- A task and whether it was asked to stop. -/
structure Task where
  status : Status
  asked : Bool

inductive Event where
  | cancel
  | finish (protocolError toolError : Bool)

/-- `cancel` and `finish`. The work of a task finishes once, so a second
`finish` has nothing to act on. -/
def step (t : Task) : Event → Task
  | .cancel => if t.status = .working then { t with asked := true } else t
  | .finish p e => if t.status = .working then { t with status := outcome t.asked p e } else t

/-- **An ended task stays as it ended**, whatever is asked of it. -/
theorem ended_is_final (t : Task) (h : t.status ≠ .working) (es : List Event) :
    es.foldl step t = t := by
  induction es with
  | nil => rfl
  | cons e es ih => cases e <;> simp [step, h, ih]

/-- **A running task is never forgotten**, however long it takes. -/
theorem running_is_kept (r d : Int) : expired r .working d = false := by simp [expired]

/-- An ended one is kept for all of its retention. -/
theorem kept_until_retention (r : Int) (s : Status) (d : Int) (h : d < r) : expired r s d = false := by
  simp [expired]; intro; omega

/-- **A client that did not name the extension never gets a task.** -/
theorem undeclared_gets_none (since r : String) : declares since r false = false := by simp [declares]

end Corralctl.Tasks
