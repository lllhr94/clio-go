package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/credentials"
	"github.com/lllhr94/clio-go/internal/session"
	"github.com/lllhr94/clio-go/internal/store"
)

// Every CLI invocation opens and closes its own node database.
func TestMockSendReopenAndReplay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "模拟 #1.db")
	var out bytes.Buffer
	call := func(args ...string) string {
		t.Helper()
		out.Reset()
		if err := run(t.Context(), args, &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	args := []string{"send", "--mock", "--timezone", "Asia/Shanghai", path, "demo", "r", "你好"}
	first := call(args...)
	var turn session.Turn
	if err := json.Unmarshal([]byte(first), &turn); err != nil || turn.Reply != "收到：你好" ||
		turn.Status != session.Completed || turn.StartedAtMS == nil || turn.TimeZone != "Asia/Shanghai" {
		t.Fatalf("reply: %+v %v", turn, err)
	}
	if again := call(args...); again != first {
		t.Fatalf("replay differs: %s", again)
	}
	if got := call("result", path, "demo", "r"); got != first {
		t.Fatalf("request lookup differs: %s", got)
	}
	var snap session.Snapshot
	if err := json.Unmarshal([]byte(call("show", path, "demo")), &snap); err != nil || snap.LastSeq != 3 || len(snap.Turns) != 1 || !reflect.DeepEqual(snap.Turns[0], turn) {
		t.Fatalf("snapshot: %+v %v", snap, err)
	}
	call("events", path, "demo", "1")
	d := json.NewDecoder(&out)
	for i, want := range []string{"收到：你好", ""} {
		var e session.Event
		if err := d.Decode(&e); err != nil || e.Seq != int64(i+2) || e.Text != want || e.CreatedAtMS == nil {
			t.Fatalf("event %d: %+v %v", i, e, err)
		}
	}
	if d.More() {
		t.Fatal("extra replay events")
	}
	saved := filepath.Join(t.TempDir(), "snapshot.json")
	if err := os.WriteFile(saved, []byte(call("show", path, "demo")), 0600); err != nil {
		t.Fatal(err)
	}
	call("send", "--mock", path, "demo", "r-2", "再见")
	updated := call("show", path, "demo", saved)
	if full := call("show", path, "demo"); updated != full {
		t.Fatalf("client catch-up differs from snapshot: %s", updated)
	}
}

func TestStopCommand(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "node.db")
	db, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cmd := session.Command{SessionID: "s", RequestID: "r", Prompt: "hello"}
	_, release, err := db.Claim(ctx, cmd)
	if err != nil || release == nil {
		t.Fatalf("claim: %v", err)
	}
	defer release()
	stop := func(want session.Status) {
		t.Helper()
		var out bytes.Buffer
		if err := run(ctx, []string{"stop", path, cmd.SessionID, cmd.RequestID}, &out); err != nil {
			t.Fatal(err)
		}
		var turn session.Turn
		if err := json.Unmarshal(out.Bytes(), &turn); err != nil || turn.Status != want || turn.RequestID != cmd.RequestID {
			t.Fatalf("stop output: %s, %v", out.String(), err)
		}
	}
	stop(session.Active)
	turn, err := db.Finish(ctx, cmd, session.Completed, "")
	if err != nil || turn.Status != session.Interrupted || turn.Detail != session.ErrStopped.Error() {
		t.Fatalf("stop was not saved: %+v, %v", turn, err)
	}
	stop(session.Interrupted)
}

type memoryVault struct{ key []byte }

func (v *memoryVault) Load() ([]byte, error) {
	if len(v.key) == 0 {
		return nil, credentials.ErrMissing
	}
	return bytes.Clone(v.key), nil
}
func (v *memoryVault) Save(key []byte) error { v.key = bytes.Clone(key); return nil }

