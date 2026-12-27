// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/sebastienrousseau/corralctl/internal/git"
)

// taskClient speaks the stateless revision over HTTP, as raw JSON: the SDK's
// client knows nothing of tasks either.
type taskClient struct {
	t    *testing.T
	srv  *Server
	url  string
	caps string
}

func newTaskClient(t *testing.T) *taskClient {
	t.Helper()
	root := t.TempDir()
	srv, err := NewServer(ServerOptions{
		Root: root, Version: "test", EnableMutations: true,
		SymbolCacheDir: t.TempDir(), IndexCacheDir: t.TempDir(),
		AuditLogPath: filepath.Join(t.TempDir(), "audit.jsonl"),
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.httpHandler())
	t.Cleanup(func() {
		srv.tasks.close()
		ts.Close()
		srv.indexCache.closeAll()
	})
	return &taskClient{t: t, srv: srv, url: ts.URL + StreamableEndpoint, caps: `{"extensions":{"` + tasksExtension + `":{}}}`}
}

// taskReply is every field any of the answers carries.
type taskReply struct {
	Result struct {
		ResultType     string
		TaskID         string `json:"taskId"`
		Status         taskStatus
		CreatedAt      time.Time
		LastUpdatedAt  time.Time
		TTLMs          *int64
		PollIntervalMs int64
		IsError        bool
		Result         *struct {
			IsError           bool
			StructuredContent MutationOutput
		}
		Error        *jsonrpcError
		Capabilities struct{ Extensions map[string]any }
	}
	Error *struct {
		Code int
		Data struct {
			RequiredCapabilities struct{ Extensions map[string]any }
		}
	}
}

func (c *taskClient) send(method, params string) taskReply {
	c.t.Helper()
	hdr := map[string]string{protocolVersionHeader: statelessRevision}
	body := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":%q,"params":{%s"_meta":{"io.modelcontextprotocol/protocolVersion":%q,"io.modelcontextprotocol/clientCapabilities":%s}}}`,
		method, params, statelessRevision, c.caps)
	_, _, raw := do(c.t, http.MethodPost, c.url, body, hdr)
	if i := strings.Index(raw, "data: "); i >= 0 {
		raw = raw[i+len("data: "):]
	}
	var r taskReply
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		c.t.Fatalf("%s: %v\n%s", method, err, raw)
	}
	return r
}

func (c *taskClient) clone(target string) taskReply {
	return c.send("tools/call", `"name":"corral_clone_repo","arguments":{"url":"https://example.com/a/b","target":"`+target+`"},`)
}

func (c *taskClient) task(method, id string) taskReply {
	return c.send(method, `"taskId":"`+id+`",`)
}

