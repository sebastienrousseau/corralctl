// SPDX-FileCopyrightText: 2026 Sebastien Rousseau <sebastienrousseau@users.noreply.github.com>
// SPDX-License-Identifier: GPL-3.0-only

package mcp

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// MCP Tasks, protocol 2026-07-28 (extension io.modelcontextprotocol/tasks).
//
// A clone or a sync lasts as long as the network makes it last. For a client
// that declares the extension, those calls answer at once with a task the
// client polls through tasks/get and may stop through tasks/cancel. Any
// other client gets what it always got: the call returns when git does.
//
// The Go SDK has no support for the extension (go-sdk#626), so the methods
// are registered as custom ones. The task runs the rest of the middleware
// chain and the same handler as a direct call: every refusal, lock and audit
// record is the same code.
//
// Tasks live in this process's memory. A server that restarts knows none of
// them and answers as for an id that never existed; the audit log is the
// durable record of what a mutation did.
const (
	tasksExtension = "io.modelcontextprotocol/tasks"

	// taskRetention is how long a finished task's result stays available.
	taskRetention = time.Hour
	// taskPollInterval is how often a client is asked to look.
	taskPollInterval = 2 * time.Second
	// maxTasks bounds what is held. At the bound a call runs as a direct
	// one, which the extension allows a server to decide for any request.
	maxTasks = 64
)

// taskTools are the tools whose length the network decides.
var taskTools = map[string]bool{"corral_clone_repo": true, "corral_sync_repo": true}

// taskStatus is a task's state in the extension's words. input_required is
// missing: no task tool asks for anything.
type taskStatus string

const (
	taskWorking   taskStatus = "working"
	taskCompleted taskStatus = "completed"
	taskFailed    taskStatus = "failed"
	taskCancelled taskStatus = "cancelled"
)

// taskOutcome is the status a task ends in. A tool that refused or failed is
// still "completed", since its result says so and "failed" is reserved for
// protocol errors. A cancelled task whose work finished anyway reports that
// it finished: the clone is on disk, and "cancelled" would deny it.
func taskOutcome(cancelled, protocolError, toolError bool) taskStatus {
	switch {
	case cancelled && (protocolError || toolError):
		return taskCancelled
	case protocolError:
		return taskFailed
	default:
		return taskCompleted
	}
}

// taskInfo is the extension's Task object.
type taskInfo struct {
	TaskID        string     `json:"taskId"`
	Status        taskStatus `json:"status"`
	CreatedAt     string     `json:"createdAt"`
	LastUpdatedAt string     `json:"lastUpdatedAt"`
	// TTLMs counts from CreatedAt. Null, meaning unlimited, while the
	// task runs: how long it will take is what nobody knows.
	TTLMs          *int64 `json:"ttlMs"`
	PollIntervalMs int64  `json:"pollIntervalMs"`
}

// createTaskResult answers a tools/call that became a task.
type createTaskResult struct {
	mcp.ResultBase
	ResultType string `json:"resultType"`
	taskInfo
}

// getTaskResult answers tasks/get.
type getTaskResult struct {
	mcp.ResultBase
	ResultType string `json:"resultType"`
	taskInfo
	Result mcp.Result     `json:"result,omitempty"`
	Error  *jsonrpc.Error `json:"error,omitempty"`
}

// taskAck answers tasks/update and tasks/cancel.
type taskAck struct {
	mcp.ResultBase
	ResultType string `json:"resultType"`
}

// taskParams names a task. inputResponses, which only tasks/update carries,
// is not read: no task here has a request outstanding.
type taskParams struct {
	mcp.ParamsBase
	TaskID string `json:"taskId"`
}

// id is the task named, or none when the request came without params.
func (p *taskParams) id() string {
	if p == nil {
		return ""
	}
	return p.TaskID
}

// task is one call running, or finished and kept for its client.
type task struct {
	id        string
	created   time.Time
	updated   time.Time
	status    taskStatus
	cancelled bool
	stop      context.CancelFunc
	result    mcp.Result
	failure   *jsonrpc.Error
}

