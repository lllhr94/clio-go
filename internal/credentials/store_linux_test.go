package credentials

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"golang.org/x/sys/unix"
)

func TestLinuxModelKeysArePrivateAndSeparate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	const unrelated = "# keep this comment\nOTHER_SETTING=literal\n"
	if err := os.WriteFile(path, []byte(unrelated), 0600); err != nil {
		t.Fatal(err)
	}
	ids := []struct{ node, service string }{{"one", "first"}, {"one", "second"}, {"two", "first"}}
	var writers sync.WaitGroup
	for i, id := range ids {
		writers.Go(func() {
			key := ModelKey{Provider: "openai-compatible", Origin: "https://example.invalid:443", Key: fmt.Appendf(nil, "fixture-%d", i)}
			if err := key.Save(Open(dir, id.node, id.service)); err != nil {
				t.Error(err)
			}
		})
	}
	writers.Wait()
	for i, id := range ids {
		key, err := LoadModelKey(Open(dir, id.node, id.service), id.service)
		if err != nil || !bytes.Equal(key.Key, fmt.Appendf(nil, "fixture-%d", i)) || key.Origin != "https://example.invalid:443" {
			t.Fatal("key or binding crossed a node or service boundary", err)
		}
	}
	updated := ModelKey{Provider: "openai-compatible", Origin: "https://other.invalid:443", Key: []byte("fixture-rotated")}
	first := Open(dir, "one", "first")
	if err := updated.Save(first); err != nil {
		t.Fatal(err)
	}
	got, err := LoadModelKey(first, "first")
	if err != nil || got.Origin != updated.Origin || !bytes.Equal(got.Key, updated.Key) {
		t.Fatal("rotation did not update the complete record", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode() != 0600 {
		t.Fatal(".env is not private", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(data, []byte(unrelated)) {
		t.Fatal("unrelated .env contents changed", err)
	}
	if _, err := Open(dir, "unknown", "first").Load(); !errors.Is(err, ErrMissing) {
		t.Fatal("unknown node can load the key", err)
	}
}

func TestLinuxRejectsUnsafeEnv(t *testing.T) {
	for _, variant := range []string{"0644 file", "0700 file", "symlink", "fifo"} {
		t.Run(variant, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, ".env")
			var err error
			switch variant {
			case "symlink":
				other := filepath.Join(dir, "target")
				if err := os.WriteFile(other, []byte("fixture-untouched"), 0600); err != nil {
					t.Fatal(err)
				}
				err = os.Symlink(other, path)
			case "fifo":
				err = unix.Mkfifo(path, 0600)
			default:
				if err := os.WriteFile(path, []byte("fixture-untouched"), 0600); err != nil {
					t.Fatal(err)
				}
				mode := os.FileMode(0644)
				if variant == "0700 file" {
					mode = 0700
				}
				err = os.Chmod(path, mode)
			}
			if err != nil {
				t.Fatal(err)
			}
			vault := Open(dir, "node", "service")
			if _, err := vault.Load(); !errors.Is(err, ErrUnsafeFile) {
				t.Fatal("unsafe .env was read", err)
			}
			if err := vault.Save([]byte("fixture-new")); !errors.Is(err, ErrUnsafeFile) {
				t.Fatal("unsafe .env was overwritten", err)
			}
		})
	}
}
