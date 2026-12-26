//go:build ignore

// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

// bench_table measures the operations a user or an agent waits for.
//
//	go run scripts/bench_table.go                          write docs/performance.md
//	go run scripts/bench_table.go -dir DIR -json FILE      measure the checkout at DIR
//	go run scripts/bench_table.go -compare BASE,HEAD       fail on a regression
//
// The published table and the comparison are separate on purpose. A table
// measured on one machine says nothing about a run on another, so the
// comparison takes two measurements made on the same host in the same job:
// the last release and the tree under test.
//
// Each benchmark runs several times and the fastest run is kept. Other
// work on the machine can only make a run slower, so the minimum is the
// steadiest estimate of what the code costs.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	tableFile = "docs/performance.md"
	pattern   = `^Benchmark(Scan|IndexFind|SafePath|FindSymbolWarm|FindSymbolCold|SearchCodeMiss)$`
	benchPkg  = "./internal/mcp"
)

// labels say what each benchmark means to someone who has not read it.
var labels = map[string]string{
	"Scan/repos=10":   "Scan a workspace of 10 repositories",
	"Scan/repos=100":  "Scan a workspace of 100 repositories",
	"Scan/repos=1000": "Scan a workspace of 1,000 repositories",
	"IndexFind":       "Find one repository in a scanned workspace",
	"SafePath":        "Check one path against the sandbox",
	"FindSymbolWarm":  "Find a symbol, extraction cached",
	"FindSymbolCold":  "Find a symbol, nothing cached",
	"SearchCodeMiss":  "Search all code for text that is absent",
}

// result is the fastest run of one benchmark.
type result struct {
	NsPerOp     float64 `json:"ns_per_op"`
	BytesPerOp  int64   `json:"bytes_per_op"`
	AllocsPerOp int64   `json:"allocs_per_op"`
}

var benchLine = regexp.MustCompile(
	`(?m)^Benchmark(\S+?)(?:-\d+)?\s+\d+\s+([0-9.]+) ns/op\s+(\d+) B/op\s+(\d+) allocs/op`)

func main() {
	dir := flag.String("dir", ".", "module checkout to measure")
	count := flag.Int("count", 5, "runs of each benchmark")
	jsonOut := flag.String("json", "", "write the measurements here instead of the table")
	compare := flag.String("compare", "", "BASE,HEAD: compare two -json files and fail on a regression")
	tolerance := flag.Float64("tolerance", 0.25, "slowdown allowed by -compare, as a fraction")
	flag.Parse()

	if err := run(*dir, *count, *jsonOut, *compare, *tolerance); err != nil {
		fmt.Fprintf(os.Stderr, "bench table: %v\n", err)
		os.Exit(1)
	}
}

func run(dir string, count int, jsonOut, compare string, tolerance float64) error {
	if compare != "" {
		return compareFiles(compare, tolerance)
	}
	results, err := measure(dir, count)
	if err != nil {
		return err
	}
	if jsonOut != "" {
		b, err := json.MarshalIndent(results, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(jsonOut, append(b, '\n'), 0o600)
	}
	return os.WriteFile(tableFile, []byte(table(results, count)), 0o600)
}

// measure runs the benchmarks in dir and keeps the fastest run of each.
func measure(dir string, count int) (map[string]result, error) {
	cmd := exec.Command("go", "test", "-run", "^$", "-bench", pattern, // #nosec G204 -- fixed arguments and a count
		"-benchmem", "-count", strconv.Itoa(count), benchPkg)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("go test -bench in %s: %w\n%s", dir, err, out)
	}
	results := map[string]result{}
	for _, m := range benchLine.FindAllStringSubmatch(string(out), -1) {
		ns, _ := strconv.ParseFloat(m[2], 64)
		if prev, ok := results[m[1]]; ok && prev.NsPerOp <= ns {
			continue
		}
		bytes, _ := strconv.ParseInt(m[3], 10, 64)
		allocs, _ := strconv.ParseInt(m[4], 10, 64)
		results[m[1]] = result{NsPerOp: ns, BytesPerOp: bytes, AllocsPerOp: allocs}
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("no benchmark results in:\n%s", out)
	}
	return results, nil
}

