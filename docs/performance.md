<!-- SPDX-License-Identifier: GPL-3.0-only -->

# Performance

What corralctl costs at the points a person or an agent waits for it. This
file is generated: run `make bench-table` to replace it.

- Measured: 2026-12-26, at commit `43bf685`
- Host: AMD Ryzen AI 9 HX 370 w/ Radeon 890M, 24 logical CPUs, linux/amd64
- Toolchain: go1.27.5
- Method: the fastest of 5 runs

| Operation | Time | Memory | Allocations | Benchmark |
|---|---:|---:|---:|---|
| Check one path against the sandbox | 4.5 µs | 2.7 KiB | 34 | `SafePath` |
| Find one repository in a scanned workspace | 5.6 µs | 0.0 KiB | 0 | `IndexFind` |
| Scan a workspace of 10 repositories | 88.6 µs | 81.1 KiB | 444 | `Scan/repos=10` |
| Find a symbol, extraction cached | 571.9 µs | 705.4 KiB | 37050 | `FindSymbolWarm` |
| Scan a workspace of 100 repositories | 611.1 µs | 797.5 KiB | 3907 | `Scan/repos=100` |
| Scan a workspace of 1,000 repositories | 5.8 ms | 7906.7 KiB | 38217 | `Scan/repos=1000` |
| Find a symbol, nothing cached | 8.2 ms | 22383.1 KiB | 78651 | `FindSymbolCold` |
| Search all code for text that is absent | 13.2 ms | 53659.0 KiB | 20789 | `SearchCodeMiss` |

The workspaces are synthetic, so read these as the cost of the code and not
of your disk. Another machine will give other numbers; what is held steady
is the ratio between releases. The weekly Benchmarks workflow times the last
release and `main` on one runner and fails when an operation is more
than 25% slower.

The size of the released Linux binary is held too: the Release Snapshot job
fails when it passes the budget in `scripts/binary_size_budget.txt`.
