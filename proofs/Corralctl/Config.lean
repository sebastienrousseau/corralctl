/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only
-/

/-!
# The clone-config guard: `riskyKeys` in `internal/git/trust.go`

git runs programs named in a clone's own config. corralctl reads that config
itself first and refuses the clone if it names one, so an entry that git sees
and this reader does not is a way to run a program. Every bypass fixed in
v0.0.68 was a comment, a value or a header that swallowed the entry after it;
the theorems say that none of them can.
-/

namespace Corralctl.Config

/-- `unicode.IsSpace` over the ASCII range, which is all git's parser skips. -/
def isSpace (c : Char) : Bool :=
  c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\x0b' || c == '\x0c'

/-- `strings.TrimLeftFunc(text, unicode.IsSpace)`. -/
def trimLeft (t : List Char) : List Char := t.dropWhile isSpace

/-- `strings.TrimSpace`. -/
def trim (t : List Char) : List Char := (trimLeft (trimLeft t).reverse).reverse

/-- The text after the first newline: `strings.Cut(text, "\n")`. -/
def afterLine : List Char → List Char
  | [] => []
  | c :: cs => if c = '\n' then cs else afterLine cs

/-- The state of `valueReader`. -/
structure Reader where
  quoted : Bool := false
  comment : Bool := false
  escaped : Bool := false

/-- `parseValue`: the value, and the text after the newline that ends it. -/
def readValue (s : Reader) : List Char → List Char × List Char
  | [] => ([], [])
  | c :: cs =>
    if s.escaped then
      let r := readValue { s with escaped := false } cs
      (if c = '\n' then r.1 else c :: r.1, r.2)
    else if c = '\n' then ([], cs)
    else if s.comment then readValue s cs
    else if c = '\\' then readValue { s with escaped := true } cs
    else if c = '"' then readValue { s with quoted := !s.quoted } cs
    else if !s.quoted && (c = '#' || c = ';') then readValue { s with comment := true } cs
    else let r := readValue s cs; (c :: r.1, r.2)

/-- `headerEnd`, with the split it is used for: the header and what follows
its closing bracket, or `none` when the line ends first. -/
def readHeader (quoted escaped : Bool) : List Char → Option (List Char × List Char)
  | [] => none
  | c :: cs =>
    if c = '\n' then none
    else if escaped then (readHeader quoted false cs).map fun r => (c :: r.1, r.2)
    else if c = '\\' then (readHeader quoted true cs).map fun r => (c :: r.1, r.2)
    else if c = '"' then (readHeader (!quoted) false cs).map fun r => (c :: r.1, r.2)
    else if c = ']' && !quoted then some ([], cs)
    else (readHeader quoted false cs).map fun r => (c :: r.1, r.2)

/-- The name of an entry, and the text from the `=` or newline on. -/
def readName : List Char → List Char × List Char
  | [] => ([], [])
  | c :: cs =>
    if c = '=' || c = '\n' then ([], c :: cs)
    else let r := readName cs; (c :: r.1, r.2)

def lower (t : List Char) : List Char := t.map Char.toLower

/-- What `parseHeader` makes of the text between the brackets. -/
def section_ (header : List Char) : List Char × Bool :=
  if '"' ∈ header then (lower (trim (header.takeWhile (· ≠ '"'))), true)
  else if '.' ∈ header then (lower (header.takeWhile (· ≠ '.')), true)
  else (lower (trim header), false)

theorem trimLeft_length (t : List Char) : (trimLeft t).length ≤ t.length :=
  (List.dropWhile_suffix _).length_le

theorem afterLine_length (t : List Char) : (afterLine t).length ≤ t.length := by
  induction t with
  | nil => simp [afterLine]
  | cons c cs ih => simp only [afterLine]; split <;> simp <;> omega

theorem readValue_length (t : List Char) : ∀ s, (readValue s t).2.length ≤ t.length := by
  induction t with
  | nil => intro s; simp [readValue]
  | cons c cs ih =>
    intro s
    simp only [readValue]
    repeat' split
    all_goals simp only [List.length_cons]
    all_goals first | omega | exact Nat.le_succ_of_le (ih _)