// compareFiles fails when any benchmark in both files got slower by more
// than tolerance.
func compareFiles(spec string, tolerance float64) error {
	basePath, headPath, ok := strings.Cut(spec, ",")
	if !ok {
		return errors.New("-compare wants BASE,HEAD")
	}
	base, err := load(basePath)
	if err != nil {
		return err
	}
	head, err := load(headPath)
	if err != nil {
		return err
	}
	var slower []string
	compared := 0
	fmt.Println("| Benchmark | Base | Head | Change |\n|---|---:|---:|---:|")
	for _, name := range names(head) {
		b, ok := base[name]
		if !ok {
			continue
		}
		compared++
		change := head[name].NsPerOp/b.NsPerOp - 1
		fmt.Printf("| `%s` | %s | %s | %+.0f%% |\n", name, duration(b.NsPerOp), duration(head[name].NsPerOp), 100*change)
		if change > tolerance {
			slower = append(slower, name)
		}
	}
	if compared == 0 {
		return errors.New("the two files share no benchmark, so nothing was compared")
	}
	if len(slower) > 0 {
		return fmt.Errorf("more than %.0f%% slower: %s", 100*tolerance, strings.Join(slower, ", "))
	}
	return nil
}

func load(path string) (map[string]result, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- operator-supplied path
	if err != nil {
		return nil, err
	}
	var out map[string]result
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return out, nil
}

func names(results map[string]result) []string {
	out := make([]string, 0, len(results))
	for name := range results {
		out = append(out, name)
	}
	sort.Slice(out, func(i, j int) bool { return results[out[i]].NsPerOp < results[out[j]].NsPerOp })
	return out
}

func duration(ns float64) string {
	switch {
	case ns >= 1e6:
		return fmt.Sprintf("%.1f ms", ns/1e6)
	case ns >= 1e3:
		return fmt.Sprintf("%.1f µs", ns/1e3)
	default:
		return fmt.Sprintf("%.0f ns", ns)
	}
}

// table renders docs/performance.md.
func table(results map[string]result, count int) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<!-- SPDX-License-Identifier: GPL-3.0-only -->

# Performance

What corralctl costs at the points a person or an agent waits for it. This
file is generated: run `+"`make bench-table`"+` to replace it.

- Measured: %s, at commit `+"`%s`"+`
- Host: %s, %d logical CPUs, %s/%s
- Toolchain: %s
- Method: the fastest of %d runs

| Operation | Time | Memory | Allocations | Benchmark |
|---|---:|---:|---:|---|
`, time.Now().UTC().Format("2006-01-02"), output("git", "rev-parse", "--short", "HEAD"),
		cpu(), runtime.NumCPU(), runtime.GOOS, runtime.GOARCH, output("go", "env", "GOVERSION"), count)
	for _, name := range names(results) {
		r := results[name]
		label := labels[name]
		if label == "" {
			label = name
		}
		fmt.Fprintf(&b, "| %s | %s | %.1f KiB | %d | `%s` |\n",
			label, duration(r.NsPerOp), float64(r.BytesPerOp)/1024, r.AllocsPerOp, name)
	}
	b.WriteString(`
The workspaces are synthetic, so read these as the cost of the code and not
of your disk. Another machine will give other numbers; what is held steady
is the ratio between releases. The weekly Benchmarks workflow times the last
release and ` + "`main`" + ` on one runner and fails when an operation is more
than 25% slower.

The size of the released Linux binary is held too: the Release Snapshot job
fails when it passes the budget in ` + "`scripts/binary_size_budget.txt`" + `.
`)
	return b.String()
}

// output runs a fixed command and returns its trimmed output, or "unknown".
func output(name string, args ...string) string {
	out, err := exec.Command(name, args...).Output() // #nosec G204 -- fixed commands from this file
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

// cpu names the processor where the platform offers a cheap way to ask.
func cpu() string {
	if runtime.GOOS == "darwin" {
		return output("sysctl", "-n", "machdep.cpu.brand_string")
	}
	b, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return "unknown CPU"
	}
	if m := regexp.MustCompile(`model name\s*:\s*(.+)`).FindStringSubmatch(string(b)); m != nil {
		return strings.TrimSpace(m[1])
	}
	return "unknown CPU"
}
