package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/lllhr94/clio-go/internal/credentials"
	"github.com/lllhr94/clio-go/internal/session"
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
	args := []string{"send", "--mock", path, "demo", "r", "你好"}
	first := call(args...)
	var turn session.Turn
	if err := json.Unmarshal([]byte(first), &turn); err != nil || turn.Reply != "收到：你好" || turn.Status != session.Completed {
		t.Fatalf("reply: %+v %v", turn, err)
	}
	if again := call(args...); again != first {
		t.Fatalf("replay differs: %s", again)
	}
	if got := call("result", path, "demo", "r"); got != first {
		t.Fatalf("request lookup differs: %s", got)
	}
	var snap session.Snapshot
	if err := json.Unmarshal([]byte(call("show", path, "demo")), &snap); err != nil || snap.LastSeq != 3 || len(snap.Turns) != 1 || snap.Turns[0] != turn {
		t.Fatalf("snapshot: %+v %v", snap, err)
	}
	call("events", path, "demo", "1")
	d := json.NewDecoder(&out)
	for i, want := range []string{"收到：你好", ""} {
		var e session.Event
		if err := d.Decode(&e); err != nil || e.Seq != int64(i+2) || e.Text != want {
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
	openVault := func(id string) credentials.Store {
		if vaults[id] == nil {
			vaults[id] = new(memoryVault)
		}
		return vaults[id]
	}
	input := "fixture-only-unique-value"
	var out bytes.Buffer
	line := func() ([]byte, error) { return []byte(input + "\r\n"), nil }
	runTest := func(args ...string) error { return runNode(t.Context(), args, &out, openVault, line) }
	if err := runTest("key-set", first, input); err == nil || bytes.Contains([]byte(err.Error()), []byte(input)) {
		t.Fatal("accepted or echoed key argument")
	}
	if err := runTest("key-set", first); err != nil {
		t.Fatal(err)
	}
	if len(vaults) != 1 || out.Len() != 0 {
		t.Fatal("unexpected key entry output or namespace")
	}
	var original *memoryVault
	for _, v := range vaults {
		original = v
	}
	if string(original.key) != input {
		t.Fatal("stdin key mismatch")
	}
	if err := runTest("send", second, "one", "r", "你好"); err == nil || !bytes.Contains([]byte(err.Error()), []byte("还没有录入")) {
		t.Fatal("second node used the first node's key")
	}
	if len(vaults) != 2 {
		t.Fatal("node namespace reused")
	}
	input = "fixture-only-rotated"
	if err := runTest("key-set", first); err != nil || string(original.key) != input {
		t.Fatal("rotation did not update original node")
	}
	for _, bad := range []string{"", "bad\nkey", "bad key"} {
		input = bad
		if err := runTest("key-set", first); err == nil || string(original.key) != "fixture-only-rotated" {
			t.Fatal("invalid input replaced credential")
		}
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
