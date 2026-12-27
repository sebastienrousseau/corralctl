/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# Whose repository, and whose request

`CanonicalRemote` (`internal/git/git.go`) decides whether two clones are the
same repository, and so gates sync, migration and deletion. `hostMatches`
(`internal/mcp/transports.go`) decides whether a request to the HTTP server
names a host it was told to accept.
-/

namespace Corralctl.Identity

def lower (s : List Char) : List Char := s.map Char.toLower

/-- What a remote URL names, apart from how it is spelled. -/
structure Remote where
  host : List Char
  path : List Char

/-- `CanonicalRemote`, on what the URL names. -/
def canonical (r : Remote) : List Char := lower r.host ++ '/' :: lower r.path

/-- A way to write a remote. -/
structure Spelling where
  before : String
  /-- between host and path: a colon, or an optional port and a slash -/
  between : String
  after : String

def write (s : Spelling) (r : Remote) : List Char :=
  s.before.toList ++ r.host ++ s.between.toList ++ r.path ++ s.after.toList

theorem split_at_slash (a b x y : List Char) (ha : '/' ∉ a) (hb : '/' ∉ b)
    (h : a ++ '/' :: x = b ++ '/' :: y) : a = b ∧ x = y := by
  induction a generalizing b with
  | nil =>
    cases b with
    | nil => simpa using h
    | cons c cs => simp at h hb; exact absurd h.1 hb.1
  | cons c cs ih =>
    cases b with
    | nil => simp at h ha; exact absurd h.1.symm ha.1
    | cons d ds =>
      simp only [List.cons_append, List.cons.injEq] at h
      simp only [List.mem_cons, not_or] at ha hb
      have := ih ds ha.2 hb.2 h.2
      exact ⟨by rw [h.1, this.1], this.2⟩

/-- **One identity, one repository.** Two remotes with the same identity have
the same host and the same path, letter case aside: no path can pass for a
host. -/
theorem same_identity_same_repository (a b : Remote) (ha : '/' ∉ lower a.host)
    (hb : '/' ∉ lower b.host) (h : canonical a = canonical b) :
    lower a.host = lower b.host ∧ lower a.path = lower b.path :=
  split_at_slash _ _ _ _ ha hb h

/-- `hostMatches`: the header without its port, the header, the entry of
`--allowed-origins`, and the host of the entry without and with its port when
it is a full origin. -/
def hostMatches (name header allowed : String) (origin : Option (String × String)) : Bool :=
  name.toLower = allowed.toLower || header.toLower = allowed.toLower ||
    match origin with
    | none => false
    | some (hostname, hostport) => name.toLower = hostname.toLower || header.toLower = hostport.toLower

/-- **A match names the entry's host**: a header is accepted for no reason but
being the entry, or the host the entry has. -/
theorem match_names_the_host (name header allowed : String) (origin : Option (String × String))
    (h : hostMatches name header allowed origin = true) :
    name.toLower = allowed.toLower ∨ header.toLower = allowed.toLower ∨
      ∃ o, origin = some o ∧ (name.toLower = o.1.toLower ∨ header.toLower = o.2.toLower) := by
  cases origin with
  | none => simpa [hostMatches] using h
  | some o => simpa [hostMatches, or_assoc] using h

end Corralctl.Identity
