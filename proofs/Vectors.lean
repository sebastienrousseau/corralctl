/-
  SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
  SPDX-License-Identifier: GPL-3.0-only

  Writes what the proved models answer to `vectors/*.tsv`. The Go tests named
  in MODELS.tsv replay each file against the real functions, so a model and
  the code it stands for cannot drift apart unnoticed.
-/
import Corralctl

open Corralctl

/-- Every way to choose `n` things from `xs`, in order. -/
def tuples {α : Type} (xs : List α) : Nat → List (List α)
  | 0 => [[]]
  | n + 1 => (tuples xs n).flatMap fun t => xs.map (· :: t)

def upTo {α : Type} (xs : List α) (n : Nat) : List (List α) :=
  (List.range (n + 1)).flatMap (tuples xs)

def hex (n : Nat) : String :=
  let d := String.ofList (Nat.toDigits 16 n)
  "".pushn '0' (8 - d.length) ++ d

/-- A string as `strconv.Unquote` reads it. -/
def quote (s : List Char) : String :=
  "\"" ++ String.join (s.map fun c =>
    if c = '"' then "\\\"" else if c = '\\' then "\\\\"
    else if ' ' ≤ c && c ≤ '~' then c.toString else "\\U" ++ hex c.toNat) ++ "\""

def q (s : String) : String := quote s.toList
def nats (l : List Nat) : String := ",".intercalate (l.map toString)
def bools : List Bool := [false, true]

def write (name : String) (rows : List (List String)) : IO Unit := do
  IO.FS.writeFile s!"vectors/{name}.tsv" (String.join (rows.map fun r => "\t".intercalate r ++ "\n"))
  IO.println s!"{name}: {rows.length}"

/-! ## Inputs -/

def rules : List Config.Rule :=
  [⟨"core.sshcommand", "core.sshCommand", false⟩, ⟨"filter.*.clean", "filter.<name>.clean", false⟩,
   ⟨"submodule.*.update", "submodule.<name>.update", true⟩]

def configPieces : List String :=
  ["[core]", "[submodule \"a]\"]", "\n", "#", "\\", "\"", " = ", "sshCommand", "update=", "!x"]

def configs : List String :=
  (tuples configPieces 4).map (fun t => "[core]" ++ String.join t ++ "\nsshCommand=x")
    |>.filter (fun s => (s.toList.filter (· = '\\')).length + (s.toList.filter (· = '"')).length > 0)
    |>.zipIdx |>.filter (fun p => p.2 % 4 = 0) |>.map (·.1)

def tables : Policy.Tables :=
  { dirs := [".git", ".ssh", ".aws", ".gnupg", ".kube", ".gcloud", ".docker"]
    names := [".env", ".envrc", ".netrc", "_netrc", ".npmrc", ".pypirc", ".git-credentials",
      "credentials", "id_rsa", "id_dsa", "id_ecdsa", "id_ed25519", ".dockercfg", "terraform.tfstate",
      "secrets.yml", "secrets.yaml", "service-account.json", ".htpasswd", ".pgpass", ".terraformrc",
      "kubeconfig", ".dockerconfigjson", "client_secret.json", "credentials.json", "kubeconfig.yaml",
      "kubeconfig.yml", "secrets.json", ".yarnrc.yml"]
    suffixes := [".pem", ".key", ".p12", ".pfx", ".jks", ".keystore", ".kdbx", ".ppk", ".asc",
      ".gpg", ".tfvars"]
    allowedNames := [".gitignore", "makefile", "license"]
    allowedExts := [".go", ".json", ".yml", ".yaml", ".md"] }

def fileNames : List String :=
  tables.names ++ tables.suffixes.map ("a" ++ ·) ++ tables.dirs ++
    ["main.go", "MAIN.GO", ".env.local", ".ENV.production", "Id_Rsa", "a.PEM", ".gitignore",
     "Makefile", "LICENSE", "a", "a.", ".go", "a.exe", "a.b.md", "", ".", "..", "a.xyz"]

def filePaths : List (List String) :=
  fileNames.map ([·]) ++ ["src", ".git", ".GIT", ".ssh", ".Kube", "..", "."].flatMap fun d =>
    fileNames.map ([d, ·])