// info renders t for the wire.
func (t *task) info() taskInfo {
	i := taskInfo{
		TaskID:         t.id,
		Status:         t.status,
		CreatedAt:      t.created.UTC().Format(time.RFC3339Nano),
		LastUpdatedAt:  t.updated.UTC().Format(time.RFC3339Nano),
		PollIntervalMs: taskPollInterval.Milliseconds(),
	}
	if t.status != taskWorking {
		ttl := t.updated.Add(taskRetention).Sub(t.created).Milliseconds()
		i.TTLMs = &ttl
	}
	return i
}

// taskStore holds this process's tasks.
type taskStore struct {
	mu      sync.Mutex
	tasks   map[string]*task
	closed  bool
	running sync.WaitGroup
	now     func() time.Time
}

func newTaskStore() *taskStore {
	return &taskStore{tasks: map[string]*task{}, now: time.Now}
}

// taskExpired reports whether a task may be forgotten: it has ended, and its
// retention has run out. One still running never is.
func taskExpired(status taskStatus, sinceUpdate time.Duration) bool {
	return status != taskWorking && sinceUpdate >= taskRetention
}

// expireLocked forgets the tasks whose retention has run out.
func (ts *taskStore) expireLocked() {
	for id, t := range ts.tasks {
		if taskExpired(t.status, ts.now().Sub(t.updated)) {
			delete(ts.tasks, id)
		}
	}
}

// start runs work as a task and returns it as it stands at the outset, or
// false when the store is full or closing. The work keeps ctx's values but
// not its end: the request that asked for it is over once it is answered.
func (ts *taskStore) start(ctx context.Context, work func(context.Context) (mcp.Result, error)) (taskInfo, bool) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.expireLocked()
	if ts.closed || len(ts.tasks) >= maxTasks {
		return taskInfo{}, false
	}
	ctx, stop := context.WithCancel(context.WithoutCancel(ctx))
	now := ts.now()
	// rand.Text carries at least 128 bits, so an id cannot be guessed.
	t := &task{id: rand.Text(), created: now, updated: now, status: taskWorking, stop: stop}
	ts.tasks[t.id] = t
	ts.running.Add(1)
	go func() {
		defer ts.running.Done()
		defer stop()
		res, err := work(ctx)
		ts.finish(t, res, err)
	}()
	return t.info(), true
}

// finish records how t ended.
func (ts *taskStore) finish(t *task, res mcp.Result, err error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	call, _ := res.(*mcp.CallToolResult)
	t.status = taskOutcome(t.cancelled, err != nil, call != nil && call.IsError)
	t.updated = ts.now()
	switch t.status {
	case taskCompleted:
		t.result = res
	case taskFailed:
		t.failure = wireError(err)
	}
}

// wireError gives err the code it carries, or Internal error.
func wireError(err error) *jsonrpc.Error {
	var wire *jsonrpc.Error
	if errors.As(err, &wire) {
		return wire
	}
	return &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: err.Error()}
}

// findLocked returns the task named id, or the error for an unknown one.
func (ts *taskStore) findLocked(id string) (*task, error) {
	ts.expireLocked()
	t, ok := ts.tasks[id]
	if !ok {
		return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "unknown or expired taskId"}
	}
	return t, nil
}

// get answers tasks/get.
func (ts *taskStore) get(id string) (*getTaskResult, error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	t, err := ts.findLocked(id)
	if err != nil {
		return nil, err
	}
	return &getTaskResult{ResultType: "complete", taskInfo: t.info(), Result: t.result, Error: t.failure}, nil
}

// update answers tasks/update. A response to a request that is not
// outstanding is to be ignored, and here none ever is.
func (ts *taskStore) update(id string) (*taskAck, error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if _, err := ts.findLocked(id); err != nil {
		return nil, err
	}
	return &taskAck{ResultType: "complete"}, nil
}

// cancel answers tasks/cancel: it asks the work to stop, and leaves the
// status to say what came of that. A task that has ended stays as it ended.
func (ts *taskStore) cancel(id string) (*taskAck, error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	t, err := ts.findLocked(id)
	if err != nil {
		return nil, err
	}
	if t.status == taskWorking {
		t.cancelled = true
		t.stop()
	}
	return &taskAck{ResultType: "complete"}, nil
}

