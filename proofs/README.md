# Proofs

Lean 4 proofs about the decisions corralctl makes: what it refuses to delete,
what it shows an agent, where a clone may go, what it publishes. There are
130 theorems about models of 69 functions, with no dependency beyond Lean and no
statement assumed.

## What this does and does not show

A theorem holds for every input, which a test cannot say. But it is about the
model, not the Go code. Two things tie them together:

- each model answers a set of inputs, committed in `vectors/`, and a Go test
  replays them against the real function: every case where the inputs are few,
  and a bounded range of them where they are not;
- CI runs the models again and fails when the committed answers differ.

So an error in the model that no vector shows is possible, and the gap is
smallest where the vectors are every case.

Most of corralctl is not modelled. It runs git, calls forges, and reads and
writes files, and a proof about it would be a proof about assumptions on those.
That code rests on tests: 100% statement coverage, the race detector, fuzzing,
mutation runs and comparisons with real git. `make proof-check` prints how
many functions stand on each side, and `go run scripts/proof_check.go -list`
names each one without a model.

## What is proved

| Module | In short |
|---|---|
| `Config` | No comment, value, header or byte-order mark hides a program named in a clone's own config |
| `Delete` | A clone is deleted only when both rounds of checks, the person asked and the audit log all agreed; a refusal leaves it in place |
| `Env` | Settings handed to git come after the user's own, and lose none of them |
| `Guards` | A clone is deletable only when every check ran and found nothing; a pull needs a published branch; exit 0 means everything worked |
| `Identity` | Two remotes with one identity are one repository; a `Host` header is accepted only when it names an allowed host |
| `Limits` | No request passes its cap; a corrupt index cannot cause a read out of bounds; a cut never falls inside a character |
| `Mirror` | Public needs two witnesses; verified means identical refs; the breaker opens after five failures and not before |
| `Names` | No repository, remote or branch name is read by git as an option, or leaves its directory |
| `Order` | Dependencies come first, and a reported cycle is one |
| `Owners` | A run follows how most of an owner's clones are filed; no two migrated clones share or nest a target |
| `Paging` | Pages lose nothing, repeat nothing, and end |
| `Paths` | A layout, or a file an agent names, cannot leave its root |
| `Policy` | Credential files are never served, whatever is allowed; no clone URL runs a command |
| `Rollout` | Only the canary takes an update first, no update is lost, and a repository has one release at a time |
| `Sanitize` | No control or invisible character reaches a model or a terminal, and the output is bounded |
| `Search` | The trigram index never hides a file that matches |
| `States` | CI is green only when all of it is; a private repository is never filed as public; unfinished work always shows |
| `Tasks` | A task ends as what happened, stays that way, and is never forgotten while it runs |
| `Updates` | A major version never reaches the fast tier; each release is newer than the last |

`MODELS.tsv` lists each Go function with its model, vectors and test.

## Running it

```sh
make proofs       # build the proofs, write the vectors, check they are current
make proof-check  # check MODELS.tsv; needs no Lean
```

`make proofs` needs [elan](https://github.com/leanprover/elan), which installs
the Lean version in `lean-toolchain`. To change a modelled function, change its
model too, run `make proofs`, and commit the new vectors.