/-- Helper names at the ends of each range `isTransport` accepts and just past
them, in a form that would be allowed if the helper were not noticed. -/
def helperUrls : List String :=
  ["ext", "EXT", "a", "z", "A", "Z", "@", "[", "`", "{", "a0", "a9", "a/", "a:", "a+", "a.", "a-", "0a", "-a"].map
    (· ++ "::sh@host:path")

def urlPieces : List String :=
  ["ext", "https", "SSH", "file", "::", "://", "@", ":", "/", "-", "git", " "]

abbrev Single := String × Option Updates.Version × String × Option Updates.Version × Bool

def singles : List Single :=
  [("1.2.3", some (1, 2, 3), "1.2.4", some (1, 2, 4), false),
   ("1.2.3", some (1, 2, 3), "1.3.0", some (1, 3, 0), false),
   ("0.2.3", some (0, 2, 3), "0.3.0", some (0, 3, 0), false),
   ("1.9.9", some (1, 9, 9), "2.0.0", some (2, 0, 0), false),
   ("2.0.0", some (2, 0, 0), "1.9.9", some (1, 9, 9), false),
   ("20240101", some (20240101, 0, 0), "20250101", some (20250101, 0, 0), true),
   ("3d3c42e", none, "4d10147", none, true),
   ("3d3c42e", none, "1234567", some (1234567, 0, 0), true)]

def groups : List (String × Updates.Group) :=
  [("deps", ⟨false, false, false⟩), ("minor", ⟨true, false, false⟩), ("Patch-only", ⟨false, true, false⟩),
   ("minor-and-patch", ⟨true, true, false⟩), ("minor-and-major", ⟨true, false, true⟩)]

/-- An update and the columns that describe it to the Go test. -/
def updates : List (Updates.Update × List String) :=
  let ci := [(Updates.CI.success, "success"), (.failure, "failure"), (.pending, "pending"), (.absent, "none")]
  let common := bools.flatMap fun a => ci.flatMap fun c => bools.map fun x => (a, c, x)
  let one := bools.flatMap fun read =>
    [(Updates.Known.nothing, "none"), (.badWithoutFix, "bad"), (.badWithFix, "fixed")].flatMap fun known =>
      singles.flatMap fun (from_, a, to, b, d) => common.map fun (actions, c, conflicts) =>
        (({ titleRead := read, known := known.1, group := none, jump := Updates.classify a b d, actions,
            ci := c.1, conflicts } : Updates.Update),
          [toString read, known.2, from_, to, "", toString actions, c.2, toString conflicts])
  let many := groups.flatMap fun g => common.map fun (actions, c, conflicts) =>
    (({ titleRead := true, known := .nothing, group := some g.2, jump := .unknown, actions, ci := c.1,
        conflicts } : Updates.Update),
      ["true", "none", "", "", g.1, toString actions, c.2, toString conflicts])
  one ++ many

def tierNumber : Updates.Tier → Nat
  | .fast => 1 | .remediate => 2 | .quarantine => 3 | .close => 4

def versions : List Updates.Version :=
  let c := [0, 1, 998, 999, 1000]
  c.flatMap fun a => c.flatMap fun b => c.map fun d => (a, b, d)

def evidence : List (Guards.Evidence × String) := [(.clean, "clean"), (.work, "work"), (.unknown, "unknown")]

/-- Subsets, as sorted lists. -/
def subsets : List Nat → List (List Nat)
  | [] => [[]]
  | x :: xs => (subsets xs).flatMap fun s => [s, x :: s]

def graphs : List (List (List Nat)) :=
  let all := subsets [0, 1, 2]
  all.flatMap fun a => all.flatMap fun b => all.map fun c =>
    [a.filter (· ≠ 0), b.filter (· ≠ 1), c.filter (· ≠ 2)]

def eventLetter : Mirror.Event → String
  | .mirrored => "m" | .unreachable => "u" | .other => "o"

def refSets : List Mirror.Refs :=
  (["", "1", "2"].flatMap fun a => ["", "1", "2"].map fun b =>
    [("refs/heads/a", a), ("refs/tags/b", b)].filter (·.2 ≠ ""))