// ended polls until the task is no longer working.
func (c *taskClient) ended(id string) taskReply {
	c.t.Helper()
	for range 500 {
		if r := c.task("tasks/get", id); r.Result.Status != taskWorking {
			return r
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.t.Fatal("the task never ended")
	return taskReply{}
}

func TestLongCallBecomesATask(t *testing.T) {
	release := make(chan struct{})
	stubSeam(t, &gitClone, func(context.Context, string, string, git.CloneOptions) error { <-release; return nil })
	c := newTaskClient(t)

	if _, ok := c.send("server/discover", "").Result.Capabilities.Extensions[tasksExtension]; !ok {
		t.Error("server/discover does not offer the extension")
	}
	made := c.clone("x").Result
	if made.ResultType != "task" || made.Status != taskWorking || len(made.TaskID) < 26 || made.TTLMs != nil || made.PollIntervalMs != 2000 || made.CreatedAt.IsZero() {
		t.Fatalf("created %+v", made)
	}
	got := c.task("tasks/get", made.TaskID).Result
	if got.ResultType != "complete" || got.Status != taskWorking || got.Result != nil {
		t.Errorf("while working: %+v", got)
	}
	if r := c.task("tasks/update", made.TaskID); r.Error != nil || r.Result.ResultType != "complete" {
		t.Errorf("tasks/update: %+v", r)
	}
	close(release)
	got = c.ended(made.TaskID).Result
	if got.Status != taskCompleted || got.Result == nil || got.Result.StructuredContent.Result != "cloned" {
		t.Errorf("finished: %+v", got)
	}
	if got.TTLMs == nil || *got.TTLMs < taskRetention.Milliseconds() || got.LastUpdatedAt.Before(got.CreatedAt) {
		t.Errorf("times: %+v", got)
	}
	// Cancelling what has ended changes nothing.
	if r := c.task("tasks/cancel", made.TaskID); r.Error != nil {
		t.Errorf("cancel after the end: %+v", r.Error)
	}
	if s := c.task("tasks/get", made.TaskID).Result.Status; s != taskCompleted {
		t.Errorf("status after a late cancel: %s", s)
	}
	audit, err := os.ReadFile(c.srv.AuditLogPath())
	if err != nil || !strings.Contains(string(audit), `"completion"`) {
		t.Errorf("no completion in the audit log: %v\n%s", err, audit)
	}
}

func TestCancelStopsTheWork(t *testing.T) {
	stubSeam(t, &gitClone, func(ctx context.Context, _, _ string, _ git.CloneOptions) error { <-ctx.Done(); return ctx.Err() })
	c := newTaskClient(t)
	id := c.clone("x").Result.TaskID
	if r := c.task("tasks/cancel", id); r.Error != nil || r.Result.ResultType != "complete" {
		t.Fatalf("cancel: %+v", r)
	}
	if got := c.ended(id).Result; got.Status != taskCancelled || got.Result != nil || got.Error != nil {
		t.Errorf("cancelled: %+v", got)
	}
}

// A refusal is the tool's answer, not a failure of the protocol.
func TestRefusedTaskIsCompleted(t *testing.T) {
	c := newTaskClient(t)
	got := c.ended(c.clone("../outside").Result.TaskID).Result
	if got.Status != taskCompleted || got.Result == nil || !got.Result.IsError {
		t.Errorf("refused: %+v", got)
	}
}

func TestOnlyDeclaringClientsGetTasks(t *testing.T) {
	stubSeam(t, &gitClone, func(context.Context, string, string, git.CloneOptions) error { return nil })
	c := newTaskClient(t)
	if r := c.send("tools/call", `"name":"corral_list_repos","arguments":{},`); r.Result.ResultType == "task" {
		t.Error("a short tool became a task")
	}
	c.caps = `{}`
	if r := c.clone("y"); r.Result.ResultType == "task" || r.Result.IsError || r.Error != nil {
		t.Errorf("a client without the capability got %+v", r)
	}
	for method := range taskMethods {
		r := c.task(method, "x")
		if r.Error == nil || r.Error.Code != mcp.CodeMissingRequiredClientCapabilities {
			t.Errorf("%s: %+v", method, r)
		} else if _, ok := r.Error.Data.RequiredCapabilities.Extensions[tasksExtension]; !ok {
			t.Errorf("%s does not say what is missing: %+v", method, r.Error)
		}
	}
	if declaresTasks("2025-11-25", &mcp.ClientCapabilities{Extensions: map[string]any{tasksExtension: nil}}) {
		t.Error("an older revision has no tasks extension")
	}
	if declaresTasks(statelessRevision, nil) {
		t.Error("no capabilities, no tasks")
	}
}

func TestUnknownTask(t *testing.T) {
	c := newTaskClient(t)
	for method := range taskMethods {
		if r := c.task(method, "nope"); r.Error == nil || r.Error.Code != jsonrpc.CodeInvalidParams {
			t.Errorf("%s: %+v", method, r)
		}
	}
	if (*taskParams)(nil).id() != "" {
		t.Error("no params name no task")
	}
}

// A full store does the work in the call rather than refusing it.
func TestFullStoreAnswersDirectly(t *testing.T) {
	stubSeam(t, &gitClone, func(context.Context, string, string, git.CloneOptions) error { return nil })
	c := newTaskClient(t)
	c.srv.tasks.mu.Lock()
	for i := range maxTasks {
		c.srv.tasks.tasks[fmt.Sprint(i)] = &task{status: taskCompleted, updated: time.Now()}
	}
	c.srv.tasks.mu.Unlock()
	if r := c.clone("z"); r.Result.ResultType == "task" || r.Result.IsError || r.Error != nil {
		t.Errorf("got %+v", r)
	}
}

func TestTasksAreForgottenAfterTheirRetention(t *testing.T) {
	ts := newTaskStore()
	now := time.Now()
	ts.now = func() time.Time { return now }
	ts.tasks["old"] = &task{status: taskFailed, updated: now}
	ts.tasks["running"] = &task{status: taskWorking, updated: now.Add(-99 * taskRetention)}
	now = now.Add(taskRetention - 1)
	if _, err := ts.get("old"); err != nil {
		t.Errorf("forgotten early: %v", err)
	}
	now = now.Add(1)
	if _, err := ts.get("old"); err == nil {
		t.Error("kept past its retention")
	}
	if _, err := ts.get("running"); err != nil {
		t.Errorf("a running task was forgotten: %v", err)
	}
}

func TestProtocolErrorFailsTheTask(t *testing.T) {
	for want, cause := range map[int64]error{
		jsonrpc.CodeInternalError: errors.New("boom"),
		jsonrpc.CodeInvalidParams: fmt.Errorf("wrapped: %w", &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "bad"}),
	} {
		ts := newTaskStore()
		info, _ := ts.start(context.Background(), func(context.Context) (mcp.Result, error) { return nil, cause })
		ts.running.Wait()
		got, err := ts.get(info.TaskID)
		if err != nil || got.Status != taskFailed || got.Error == nil || got.Error.Code != want {
			t.Errorf("got %+v, %v; want code %d", got, err, want)
		}
	}
}

func TestCloseStopsTasksAndStartsNoMore(t *testing.T) {
	ts := newTaskStore()
	ctx, cancel := context.WithCancel(context.Background())
	info, _ := ts.start(ctx, func(ctx context.Context) (mcp.Result, error) { <-ctx.Done(); return nil, ctx.Err() })
	cancel() // the end of the request is not the end of the task
	if got, _ := ts.get(info.TaskID); got.Status != taskWorking {
		t.Errorf("the task ended with its request: %s", got.Status)
	}
	ts.close()
	if got, _ := ts.get(info.TaskID); got.Status != taskCancelled {
		t.Errorf("after close: %s", got.Status)
	}
	if _, ok := ts.start(context.Background(), nil); ok {
		t.Error("a closed store started a task")
	}
}

func TestServerDoesNotStartWithoutItsTaskMethods(t *testing.T) {
	boom := errors.New("shadows a standard method")
	stubSeam(t, &registerTasks, func(*Server) error { return boom })
	if _, err := NewServer(ServerOptions{Root: t.TempDir(), EnableMutations: true}); !errors.Is(err, boom) {
		t.Errorf("NewServer = %v", err)
	}
}