// close stops every task and waits until each has written its audit record.
// Nothing starts afterwards.
func (ts *taskStore) close() {
	ts.mu.Lock()
	ts.closed = true
	for _, t := range ts.tasks {
		if t.status == taskWorking {
			t.cancelled = true
			t.stop()
		}
	}
	ts.mu.Unlock()
	ts.running.Wait()
}

// declaresTasks reports whether a request says its client handles tasks. An
// older client has no such extension, whatever it names at initialize.
func declaresTasks(revision string, caps *mcp.ClientCapabilities) bool {
	if revision < statelessRevision || caps == nil {
		return false
	}
	_, ok := caps.Extensions[tasksExtension]
	return ok
}

// taskCaller is what both kinds of request tell about their client.
type taskCaller interface {
	ProtocolVersion() string
	ClientCapabilities() *mcp.ClientCapabilities
}

// taskMiddleware turns a long call into a task for a client that handles
// them, and refuses the task methods to one that does not say so.
func (s *Server) taskMiddleware() mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			caller, ok := req.(taskCaller)
			declared := ok && declaresTasks(caller.ProtocolVersion(), caller.ClientCapabilities())
			if taskMethods[method] && !declared {
				return nil, errTasksNotDeclared()
			}
			call, ok := req.(*mcp.CallToolRequest)
			if !ok || !declared || !taskTools[call.Params.Name] {
				return next(ctx, method, req)
			}
			info, started := s.tasks.start(ctx, func(ctx context.Context) (mcp.Result, error) {
				return next(ctx, method, req)
			})
			if !started {
				return next(ctx, method, req)
			}
			return &createTaskResult{ResultType: "task", taskInfo: info}, nil
		}
	}
}

// taskMethods are the extension's methods.
var taskMethods = map[string]bool{"tasks/get": true, "tasks/update": true, "tasks/cancel": true}

// errTasksNotDeclared refuses a task method to a client that did not name
// the extension among the capabilities of that very request.
func errTasksNotDeclared() error {
	// Marshalling a map of empty objects cannot fail.
	data, _ := json.Marshal(mcp.MissingRequiredClientCapabilityData{
		RequiredCapabilities: &mcp.ClientCapabilities{Extensions: map[string]any{tasksExtension: struct{}{}}},
	})
	return &jsonrpc.Error{
		Code:    mcp.CodeMissingRequiredClientCapabilities,
		Message: "this method needs the client capability " + tasksExtension,
		Data:    data,
	}
}

// serverCapabilities is what the server adds to what the SDK infers. Its
// value replaces the SDK's default, which advertises "logging": the server
// never emits notifications/message, and Logging is Deprecated in protocol
// 2026-07-28 (SEP-2577). Tools, resources and prompts are still inferred
// from what is registered. Tasks are named only where a tool can make one.
func serverCapabilities(opts ServerOptions) *mcp.ServerCapabilities {
	caps := &mcp.ServerCapabilities{}
	if opts.EnableMutations {
		caps.Extensions = map[string]any{tasksExtension: struct{}{}}
	}
	return caps
}

// registerTasks is indirected so a test can make it fail.
var registerTasks = (*Server).registerTaskMethods

// registerTaskMethods adds the extension's methods. AddReceivingCustomMethod
// fails for the name of a standard method, so an SDK that gains tasks of its
// own stops the server at startup rather than answering in two ways.
func (s *Server) registerTaskMethods() error {
	return errors.Join(
		mcp.AddReceivingCustomMethod(s.mcp, "tasks/get",
			func(_ context.Context, _ *mcp.ServerSession, p *taskParams) (*getTaskResult, error) {
				return s.tasks.get(p.id())
			}),
		mcp.AddReceivingCustomMethod(s.mcp, "tasks/update",
			func(_ context.Context, _ *mcp.ServerSession, p *taskParams) (*taskAck, error) {
				return s.tasks.update(p.id())
			}),
		mcp.AddReceivingCustomMethod(s.mcp, "tasks/cancel",
			func(_ context.Context, _ *mcp.ServerSession, p *taskParams) (*taskAck, error) {
				return s.tasks.cancel(p.id())
			}),
	)
}
