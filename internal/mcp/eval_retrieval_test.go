// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mcp

import (
	"slices"
	"testing"
)

// The scenarios ask whether a question was answered. This asks how well:
// of the places a lookup returned, how many were right (precision), and of
// the right ones, how many it returned (recall).
//
// The workspace is the small fixture evalWorkspace builds, so a perfect
// score here is the floor, not a claim about anyone's code. What it is for
// is the next release's score being lower.

// minPrecision and minRecall fail the suite, and so the release, below the
// score every release since the measurement began has had.
const (
	minPrecision = 1.0
	minRecall    = 1.0
)

// retrievalQuery is a lookup with every place it should find, as
// "repository path:file".
type retrievalQuery struct {
	Tool string         `json:"tool"`
	Args map[string]any `json:"args"`
	Want []string       `json:"want"`
}

// retrievalScore is one query's result.
type retrievalScore struct {
	retrievalQuery
	Got       []string `json:"got"`
	Precision float64  `json:"precision"`
	Recall    float64  `json:"recall"`
}

const (
	evalGoRetry  = "Public/go/billing-api:internal/retry/retry.go"
	evalGoMain   = "Public/go/billing-api:cmd/server/main.go"
	evalPyTasks  = "Private/python/billing-worker:worker/tasks.py"
	evalTSClient = "Public/typescript/billing-ui:src/api.ts"
	evalRustLib  = "Forks/rust/ripgrep:src/lib.rs"
)

func retrievalQueries() []retrievalQuery {
	return []retrievalQuery{
		{"corral_find_symbol", map[string]any{"name": "MaxAttempts"}, []string{evalGoRetry}},
		{"corral_find_symbol", map[string]any{"name": "Do"}, []string{evalGoRetry, evalPyTasks}},
		{"corral_find_symbol", map[string]any{"name": "Retrier"}, []string{evalPyTasks}},
		{"corral_find_symbol", map[string]any{"name": "MAX_ATTEMPTS"}, []string{evalPyTasks, evalTSClient}},
		{"corral_find_symbol", map[string]any{"name": "callBilling"}, []string{evalTSClient}},
		{"corral_find_symbol", map[string]any{"name": "search"}, []string{evalRustLib}},
		{"corral_find_symbol", map[string]any{"name": "NoSuchSymbol"}, nil},
		{"corral_search_code", map[string]any{"query": "MaxAttempts"}, []string{evalGoRetry, evalGoMain}},
		{"corral_search_code", map[string]any{"query": "max_?attempts", "regex": true},
			[]string{evalGoRetry, evalGoMain, evalPyTasks, evalTSClient}},
		{"corral_search_code", map[string]any{"query": "RetryOptions"}, []string{evalTSClient}},
	}
}

// scoreRetrieval runs every query against h and returns each score with
// the mean precision and recall.
func scoreRetrieval(h *harness) (scores []retrievalScore, precision, recall float64) {
	queries := retrievalQueries()
	for _, q := range queries {
		type place struct {
			Repo string `json:"repo"`
			File string `json:"file"`
		}
		var out struct {
			Hits    []place `json:"hits"`
			Symbols []place `json:"symbols"`
		}
		h.callToolJSON(q.Tool, q.Args, &out)
		var got []string
		for _, r := range slices.Concat(out.Hits, out.Symbols) {
			if at := r.Repo + ":" + r.File; !slices.Contains(got, at) {
				got = append(got, at)
			}
		}
		s := retrievalScore{retrievalQuery: q, Got: got}
		s.Precision, s.Recall = precisionRecall(got, q.Want)
		precision += s.Precision
		recall += s.Recall
		scores = append(scores, s)
	}
	n := float64(len(queries))
	return scores, precision / n, recall / n
}

// precisionRecall compares the places found with the places wanted. A
// query that should find nothing, and does, scores one on both.
func precisionRecall(got, want []string) (precision, recall float64) {
	right := 0
	for _, g := range got {
		if slices.Contains(want, g) {
			right++
		}
	}
	precision, recall = 1, 1
	if len(got) > 0 {
		precision = float64(right) / float64(len(got))
	}
	if len(want) > 0 {
		recall = float64(right) / float64(len(want))
	}
	return precision, recall
}

func TestEvalRetrievalMeetsTheThreshold(t *testing.T) {
	scores, precision, recall := scoreRetrieval(evalWorkspace(t))
	for _, s := range scores {
		if s.Precision < 1 || s.Recall < 1 {
			t.Logf("%s %v: precision %.2f, recall %.2f\n  got  %v\n  want %v",
				s.Tool, s.Args, s.Precision, s.Recall, s.Got, s.Want)
		}
	}
	if precision < minPrecision || recall < minRecall {
		t.Errorf("precision %.3f (minimum %.3f), recall %.3f (minimum %.3f)",
			precision, minPrecision, recall, minRecall)
	}
}

func TestPrecisionRecall(t *testing.T) {
	for _, tc := range []struct {
		got, want []string
		p, r      float64
	}{
		{nil, nil, 1, 1},
		{nil, []string{"a"}, 1, 0},
		{[]string{"a"}, nil, 0, 1},
		{[]string{"a", "b"}, []string{"a", "c", "d", "e"}, 0.5, 0.25},
	} {
		if p, r := precisionRecall(tc.got, tc.want); p != tc.p || r != tc.r {
			t.Errorf("got %v want %v: precision %v recall %v", tc.got, tc.want, p, r)
		}
	}
}