def refText (r : Mirror.Refs) : String := ",".intercalate (r.map fun p => p.1 ++ "=" ++ p.2)

def sample : List Char := ['a', 'é', '\n', '\x1b', '\u202e', '\u200b', '\u00ad', '\ufffd', '😀']

/-- The first and last of every run of characters that are dropped. -/
partial def droppedRanges (n : Nat) (start : Option Nat) (acc : List (Nat × Nat)) : List (Nat × Nat) :=
  let isDropped := n < 0x110000 && !(0xD800 ≤ n && n ≤ 0xDFFF) && Sanitize.drop (Char.ofNat n)
  if n > 0x110000 then acc.reverse
  else match start, isDropped with
    | none, true => droppedRanges (n + 1) (some n) acc
    | some s, false => droppedRanges (n + 1) none ((s, n - 1) :: acc)
    | _, _ => droppedRanges (n + 1) start acc

def envVars : List (List Env.Var) :=
  upTo [.count (some 0), .count (some 2), .count none, .entry 0 "user.name" "me", .other] 3

def envText (vs : List Env.Var) : String :=
  "|".intercalate (vs.flatMap fun
    | .count n => ["GIT_CONFIG_COUNT=" ++ (n.map toString).getD "x"]
    | .entry n k v => [s!"GIT_CONFIG_KEY_{n}={k}", s!"GIT_CONFIG_VALUE_{n}={v}"]
    | .other => ["HOME=/h"])

def runLetter : States.Run → String
  | .unfinished => "p" | .bad => "x" | .fine => "o"

def verdictText : States.Verdict → String
  | .none => "none" | .success => "success" | .pending => "pending" | .failure => "failure"

def statusText : Tasks.Status → String
  | .working => "working" | .completed => "completed" | .failed => "failed" | .cancelled => "cancelled"

/-- Texts of the given length, all digits but one character. -/
def hexTexts : List (List Char) :=
  [1, 39, 40, 41, 63, 64, 65].flatMap fun n =>
    ['0', '9', '/', ':', 'a', 'f', '`', 'g', 'A', 'F', '@', 'G', '-', '~', '^'].flatMap fun c =>
      [List.replicate (n - 1) '1' ++ [c], c :: List.replicate (n - 1) '1']

def managedTag (t : String) : Bool := t = "Active" || t = "New Repo"

