package native

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"maintainer-board/internal/ao"
)

func TestStorePersistenceAndLifecycle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "native_sessions.json")

	st, err := openSessionStore(path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	rec := SessionRecord{
		ID:           "01a215dd-f08e-7013-bdad-7bddb872957a",
		Harness:      "codex",
		ProjectID:    "volcano",
		CWD:          "/repo/volcano",
		DisplayName:  "PR #6291 review",
		ApprovalMode: "bypass-permissions",
	}
	if err := st.Upsert(rec); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	reloaded, err := openSessionStore(path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	got, ok := reloaded.Get(rec.ID)
	if !ok {
		t.Fatalf("expected persisted session %s", rec.ID)
	}
	if got.DisplayName != rec.DisplayName || got.CWD != rec.CWD {
		t.Fatalf("unexpected record: %+v", got)
	}

	if err := reloaded.Delete(rec.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, ok := reloaded.Get(rec.ID); ok {
		t.Fatalf("session should be deleted")
	}
}

func TestReadCodexRolloutAndPaging(t *testing.T) {
	home := t.TempDir()
	sid := "01a215dd-0000-7000-8000-000000000001"
	dir := filepath.Join(home, ".codex", "sessions", "2026", "11", "26")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "" +
		`{"timestamp":"2026-11-26T01:00:00Z","type":"session_meta","payload":{"id":"` + sid + `","cwd":"/repo/volcano"}}` + "\n" +
		`{"timestamp":"2026-11-26T01:00:01Z","type":"event_msg","payload":{"type":"user_message","message":"run unit tests"}}` + "\n" +
		`{"timestamp":"2026-11-26T01:00:02Z","type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"call-1","arguments":"{\"cmd\":\"go test ./...\"}"}}` + "\n" +
		`{"timestamp":"2026-11-26T01:00:02Z","type":"response_item","payload":{"type":"function_call_output","call_id":"call-1","output":"Chunk ID: 1\nOutput:\nok  pkg/scheduler 0.42s"}}` + "\n" +
		`{"timestamp":"2026-11-26T01:00:03Z","type":"event_msg","payload":{"type":"agent_message","message":"All tests passed."}}` + "\n"

	rolloutPath := filepath.Join(dir, "rollout-2026-11-26T01-00-00-"+sid+".jsonl")
	if err := os.WriteFile(rolloutPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	buf, err := readCodexRollout(home, sid)
	if err != nil {
		t.Fatalf("readCodexRollout: %v", err)
	}
	conv := buf.snapshot(sid, "codex", "native", "Test", ao.ConversationQuery{Limit: 50})
	if len(conv.Messages) != 2 {
		t.Fatalf("expected 2 messages, got %d: %+v", len(conv.Messages), conv.Messages)
	}
	if conv.Messages[0].Role != "user" || conv.Messages[0].Text != "run unit tests" {
		t.Fatalf("unexpected first message: %+v", conv.Messages[0])
	}
	if conv.Messages[1].Role != "assistant" || conv.Messages[1].Text != "All tests passed." {
		t.Fatalf("unexpected second message: %+v", conv.Messages[1])
	}
	if len(conv.Activities) != 1 || conv.Activities[0].ActivityKind != "command" {
		t.Fatalf("expected 1 command activity, got %+v", conv.Activities)
	}
	if string(conv.Activities[0].Detail) == "" || !strings.Contains(string(conv.Activities[0].Detail), "ok  pkg/scheduler 0.42s") {
		t.Fatalf("expected command output in activity detail, got %s", string(conv.Activities[0].Detail))
	}

	// Verify pagination returns the newest window and marks HasMoreBefore.
	paged := buf.snapshot(sid, "codex", "native", "Test", ao.ConversationQuery{Limit: 1})
	if len(paged.Messages) != 1 || paged.Messages[0].Text != "All tests passed." || !paged.HasMoreBefore {
		t.Fatalf("unexpected paged snapshot: %+v", paged)
	}
}

func TestReadCopilotEvents(t *testing.T) {
	home := t.TempDir()
	sid := "07081b91-0aee-421b-9d18-4d2a62ca81de"
	dir := filepath.Join(home, ".copilot", "session-state", sid)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "" +
		`{"type":"user.message","id":"u1","timestamp":"2026-11-26T01:00:01Z","data":{"content":"check PR 6291"}}` + "\n" +
		`{"type":"tool.execution_start","id":"t1","timestamp":"2026-11-26T01:00:02Z","data":{"toolCallId":"tc1","toolName":"bash","arguments":{"command":"gh pr view 6291"}}}` + "\n" +
		`{"type":"tool.execution_complete","id":"t2","timestamp":"2026-11-26T01:00:03Z","data":{"toolCallId":"tc1","success":true}}` + "\n" +
		`{"type":"assistant.message","id":"a1","timestamp":"2026-11-26T01:00:04Z","data":{"messageId":"m1","content":"Looks clean."}}` + "\n"

	if err := os.WriteFile(filepath.Join(dir, "events.jsonl"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	buf, err := readCopilotEvents(home, sid)
	if err != nil {
		t.Fatalf("readCopilotEvents: %v", err)
	}
	conv := buf.snapshot(sid, "copilot", "native", "PR", ao.ConversationQuery{})
	if len(conv.Messages) != 2 || len(conv.Activities) != 1 {
		t.Fatalf("expected 2 messages and 1 activity, got %d / %d", len(conv.Messages), len(conv.Activities))
	}
	if conv.Activities[0].Status != "completed" || conv.Activities[0].ActivityKind != "command" {
		t.Fatalf("unexpected activity: %+v", conv.Activities[0])
	}
}

func TestApprovalModeMappings(t *testing.T) {
	pol, sb, turnSB := codexApprovalSettings("bypass-permissions")
	if pol != "never" || sb != "danger-full-access" || turnSB["type"] != "dangerFullAccess" {
		t.Fatalf("unexpected codex yolo settings: %q %q %+v", pol, sb, turnSB)
	}
	if got := copilotAllowAllValue("bypass-permissions"); got != "on" {
		t.Fatalf("expected copilot allow_all=on, got %q", got)
	}
	if got := copilotAllowAllValue("auto"); got != "auto" {
		t.Fatalf("expected copilot allow_all=auto, got %q", got)
	}
	if got := copilotAllowAllValue("default"); got != "off" {
		t.Fatalf("expected copilot allow_all=off, got %q", got)
	}
}

func TestImportAndConversationFromLocalHistory(t *testing.T) {
	home := t.TempDir()
	dataDir := t.TempDir()
	repoDir := filepath.Join(t.TempDir(), "volcano")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}

	sid := "01a215dd-0000-7000-8000-000000000099"
	codexDir := filepath.Join(home, ".codex", "sessions", "2026", "11", "26")
	if err := os.MkdirAll(codexDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rollout := "" +
		`{"timestamp":"2026-11-26T02:00:00Z","type":"session_meta","payload":{"id":"` + sid + `","cwd":"` + repoDir + `"}}` + "\n" +
		`{"timestamp":"2026-11-26T02:00:01Z","type":"event_msg","payload":{"type":"user_message","message":"investigate scheduler race"}}` + "\n" +
		`{"timestamp":"2026-11-26T02:00:02Z","type":"event_msg","payload":{"type":"agent_message","message":"Found the lock ordering issue."}}` + "\n"
	if err := os.WriteFile(filepath.Join(codexDir, "rollout-2026-11-26T02-00-00-"+sid+".jsonl"), []byte(rollout), 0o600); err != nil {
		t.Fatal(err)
	}

	mgr, err := New(Config{
		DataDir:             dataDir,
		HomeDir:             home,
		Workspaces:          []string{repoDir},
		DefaultApprovalMode: "bypass-permissions",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer mgr.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cands, err := mgr.ImportCandidates(ctx)
	if err != nil {
		t.Fatalf("ImportCandidates: %v", err)
	}
	if len(cands) != 1 || cands[0].ProjectID != "volcano" {
		t.Fatalf("expected 1 candidate in project volcano, got %+v", cands)
	}

	res, err := mgr.Import(ctx, []string{cands[0].ID})
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if len(res) != 1 || res[0].Status != "imported" || res[0].SessionID != sid {
		t.Fatalf("unexpected import result: %+v", res)
	}

	sessions, err := mgr.ListSessions(ctx)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("ListSessions: %v %+v", err, sessions)
	}
	if sessions[0].ID != sid || sessions[0].NativeSessionID != sid || sessions[0].CWD != repoDir {
		t.Fatalf("unexpected session metadata: %+v", sessions[0])
	}

	conv, err := mgr.Conversation(ctx, sid, ao.ConversationQuery{})
	if err != nil {
		t.Fatalf("Conversation: %v", err)
	}
	if len(conv.Messages) != 2 || conv.Messages[1].Text != "Found the lock ordering issue." {
		t.Fatalf("unexpected conversation: %+v", conv)
	}
}

func TestResolveWorkspaceAcceptsDynamicDirectory(t *testing.T) {
	defaultDir := filepath.Join(t.TempDir(), "volcano")
	dynamicDir := filepath.Join(t.TempDir(), "kubernetes")
	if err := os.MkdirAll(defaultDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dynamicDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mgr, err := New(Config{
		DataDir:    t.TempDir(),
		HomeDir:    t.TempDir(),
		Workspaces: []string{defaultDir},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer mgr.Close()

	id, cwd := mgr.resolveWorkspace(dynamicDir)
	if id != "kubernetes" || cwd != dynamicDir {
		t.Fatalf("resolveWorkspace(dynamicDir) = (%q, %q), want (kubernetes, %q)", id, cwd, dynamicDir)
	}
	fallbackID, fallbackCWD := mgr.resolveWorkspace(filepath.Join(t.TempDir(), "does-not-exist"))
	if fallbackID != "volcano" || fallbackCWD != defaultDir {
		t.Fatalf("resolveWorkspace(missing) = (%q, %q), want (volcano, %q)", fallbackID, fallbackCWD, defaultDir)
	}
}

type fakeLiveController struct {
	mu      sync.Mutex
	id      string
	harness string
	state   string
	buf     *convBuffer
	emit    func(string, map[string]any)
	sent    []string
	closed  atomic.Bool
}

func (f *fakeLiveController) ID() string      { return f.id }
func (f *fakeLiveController) Harness() string { return f.harness }
func (f *fakeLiveController) State() (string, time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state, time.Now().UTC()
}
func (f *fakeLiveController) Conversation(title string, q ao.ConversationQuery) *ao.Conversation {
	return f.buf.snapshot(f.id, f.harness, "native", title, q)
}
func (f *fakeLiveController) Models() *ao.ConversationModels {
	return &ao.ConversationModels{}
}
func (f *fakeLiveController) UpdateSettings(s ao.ConversationTurnSettings) ao.ConversationSettings {
	return ao.ConversationSettings{}
}
func (f *fakeLiveController) SendMessage(_ context.Context, text, clientMsgID string) (*ao.SendResult, error) {
	f.mu.Lock()
	f.state = "active"
	f.sent = append(f.sent, text)
	f.mu.Unlock()
	f.buf.upsertMessage("", "user", text, "t1", clientMsgID, "", false)
	f.emit("session.updated", map[string]any{"sessionId": f.id})
	return &ao.SendResult{TurnID: "t1", State: "active"}, nil
}
func (f *fakeLiveController) finishTurn() {
	f.mu.Lock()
	f.state = "ready"
	f.mu.Unlock()
	f.emit("session.updated", map[string]any{"sessionId": f.id})
}
func (f *fakeLiveController) Interrupt(_ context.Context) error { return nil }
func (f *fakeLiveController) Close() error {
	f.closed.Store(true)
	f.mu.Lock()
	f.state = "exited"
	f.mu.Unlock()
	// Mirror real copilot/codex handleExit emitting session.updated on close.
	f.emit("session.updated", map[string]any{"sessionId": f.id})
	return nil
}

func writeCopilotEventsFile(t *testing.T, home, sid, content string, modTime time.Time) string {
	t.Helper()
	dir := filepath.Join(home, ".copilot", "session-state", sid)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "events.jsonl")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if !modTime.IsZero() {
		if err := os.Chtimes(p, modTime, modTime); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func TestTrailingDiskMetadataDoesNotTriggerReload(t *testing.T) {
	home := t.TempDir()
	repoDir := filepath.Join(t.TempDir(), "volcano")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sid := "11111111-1111-4111-8111-111111111111"
	t0 := time.Now().Add(-10 * time.Second).Truncate(time.Second)
	initial := "" +
		`{"type":"user.message","id":"u1","timestamp":"2026-11-26T01:00:01Z","data":{"content":"hello"}}` + "\n" +
		`{"type":"assistant.message","id":"a1","timestamp":"2026-11-26T01:00:02Z","data":{"messageId":"m1","content":"hi"}}` + "\n"
	writeCopilotEventsFile(t, home, sid, initial, t0)

	mgr, err := New(Config{
		DataDir:    t.TempDir(),
		HomeDir:    home,
		Workspaces: []string{repoDir},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer mgr.Close()

	var starts atomic.Int32
	var curCtrl *fakeLiveController
	mgr.controllerStarter = func(_ context.Context, harness, _, resumeID, _, _, _ string, initialBuf *convBuffer, emit func(string, map[string]any)) (liveController, error) {
		starts.Add(1)
		if initialBuf == nil {
			initialBuf = newConvBuffer()
		}
		curCtrl = &fakeLiveController{id: resumeID, harness: harness, state: "ready", buf: initialBuf, emit: emit}
		return curCtrl, nil
	}

	if err := mgr.store.Upsert(SessionRecord{ID: sid, Harness: "copilot", ProjectID: "volcano", CWD: repoDir}); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	if _, err := mgr.Resume(ctx, sid); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if starts.Load() != 1 {
		t.Fatalf("starts = %d, want 1", starts.Load())
	}

	// Simulate trailing non-user metadata flushed > 2s later by our own CLI.
	trailing := initial +
		`{"type":"session.usage_checkpoint","id":"c1","timestamp":"2026-11-26T01:00:08Z","data":{}}` + "\n" +
		`{"type":"session.model_change","id":"mc1","timestamp":"2026-11-26T01:00:09Z","data":{}}` + "\n"
	writeCopilotEventsFile(t, home, sid, trailing, t0.Add(5*time.Second))

	if _, err := mgr.Conversation(ctx, sid, ao.ConversationQuery{}); err != nil {
		t.Fatalf("Conversation: %v", err)
	}
	if _, err := mgr.SendMessage(ctx, sid, "second message", "client-2"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if starts.Load() != 1 {
		t.Fatalf("trailing metadata triggered unexpected controller restart: starts = %d", starts.Load())
	}
	if curCtrl.closed.Load() {
		t.Fatalf("controller should not have been closed")
	}
}

func TestReloadOnExternalTurnNeverFlashesNeedsResume(t *testing.T) {
	home := t.TempDir()
	repoDir := filepath.Join(t.TempDir(), "volcano")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sid := "22222222-2222-4222-8222-222222222222"
	t0 := time.Now().Add(-10 * time.Second).Truncate(time.Second)
	initial := "" +
		`{"type":"user.message","id":"u1","timestamp":"2026-11-26T01:00:01Z","data":{"content":"first"}}` + "\n" +
		`{"type":"assistant.message","id":"a1","timestamp":"2026-11-26T01:00:02Z","data":{"messageId":"m1","content":"done"}}` + "\n"
	writeCopilotEventsFile(t, home, sid, initial, t0)

	mgr, err := New(Config{
		DataDir:    t.TempDir(),
		HomeDir:    home,
		Workspaces: []string{repoDir},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer mgr.Close()

	var starts atomic.Int32
	reloadStarted := make(chan struct{})
	allowReload := make(chan struct{})
	failNext := atomic.Bool{}

	mgr.controllerStarter = func(_ context.Context, harness, _, resumeID, _, _, _ string, initialBuf *convBuffer, emit func(string, map[string]any)) (liveController, error) {
		n := starts.Add(1)
		if n == 2 {
			close(reloadStarted)
			<-allowReload
		}
		if failNext.Load() {
			return nil, errors.New("boom")
		}
		if initialBuf == nil {
			initialBuf = newConvBuffer()
		}
		return &fakeLiveController{id: resumeID, harness: harness, state: "ready", buf: initialBuf, emit: emit}, nil
	}

	if err := mgr.store.Upsert(SessionRecord{ID: sid, Harness: "copilot", ProjectID: "volcano", CWD: repoDir}); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	if _, err := mgr.Resume(ctx, sid); err != nil {
		t.Fatalf("Resume: %v", err)
	}

	// Simulate an external local terminal adding a new user turn to disk.
	withExternal := initial +
		`{"type":"user.message","id":"u2","timestamp":"2026-11-26T01:00:08Z","data":{"content":"continued in terminal"}}` + "\n" +
		`{"type":"assistant.message","id":"a2","timestamp":"2026-11-26T01:00:09Z","data":{"messageId":"m2","content":"terminal reply"}}` + "\n"
	writeCopilotEventsFile(t, home, sid, withExternal, t0.Add(5*time.Second))

	conv, err := mgr.Conversation(ctx, sid, ao.ConversationQuery{})
	if err != nil {
		t.Fatalf("Conversation: %v", err)
	}
	if len(conv.Messages) != 4 || conv.Messages[2].Text != "continued in terminal" {
		t.Fatalf("expected fresher disk transcript from Conversation, got %+v", conv.Messages)
	}

	// Subscribe to SSE events to verify the stale controller's Close() does not
	// emit a spurious session.updated while reloading.
	evCtx, cancelEv := context.WithCancel(ctx)
	defer cancelEv()
	evCh := make(chan ao.Event, 8)
	go func() {
		_ = mgr.Events(evCtx, "", func(ev ao.Event) {
			evCh <- ev
		})
	}()
	// Wait until the subscriber is registered before triggering the reload.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		mgr.evMu.Lock()
		n := len(mgr.evSubs)
		mgr.evMu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	sendDone := make(chan error, 1)
	go func() {
		_, err := mgr.SendMessage(ctx, sid, "back in web", "client-3")
		sendDone <- err
	}()

	<-reloadStarted

	// Mid-reload, the session must stay live-looking (NeedsResume == false).
	sessions, err := mgr.ListSessions(ctx)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("ListSessions mid-reload: %v %+v", err, sessions)
	}
	if sessions[0].NeedsResume {
		t.Fatalf("session flashed NeedsResume=true mid-reload: %+v", sessions[0])
	}
	select {
	case ev := <-evCh:
		t.Fatalf("unexpected SSE event from stale controller close mid-reload: %+v", ev)
	default:
	}

	close(allowReload)
	if err := <-sendDone; err != nil {
		t.Fatalf("SendMessage after reload: %v", err)
	}
	if starts.Load() != 2 {
		t.Fatalf("expected 2 controller starts, got %d", starts.Load())
	}

	// If a later restart fails (e.g., exited process cannot be respawned),
	// NeedsResume must revert to true once SendMessage returns an error.
	mgr.mu.Lock()
	entry := mgr.live[sid]
	mgr.mu.Unlock()
	entry.ctrl.(*fakeLiveController).finishTurn()
	_ = entry.ctrl.Close()
	failNext.Store(true)

	if _, err := mgr.SendMessage(ctx, sid, "will fail", "client-4"); err == nil {
		t.Fatalf("expected SendMessage error when restart fails")
	}
	sessions, err = mgr.ListSessions(ctx)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("ListSessions after failed restart: %v %+v", err, sessions)
	}
	if !sessions[0].NeedsResume {
		t.Fatalf("expected NeedsResume=true after failed restart, got %+v", sessions[0])
	}
}

type fakeRPC struct {
	mu      sync.Mutex
	alive   bool
	onCall  func(ctx context.Context, method string, params any, out any) error
	notifs  []string
}

func (f *fakeRPC) Call(ctx context.Context, method string, params any, out any) error {
	if f.onCall != nil {
		return f.onCall(ctx, method, params, out)
	}
	return nil
}
func (f *fakeRPC) Notify(method string, _ any) error {
	f.mu.Lock()
	f.notifs = append(f.notifs, method)
	f.mu.Unlock()
	return nil
}
func (f *fakeRPC) Alive() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.alive
}
func (f *fakeRPC) Close() error {
	f.mu.Lock()
	f.alive = false
	f.mu.Unlock()
	return nil
}

func TestCopilotQueuesMessagesWhileActiveAndClearsOnInterrupt(t *testing.T) {
	started := make(chan string, 4)
	release := make(chan struct{}, 4)
	var inFlight atomic.Int32
	var maxConcurrent atomic.Int32

	rpc := &fakeRPC{
		alive: true,
		onCall: func(_ context.Context, method string, params any, _ any) error {
			if method != "session/prompt" {
				return nil
			}
			cur := inFlight.Add(1)
			for {
				prev := maxConcurrent.Load()
				if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
					break
				}
			}
			defer inFlight.Add(-1)
			m := params.(map[string]any)
			prompt := m["prompt"].([]map[string]any)[0]["text"].(string)
			started <- prompt
			<-release
			return nil
		},
	}

	ctrl := &copilotController{
		id:    "cop-1",
		rpc:   rpc,
		buf:   newConvBuffer(),
		emit:  func(string, map[string]any) {},
		state: "ready",
	}

	ctx := context.Background()
	r1, err := ctrl.SendMessage(ctx, "first", "c1")
	if err != nil || r1.State != "active" {
		t.Fatalf("first SendMessage = %+v, %v", r1, err)
	}
	if got := <-started; got != "first" {
		t.Fatalf("started[0] = %q, want first", got)
	}

	r2, err := ctrl.SendMessage(ctx, "second", "c2")
	if err != nil || r2.State != "queued" {
		t.Fatalf("second SendMessage = %+v, %v", r2, err)
	}
	r3, err := ctrl.SendMessage(ctx, "third", "c3")
	if err != nil || r3.State != "queued" {
		t.Fatalf("third SendMessage = %+v, %v", r3, err)
	}

	// While Turn 1 is still active, queued prompts stay in QueuedMessages rather
	// than interleaving mid-turn in Messages.
	conv := ctrl.Conversation("Copilot", ao.ConversationQuery{})
	if len(conv.Messages) != 1 || conv.Messages[0].ClientMessageID != "c1" {
		t.Fatalf("unexpected active messages: %+v", conv.Messages)
	}
	if len(conv.QueuedMessages) != 2 || conv.QueuedMessages[0].ClientMessageID != "c2" || conv.QueuedMessages[1].ClientMessageID != "c3" {
		t.Fatalf("unexpected queued messages: %+v", conv.QueuedMessages)
	}

	// Release Turn 1 -> Turn 2 should run automatically in FIFO order and move
	// from QueuedMessages into Messages.
	release <- struct{}{}
	if got := <-started; got != "second" {
		t.Fatalf("started[1] = %q, want second", got)
	}
	conv = ctrl.Conversation("Copilot", ao.ConversationQuery{})
	if len(conv.Messages) != 2 || conv.Messages[1].ClientMessageID != "c2" || len(conv.QueuedMessages) != 1 || conv.QueuedMessages[0].ClientMessageID != "c3" {
		t.Fatalf("unexpected mid-drain state: msgs=%+v queued=%+v", conv.Messages, conv.QueuedMessages)
	}
	release <- struct{}{}
	if got := <-started; got != "third" {
		t.Fatalf("started[2] = %q, want third", got)
	}
	release <- struct{}{}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st, _ := ctrl.State(); st == "ready" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if st, _ := ctrl.State(); st != "ready" {
		t.Fatalf("expected ready after draining queue, got %q", st)
	}
	conv = ctrl.Conversation("Copilot", ao.ConversationQuery{})
	if len(conv.Messages) != 3 || len(conv.QueuedMessages) != 0 {
		t.Fatalf("after drain: msgs=%+v queued=%+v", conv.Messages, conv.QueuedMessages)
	}
	if maxConcurrent.Load() != 1 {
		t.Fatalf("max concurrent session/prompt calls = %d, want 1", maxConcurrent.Load())
	}

	// Interrupt must cancel the active turn and drop queued follow-ups.
	if _, err := ctrl.SendMessage(ctx, "fourth", "c4"); err != nil {
		t.Fatalf("fourth SendMessage: %v", err)
	}
	if got := <-started; got != "fourth" {
		t.Fatalf("started[3] = %q, want fourth", got)
	}
	if _, err := ctrl.SendMessage(ctx, "dropped", "c5"); err != nil {
		t.Fatalf("fifth SendMessage: %v", err)
	}
	if err := ctrl.Interrupt(ctx); err != nil {
		t.Fatalf("Interrupt: %v", err)
	}
	release <- struct{}{}

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st, _ := ctrl.State(); st == "ready" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	select {
	case extra := <-started:
		t.Fatalf("queued message %q ran after Interrupt", extra)
	default:
	}
}

func TestCodexSteersActiveTurnAndFallsBackToQueue(t *testing.T) {
	var mu sync.Mutex
	var calls []string
	var steerExpectedTurn string
	var steerClientID string
	steerErr := atomic.Bool{}
	queuedStarted := make(chan string, 2)
	turnSeq := 0

	rpc := &fakeRPC{alive: true}
	ctrl := &codexController{
		id:    "codex-thread-1",
		rpc:   rpc,
		buf:   newConvBuffer(),
		emit:  func(string, map[string]any) {},
		state: "ready",
	}

	rpc.onCall = func(_ context.Context, method string, params any, out any) error {
		mu.Lock()
		calls = append(calls, method)
		mu.Unlock()
		switch method {
		case "turn/start":
			turnSeq++
			tid := "turn-" + string(rune('0'+turnSeq))
			m := params.(map[string]any)
			txt := m["input"].([]map[string]any)[0]["text"].(string)
			b, _ := json.Marshal(map[string]any{"turn": map[string]any{"id": tid, "status": "inProgress"}})
			_ = json.Unmarshal(b, out)
			if turnSeq >= 2 {
				queuedStarted <- txt
			}
			return nil
		case "turn/steer":
			m := params.(map[string]any)
			mu.Lock()
			steerExpectedTurn = m["expectedTurnId"].(string)
			if cid, ok := m["clientUserMessageId"].(string); ok {
				steerClientID = cid
			}
			mu.Unlock()
			if steerErr.Load() {
				return errors.New("cannot steer active turn")
			}
			b, _ := json.Marshal(map[string]any{"turnId": m["expectedTurnId"]})
			_ = json.Unmarshal(b, out)
			return nil
		}
		return nil
	}

	ctx := context.Background()
	r1, err := ctrl.SendMessage(ctx, "initial prompt", "m1")
	if err != nil || r1.TurnID != "turn-1" || r1.State != "active" {
		t.Fatalf("first SendMessage = %+v, %v", r1, err)
	}

	// Mid-turn follow-up should invoke native turn/steer, mark the message as
	// steered, and preserve the initial user message.
	r2, err := ctrl.SendMessage(ctx, "steer supplement", "m2")
	if err != nil || r2.TurnID != "turn-1" || r2.State != "steered" {
		t.Fatalf("steer SendMessage = %+v, %v", r2, err)
	}
	mu.Lock()
	gotTurn, gotCID := steerExpectedTurn, steerClientID
	mu.Unlock()
	if gotTurn != "turn-1" || gotCID != "m2" {
		t.Fatalf("turn/steer params = (%q, %q), want (turn-1, m2)", gotTurn, gotCID)
	}

	// Non-steerable active turn should queue and start automatically on turn/completed.
	steerErr.Store(true)
	r3, err := ctrl.SendMessage(ctx, "queued after compact", "m3")
	if err != nil || r3.State != "queued" {
		t.Fatalf("queued SendMessage = %+v, %v", r3, err)
	}

	conv := ctrl.Conversation("Codex", ao.ConversationQuery{})
	if len(conv.Messages) != 2 ||
		conv.Messages[0].Text != "initial prompt" ||
		conv.Messages[1].Text != "steer supplement" ||
		!conv.Messages[1].Steered {
		t.Fatalf("unexpected conversation messages: %+v", conv.Messages)
	}
	if len(conv.QueuedMessages) != 1 || conv.QueuedMessages[0].Text != "queued after compact" {
		t.Fatalf("unexpected queued messages: %+v", conv.QueuedMessages)
	}

	// Simulate turn/completed -> queued prompt starts via turn/start automatically
	// and moves from QueuedMessages into Messages.
	ctrl.handleNotify("turn/completed", json.RawMessage(`{"turn":{"id":"turn-1"}}`))
	select {
	case txt := <-queuedStarted:
		if txt != "queued after compact" {
			t.Fatalf("queued turn text = %q, want queued after compact", txt)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for queued Codex turn to start")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		conv = ctrl.Conversation("Codex", ao.ConversationQuery{})
		if len(conv.Messages) == 3 && len(conv.QueuedMessages) == 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if len(conv.Messages) != 3 || conv.Messages[2].Text != "queued after compact" || len(conv.QueuedMessages) != 0 {
		t.Fatalf("after queued turn start: msgs=%+v queued=%+v", conv.Messages, conv.QueuedMessages)
	}

	// Wait for activeTurnID to become turn-2, then finish turn-2 cleanly.
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		ctrl.mu.Lock()
		tid := ctrl.activeTurnID
		ctrl.mu.Unlock()
		if tid == "turn-2" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	ctrl.handleNotify("turn/completed", json.RawMessage(`{"turn":{"id":"turn-2"}}`))
	if st, _ := ctrl.State(); st != "ready" {
		t.Fatalf("expected ready after turn-2 completion, got %q", st)
	}
}