theorem readHeader_length (t : List Char) :
    ∀ q e r, readHeader q e t = some r → r.2.length < t.length + 1 := by
  induction t with
  | nil => intro q e r h; simp [readHeader] at h
  | cons c cs ih =>
    intro q e r h
    simp only [readHeader] at h
    repeat' split at h
    all_goals simp only [List.length_cons]
    all_goals first
      | contradiction
      | (simp only [Option.some.injEq] at h; subst h; simp; omega)
      | (simp only [Option.map_eq_some_iff] at h
         obtain ⟨a, ha, rfl⟩ := h
         have := ih _ _ _ ha
         simp; omega)

theorem readName_length (t : List Char) : (readName t).2.length ≤ t.length := by
  induction t with
  | nil => simp [readName]
  | cons c cs ih => simp only [readName]; split <;> simp; omega

/-- One step of the loop in `riskyKeys` on text that starts with `c`, a
character that is not white space: the new section, the entry it read, if any,
and the rest of the text. -/
def step (sec : List Char × Bool) (c : Char) (cs : List Char) :
    (List Char × Bool) × Option (List Char × List Char) × List Char :=
  if c = '#' || c = ';' then (sec, none, afterLine cs)
  else if c = '[' then
    match readHeader false false cs with
    | none => (([], false), none, afterLine cs)
    | some (header, rest) => (section_ header, none, rest)
  else if c = '=' then
    let v := readValue {} cs
    (sec, some ([], v.1), v.2)
  else
    let n := readName cs
    let name := lower (trim (c :: n.1))
    match n.2 with
    | '=' :: r => let v := readValue {} r; (sec, some (name, v.1), v.2)
    | r => (sec, some (name, []), r)

theorem step_length (sec : List Char × Bool) (c : Char) (cs : List Char) :
    (step sec c cs).2.2.length ≤ cs.length := by
  unfold step
  split
  · exact afterLine_length cs
  · split
    · split
      · exact afterLine_length cs
      · rename_i h
        have := readHeader_length cs _ _ _ h
        simp at this ⊢; omega
    · split
      · exact readValue_length cs _
      · have hn := readName_length cs
        generalize readName cs = n at hn
        obtain ⟨name, rest⟩ := n
        cases rest with
        | nil => simp
        | cons d r =>
          simp only [List.length_cons] at hn
          by_cases hd : d = '='
          · subst hd
            have := readValue_length r {}
            simp only; omega
          · simp [hd]; omega

/-- Every entry of the text with the section it is in: the entries that
`riskyKeys` passes to `classifyEntry`. Lean accepts this definition only
because each step consumes text, so `riskyKeys` always ends. -/
def entries (sec : List Char × Bool) (t : List Char) :
    List ((List Char × Bool) × List Char × List Char) :=
  match _h : trimLeft t with
  | [] => []
  | c :: cs =>
    let r := step sec c cs
    match r.2.1 with
    | some e => (r.1, e) :: entries r.1 r.2.2
    | none => entries r.1 r.2.2
termination_by t.length
decreasing_by
  all_goals
    have h1 := trimLeft_length t
    have h2 := step_length sec c cs
    simp_all; omega

/-- The rule for one key: what is displayed, and whether only a value that
starts with `!` is a command. -/
structure Rule where
  key : String
  display : String
  bang : Bool := false

/-- `classifyEntry`. -/
def classify (rules : List Rule) (sec : List Char × Bool) (name value : List Char) : Option String :=
  if sec.1 = [] then none
  else
    let key := sec.1 ++ (if sec.2 then ".*.".toList else ['.']) ++ name
    match rules.find? (·.key.toList = key) with
    | none => none
    | some r => if r.bang && (trimLeft value).head? ≠ some '!' then none else some r.display

/-- `riskyKeys`, on text whose CRLF pairs are already newlines. -/
def riskyKeys (rules : List Rule) (t : List Char) : List String :=
  let t := match t with
    | '\uFEFF' :: cs => cs
    | _ => t
  (entries ([], false) t).filterMap fun e => classify rules e.1 e.2.1 e.2.2

/-! ## What a comment, a value and a header can hide -/