def main : IO Unit := do
  IO.FS.createDirAll "vectors"
  write "config" <| configs.map fun t =>
    [q t, ",".intercalate (Config.riskyKeys rules t.toList)]
  let segs := upTo ["a", "..", ".", "", "..b", "\\c"] 4
  write "paths" <| (segs.filter (· ≠ [])).map fun s =>
    [q ("/".intercalate s), toString (Paths.escapesRoot s),
     q (((Paths.cleanLayoutPath s).map ("/".intercalate ·)).getD "")]
  write "locate" <| (upTo ["acme", "public", "Private", "go"] 4).map fun d =>
    let p := Paths.locate d
    ["/".intercalate (d ++ ["name"]), "/".intercalate p.owner, p.collection, p.language]
  write "visibility" <| [none, some false, some true].flatMap fun r =>
    (upTo ["public", "Private", "acme"] 3).map fun d =>
      [match r with | none => "unknown" | some false => "public" | some true => "private",
       "/".intercalate (d ++ ["name"]), toString (Mirror.isPrivate r d)]
  write "push" <| bools.flatMap fun l => bools.map fun r =>
    [toString l, toString r, toString (Mirror.mayPush l r)]
  write "parity" <| refSets.flatMap fun l => refSets.map fun r =>
    let d := Mirror.diffAgainst l r
    [refText l, refText r, ",".intercalate d.1, ",".intercalate d.2,
     ",".intercalate (Mirror.diffAgainst r l).1, toString (Mirror.atParity l r)]
  write "breaker" <| (tuples [Mirror.Event.mirrored, .unreachable, .other] 7).map fun es =>
    [String.join (es.map eventLetter), toString (Mirror.runAll es).tripped, toString (Mirror.runAll es).run]
  write "paging" <| [0, 1, 3, 50, 51, 201, 450].flatMap fun n =>
    [-1, 0, 1, 2, 50, 199, 200, 201].flatMap fun (l : Int) => [-1, 0, 1, 2, 49, 50, 200, 449, 450].map fun (o : Int) =>
      let p := Paging.paginate (List.range n) l o
      [toString n, toString l, toString o, toString p.1.length, toString (p.1.head?.getD 0), toString p.2]
  write "sets" <| (subsets [0, 1, 2, 3, 4]).flatMap fun a => (subsets [0, 1, 2, 3, 4]).map fun b =>
    [nats a, nats b, nats (Search.intersect a b), nats (Search.mergeSorted a b)]
  write "tiers" <| updates.map fun u => u.2 ++ [toString (tierNumber (Updates.decide_ u.1))]
  write "next" <| versions.map fun v =>
    let n := Updates.next v
    [s!"v{v.1}.{v.2.1}.{v.2.2}", s!"v{n.1}.{n.2.1}.{n.2.2}"]
  write "merge" <| (upTo [(Updates.Commit.release, "r"), (.dependabot, "d"), (.fold, "f"),
      (.branchUpdate, "u"), (.other, "x")] 3).map fun cs =>
    [String.join (cs.map (·.2)), toString (Updates.mergeReady (cs.map (·.1)))]
  write "unpublished" <| evidence.flatMap fun tree => evidence.flatMap fun stash =>
    evidence.flatMap fun modules => evidence.flatMap fun commits => evidence.map fun tags =>
      [tree.2, stash.2, modules.2, commits.2, tags.2, toString (Guards.hasUnpublishedWork
        { workingTree := tree.1, stash := stash.1, submodules := modules.1, commits := commits.1,
          sharedClones := .clean, worktrees := .clean, tags := tags.1 })]
  write "pull" <| bools.flatMap fun dir => bools.flatMap fun busy => [none, some 0, some 1, some 12].map fun ahead =>
    [toString dir, toString busy, (ahead.map toString).getD "unknown",
     toString (Guards.pullRefused ⟨dir, busy, ahead⟩)]
  write "origin" <| [none, some "github.com/acme/tool"].flatMap fun want =>
    [none, some "github.com/acme/tool", some "github.com/acme/other"].map fun got =>
      [want.getD "", got.getD "", toString (Guards.originRefused want got)]
  write "branch" <| bools.flatMap fun empty => [none, some "main", some "topic"].map fun b =>
    [toString empty, b.getD "", toString (Guards.branchRefused empty b "main")]
  write "prune" <| bools.flatMap fun m => bools.flatMap fun t => bools.map fun o =>
    [toString m, toString t, toString o, toString (Guards.pruned m t o)]
  write "exit" <| bools.flatMap fun c => bools.flatMap fun o => [0, 1, 2].map fun f =>
    [toString c, toString o, toString f, toString (Guards.exitCode c o f)]
  write "files" <| filePaths.map fun p =>
    [q ("/".intercalate p), toString (Policy.blocked tables p),
     toString (Policy.allowed tables [".xyz"] ((Paths.clean ("" :: p)).2.getLast?.getD ""))]
  write "urls" <| ((upTo urlPieces 3 ++ (tuples urlPieces 4).zipIdx.filterMap fun p =>
      if p.2 % 23 = 0 then some p.1 else none).map fun t =>
    let s := String.join t
    [q s, toString (Policy.cloneAllowed s.toList)])
    ++ helperUrls.map fun s => [q s, toString (Policy.cloneAllowed s.toList)]
  write "order" <| graphs.map fun g =>
    let o := Order.order (fun n => g.getD n []) [0, 1, 2]
    [";".intercalate (g.map nats), nats o.1, nats o.2]
  write "owners" <| [0, 1, 2].flatMap fun a => [0, 1, 2].flatMap fun b => [0, 1, 2].flatMap fun c =>
    [0, 1, 2].flatMap fun d => bools.flatMap fun many => bools.map fun others =>
      [toString a, toString b, toString (a + c), toString (b + d), toString many, toString others,
       toString (Owners.prefersByOwner ⟨a, b⟩ ⟨a + c, b + d⟩ many), toString (Owners.refused others a)]
  let targets := [["a"], ["a", "b"], ["a", "b", "c"], ["ab"], ["A", "B"], ["c", "a"]]
  write "conflicts" <| (upTo targets 3).map fun ts =>
    [" ".intercalate (ts.map ("/".intercalate ·)),
     toString (Owners.accepted (ts.map (·.map String.toLower)))]
  write "sanitize" <| (upTo sample 3).flatMap fun t => [1, 2].map fun n =>
    [toString n, quote t, quote (Sanitize.untrusted n t)]
  write "dropped" <| (droppedRanges 0 none []).map fun r => [toString r.1, toString r.2]
  let spellings : List Identity.Spelling :=
    ["https://", "http://", "HTTPS://", "https://user@", "ssh://git@", "git://"].flatMap (fun b =>
      ["/", ":2222/", "//"].flatMap fun m => ["", ".git", "/", ".git/"].map fun a => ⟨b, m, a⟩) ++
    ["git@", "", "a@b@"].flatMap fun b => [":", ":/"].flatMap fun m => ["", ".git", "/", ".git/"].map fun a => ⟨b, m, a⟩
  let remotes : List Identity.Remote :=
    [("github.com", "acme/tool"), ("GitHub.com", "Acme/Tool"), ("git.example.org", "group/sub/tool"),
     ("github.com", "acme/tool.js"), ("github.com.evil.example", "acme/tool")].map fun p =>
      ⟨p.1.toList, p.2.toList⟩
  write "identity" <| spellings.flatMap fun s => remotes.map fun r =>
    [quote (Identity.write s r), quote (Identity.canonical r)]
  let origins := [("example.com", none), ("example.com:8080", none),
    ("https://example.com", some ("example.com", "example.com")),
    ("https://Example.com:8080", some ("Example.com", "Example.com:8080"))]
  write "hosts" <| ["", "example.com", "EXAMPLE.com", "evil.com", "example.com.evil.com"].flatMap fun n =>
    ["", ":8080", ":9090"].flatMap fun p => origins.map fun o =>
      [q n, q (n ++ p), o.1, toString (Identity.hostMatches n (n ++ p) o.1 o.2)]
  let answers := [(Delete.Answer.approved, "approved"), (.denied, "denied"), (.asked, "asked"),
    (.unavailable, "unavailable")]
  write "delete" <| (tuples bools 7).flatMap fun b => answers.map fun a =>
    let g := fun i => b.getD i false
    let s : Delete.Steps :=
      ⟨g 0, g 1, a.1, g 2, g 3, g 4, g 5, g 6⟩
    [toString s.firstChecks, toString s.confirmNeeded, a.2, toString s.recorded, toString s.renamed,
     toString s.secondChecks, toString s.removed, toString s.restorable,
     match Delete.run s with | .deleted => "deleted" | .inPlace => "in place" | .aside => "aside"]
  write "task-end" <| bools.flatMap fun c => bools.flatMap fun p => bools.map fun t =>
    [toString c, toString p, toString t, statusText (Tasks.outcome c p t)]
  write "task-kept" <| [Tasks.Status.working, .completed, .failed, .cancelled].flatMap fun s =>
    [-1, 0, 3599, 3600, 3601, 999999].map fun (d : Int) =>
      [statusText s, toString d, toString (Tasks.expired 3600 s d)]
  write "task-client" <| ["", "2025-11-25", "2026-07-27", "2026-07-28", "2026-07-29", "2027-01-01"].flatMap fun r =>
    bools.map fun n => [q r, toString n, toString (Tasks.declares "2026-07-28" r n)]
  write "clamps" <| [-5, -1, 0, 1, 2, 15, 16, 17, 31, 32, 33, 49, 50, 51, 199, 200, 201, 99999].map fun (n : Int) =>
    [toString n, toString (Limits.orDefault 50 200 n), toString (Limits.atLeastOne 16 n),
     toString (Limits.atLeastOne 32 n)]
  write "limit" <| (List.range 5).flatMap fun l => (List.range 7).map fun h =>
    [toString l, toString h, toString (Limits.wants l h), toString (Limits.remaining l h)]
  write "backoff" <| (List.range 12).map fun a => [toString (a + 1), toString (Limits.backoff (a + 1))]
  write "offsets" <| (upTo [0, 1, 2, 3] 4).flatMap fun o => (List.range 4).flatMap fun l => (List.range 3).map fun p =>
    [nats o, toString l, toString p, toString (Limits.offsetsOk o l p)]
  write "cut" <| ((upTo ['a', 'é', '€', '😀'] 4).filter (· ≠ [])).flatMap fun t =>
    let bytes := (String.ofList t).toUTF8.toList.map UInt8.toNat
    (List.range bytes.length).map fun n => [quote t, toString n, toString (Limits.cut bytes n)]
  let names := upTo ["a", "-", ".", "/", "\\", " ", "\t", "\r", "\n", "\x00", "\x1f", "\x7f", ":", "Z"] 3 ++
    [[String.ofList (List.replicate 100 'a')], [String.ofList (List.replicate 101 'a')]]
  write "names" <| names.map fun t =>
    let s := (String.join t).toList
    [quote s, toString (Names.repoOk s), toString (Names.remoteOk s), toString (Names.pushBranchOk s),
     toString (Names.branchOk s)]
  write "hex" <| ([] :: hexTexts).map fun s =>
    [quote s, toString (Names.objectID s), toString (Names.hexOf s 40), toString (s.all Names.hexDigit)]
  write "scp" <| (upTo ['a', '@', ':', '/'] 6).map fun s => [quote s, toString (Names.scpOk s)]
  write "env" <| envVars.flatMap fun e => [0, 1, 2].map fun n =>
    let pairs := [("core.hooksPath", "none"), ("user.name", "ours")].take n
    [q (envText e), toString (Env.inherited e), toString n, q (envText (Env.withConfig e pairs))]
  write "ci" <| (upTo [States.Run.unfinished, .bad, .fine] 4).map fun rs =>
    [String.join (rs.map runLetter) ++ ".", verdictText (States.verdict rs)]
  write "private" <| bools.flatMap fun f => ["", "public", "private", "internal", "other"].map fun w =>
    [toString f, q w, toString (States.isPrivate f w)]
  write "keep" <| (tuples bools 5).flatMap fun b => [none, some false, some true].map fun w =>
    let g := fun i => b.getD i false
    [toString (g 0), toString (g 1), toString (g 2), toString (g 3), toString (g 4),
     match w with | none => "all" | some false => "public" | some true => "private",
     toString (States.keep ⟨g 0, g 1, g 2⟩ (g 3) (g 4) w)]
  write "state" <| (tuples bools 10).map fun b =>
    let g := fun i => b.getD i false
    b.map toString ++ [q (States.tag ⟨g 0, g 1, g 2, g 3, g 4, g 5, g 6, g 7, g 8, g 9⟩)]
  write "folder-tags" <| (upTo ["mine", "Active", "New Repo", "blue"] 3).flatMap fun theirs =>
    [[], ["Active"], ["New Repo"], ["Active", "New Repo"], ["Active", "mine"], ["Active", "Active"]].map fun ours =>
      [",".intercalate theirs, ",".intercalate ours, ",".intercalate (States.merge managedTag theirs ours)]
  let oneFold := bools.flatMap fun c => [[], [0], [1], [0, 1]].map fun m => (c, m)
  write "rollout" <| (tuples oneFold 3).flatMap fun t => [[0], [0, 1]].map fun fleets =>
    let folds := t.zipIdx.map fun p => (⟨p.2, p.1.1, p.1.2⟩ : Rollout.Fold)
    [";".intercalate (t.map fun p => (if p.1 then "new " else "old ") ++ nats p.2), nats fleets,
     ";".intercalate (folds.map fun f => nats (Rollout.kept folds fleets f)),
     ";".intercalate ([0, 1].map fun k => ((Rollout.canary folds fleets k).map toString).getD "none"),
     ";".intercalate ([0, 1].map fun k => nats (Rollout.waiting folds fleets k))]
  write "release" <| (tuples bools 4).map fun b =>
    let g := fun i => b.getD i false
    b.map toString ++ [toString (Rollout.ready ⟨g 0, g 1, g 2, g 3⟩)]
  write "settle" <| (tuples bools 3).map fun b =>
    let g := fun i => b.getD i false
    let e := Rollout.settle (g 0) (g 1, g 2)
    b.map toString ++ [toString e.1, toString e.2]