func TestKeyEntryIsLocalToNode(t *testing.T) {
	dir := t.TempDir()
	first, second := filepath.Join(dir, "one.db"), filepath.Join(dir, "two.db")
	vaults := map[string]*memoryVault{}
	openVault := func(_, id, instance string) credentials.Store {
		id += "/" + instance
		if vaults[id] == nil {
			vaults[id] = new(memoryVault)
		}
		return vaults[id]
	}
	input := "fixture-only-unique-value"
	var out bytes.Buffer
	line := func() ([]byte, error) { return []byte(input + "\r\n"), nil }
	runTest := func(args ...string) error { return runNode(t.Context(), args, &out, openVault, line) }
	if err := runTest("key-set", first, "openai", "openai", input); err == nil || bytes.Contains([]byte(err.Error()), []byte(input)) {
		t.Fatal("accepted or echoed key argument")
	}
	if err := runTest("key-set", first, "openai", "openai"); err != nil {
		t.Fatal(err)
	}
	if len(vaults) != 1 || out.Len() != 0 {
		t.Fatal("unexpected key entry output or namespace")
	}
	var original *memoryVault
	for _, v := range vaults {
		original = v
	}
	assertKey := func(want string) {
		t.Helper()
		record, err := credentials.LoadModelKey(original, "openai")
		if err != nil || !bytes.Equal(record.Key, []byte(want)) || record.Origin != "https://api.openai.com:443" {
			t.Fatal("bad saved credential", err)
		}
	}
	assertKey(input)
	if err := runTest("send", first, "one", "unset", "你好"); !errors.Is(err, agent.ErrNoService) {
		t.Fatal("send selected a service by default", err)
	}
	if err := runTest("send", "--service", "openai", "--model", "gpt-5.4-mini", second, "one", "r", "你好"); err == nil || err.Error() != agent.ErrNoKey.Error() {
		t.Fatal("second node used the first node's key")
	}
	if err := runTest("send", "--service", "other", "--model", "gpt-5.4-mini", first, "one", "other", "你好"); err == nil || err.Error() != agent.ErrNoKey.Error() {
		t.Fatal("other service used the OpenAI key")
	}
	if len(vaults) != 3 {
		t.Fatal("node or service namespace reused")
	}
	input = "fixture-only-rotated"
	if err := runTest("key-set", first, "openai", "openai"); err != nil {
		t.Fatal("rotation did not update original node")
	}
	assertKey(input)
	for _, bad := range []string{"", "bad\nkey", "bad key", "[REDACTED]", "****"} {
		input = bad
		if err := runTest("key-set", first, "openai", "openai"); err == nil {
			t.Fatal("invalid input replaced credential")
		}
		assertKey("fixture-only-rotated")
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil || bytes.Contains(b, []byte("fixture-only")) {
			t.Fatal("credential in node files", err)
		}
	}
	if bytes.Contains(out.Bytes(), []byte("fixture-only")) {
		t.Fatal("credential in CLI output")
	}
}

func TestCLISendsWithSelectedServiceAndModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/compatible/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer fixture-local" {
			t.Error("unexpected address or credential")
		}
		var payload struct{ Model string }
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Model != "model-from-specialty" {
			t.Error("selected model was not sent", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"choices":[{"index":0,"delta":{"content":"已收到"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	var out bytes.Buffer
	path := filepath.Join(t.TempDir(), "node.db")
	v := new(memoryVault)
	call := func(args ...string) error {
		return runNode(t.Context(), args, &out, func(dir, _, instance string) credentials.Store {
			if dir != filepath.Dir(path) || instance != "mine" {
				t.Error("wrong node data directory or instance")
			}
			return v
		}, func() ([]byte, error) { return []byte("fixture-local"), nil })
	}
	if err := call("key-set", path, "mine", "openai-compatible", server.URL+"/compatible/v1"); err != nil {
		t.Fatal(err)
	}
	if err := call("send", "--service", "mine", "--model", "model-from-specialty", path, "demo", "one", "你好"); err != nil {
		t.Fatal(err)
	}
	var turn session.Turn
	if err := json.NewDecoder(&out).Decode(&turn); err != nil || turn.Status != session.Completed || turn.Reply != "已收到" {
		t.Fatal("unexpected turn result", err)
	}
}