theorem afterLine_append (k rest : List Char) (h : '\n' ∉ k) :
    afterLine (k ++ '\n' :: rest) = rest := by
  induction k with
  | nil => simp [afterLine]
  | cons c cs ih =>
    simp only [List.mem_cons, not_or] at h
    simp [afterLine, Ne.symm h.1, ih h.2]

/-- **A comment hides nothing.** Whatever a comment says, a trailing backslash
included, the text after its line is read as if the comment were not there. -/
theorem comment_hides_nothing (sec : List Char × Bool) (mark : Char) (k rest : List Char)
    (hm : mark = '#' ∨ mark = ';') (hk : '\n' ∉ k) :
    entries sec (mark :: k ++ '\n' :: rest) = entries sec rest := by
  have hs : trimLeft (mark :: k ++ '\n' :: rest) = mark :: (k ++ '\n' :: rest) := by
    rcases hm with rfl | rfl <;> simp [trimLeft, isSpace]
  rw [entries]
  split
  · rename_i h; rw [hs] at h; cases h
  · rename_i c cs h
    rw [hs] at h
    cases h
    have hstep : step sec mark (k ++ '\n' :: rest) = (sec, none, rest) := by
      rcases hm with rfl | rfl <;> simp [step, afterLine_append k rest hk]
    simp [hstep]

/-- A comment after a value ends with its line, backslash or not. -/
theorem trailing_comment_ends (q : Bool) (k rest : List Char) (hk : '\n' ∉ k) :
    readValue { quoted := q, comment := true } (k ++ '\n' :: rest) = ([], rest) := by
  induction k with
  | nil => simp [readValue]
  | cons c cs ih =>
    simp only [List.mem_cons, not_or] at hk
    simp [readValue, Ne.symm hk.1, ih hk.2]

/-- An escaped backslash is a character, so the newline after it still ends
the value. -/
theorem escaped_backslash_ends (q : Bool) (rest : List Char) :
    readValue { quoted := q } ('\\' :: '\\' :: '\n' :: rest) = (['\\'], rest) := by
  simp [readValue]

/-- Only a backslash carries a value past the end of its line. -/
theorem value_ends_with_its_line (v rest : List Char) (hn : '\n' ∉ v) (hb : '\\' ∉ v) :
    ∀ s : Reader, s.escaped = false → (readValue s (v ++ '\n' :: rest)).2 = rest := by
  induction v with
  | nil => intro s hs; simp [readValue, hs]
  | cons c cs ih =>
    intro s hs
    simp only [List.mem_cons, not_or] at hn hb
    simp only [List.cons_append, readValue, hs, Ne.symm hn.1, Ne.symm hb.1]
    simp only [Bool.false_eq_true, ite_false]
    repeat' split
    all_goals exact ih hn.2 hb.2 _ (by simp [hs])

/-- A second header on the line of the first is read as a header. -/
theorem second_header_is_read :
    step ([], false) '[' "a][core] sshCommand = x".toList =
      (("a".toList, false), none, "[core] sshCommand = x".toList) := by
  decide

/-- **What is read is reported.** Every entry the rules call risky is in the
result, wherever in the text it is. -/
theorem risky_entry_is_reported (rules : List Rule) (t : List Char)
    (e : (List Char × Bool) × List Char × List Char) (display : String)
    (hb : t.head? ≠ some '\uFEFF') (he : e ∈ entries ([], false) t)
    (hr : classify rules e.1 e.2.1 e.2.2 = some display) :
    display ∈ riskyKeys rules t := by
  unfold riskyKeys
  simp only [List.mem_filterMap]
  refine ⟨e, ?_, hr⟩
  split
  · simp at hb
  · exact he

/-- A byte-order mark hides nothing. -/
theorem byte_order_mark_is_skipped (rules : List Rule) (t : List Char)
    (h : t.head? ≠ some '\uFEFF') :
    riskyKeys rules ('\uFEFF' :: t) = riskyKeys rules t := by
  show (entries ([], false) t).filterMap _ = _
  unfold riskyKeys
  split
  · simp at h
  · rfl

end Corralctl.Config
