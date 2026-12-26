<!-- SPDX-License-Identifier: GPL-3.0-only -->

# Examples

Programs that call corralctl's packages from Go. Run one from the root of a
checkout, for example `go run examples/git_clone.go`; the packages are under
`internal/`, so another module cannot import them.

| Program | Shows |
| --- | --- |
| [interactive_selection.go](interactive_selection.go) | The terminal list for choosing repositories |
| [github_fetch.go](github_fetch.go) | Listing an owner's repositories, sorted by stars and filtered by language |
| [git_clone.go](git_clone.go) | Cloning, listing branches and reading a clone's origin |
| [engine_run.go](engine_run.go) | A whole sync, with filters, a layout and a dry run |
