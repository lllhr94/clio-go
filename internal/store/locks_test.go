package store

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gofrs/flock"
	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/session"
)

func TestSessionOwnershipSurvivesPathChanges(t *testing.T) {
	const childDB = "CLIO_LOCK_TEST_CHILD_DB"
	first := session.Command{SessionID: "one", RequestID: "original", Prompt: "question"}
	if path := os.Getenv(childDB); path != "" {
		db := openDB(t, path)
		engine := engineFunc(func(_ context.Context, _ []agent.Exchange, _ string, emit func(string) error) error {
			if err := emit("part"); err != nil {
				return err
			}
			fmt.Fprintln(os.Stdout, "running")
			if _, err := io.ReadFull(os.Stdin, make([]byte, 1)); err != nil {
				return err
			}
			return emit(" done")
		})
		turn, err := session.Send(t.Context(), db, engine, first)
		if err != nil || turn.Status != session.Completed || turn.Reply != "part done" {
			t.Fatalf("owner could not finish: %+v %v", turn, err)
		}
		return
	}
	for _, change := range []string{"hard-link", "rename-lock", "unlink-lock"} {
		t.Run(change, func(t *testing.T) {
			if change != "hard-link" && runtime.GOOS != "linux" {
				t.Skip("this regression exercises Linux lock-file semantics")
			}
			dir := t.TempDir()
			switch runtime.GOOS {
			case "windows":
				t.Setenv("APPDATA", dir)
			case "darwin", "ios":
				t.Setenv("HOME", dir)
			default:
				t.Setenv("XDG_CONFIG_HOME", dir)
			}
			path := filepath.Join(dir, "owner.db")
			// Checkpoint the schema before the child writes the active turn to WAL.
			if err := openDB(t, path).Close(); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSessionOwnershipSurvivesPathChanges$")
			child.Env = append(os.Environ(), childDB+"="+path)
			in, err := child.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			defer in.Close()
			out, err := child.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := child.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if child.ProcessState == nil {
					child.Process.Kill()
					child.Wait()
				}
			}()
			scanner := bufio.NewScanner(out)
			if !scanner.Scan() || scanner.Text() != "running" {
				t.Fatalf("owner did not start: %q %v", scanner.Text(), scanner.Err())
			}
			waitForReply(t, ctx, openDB(t, path), "part")

			alias := path
			if change == "hard-link" {
				alias = filepath.Join(dir, "alias.db")
				if err := os.Link(path, alias); err != nil {
					t.Fatal(err)
				}
			} else {
				matches, err := filepath.Glob(filepath.Join(dir, "clio-go", "store-locks", "*", "*", "owner.lock"))
				if err != nil || len(matches) != 1 {
					t.Fatalf("expected one active lock file, got %v, error %v", matches, err)
				}
				if change == "rename-lock" {
					err = os.Rename(matches[0], matches[0]+".moved")
				} else {
					err = os.Remove(matches[0])
				}
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(matches[0], nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}

			other := openDB(t, alias)
			second := session.Command{SessionID: first.SessionID, RequestID: "contender", Prompt: "try again"}
			calls := 0
			engine := engineFunc(func(_ context.Context, _ []agent.Exchange, _ string, emit func(string) error) error {
				calls++
				return emit("next")
			})
			turn, err := session.Send(ctx, other, engine, second)
			if err != nil || turn.Status != session.Busy || calls != 0 {
				t.Fatalf("second turn could run during the first: %+v, calls %d, error %v", turn, calls, err)
			}
			running, err := other.Result(ctx, first.SessionID, first.RequestID)
			if err != nil || running.Status != session.Active || running.Reply != "part" {
				t.Fatalf("the active turn changed: %+v %v", running, err)
			}
			if _, err := in.Write([]byte{'!'}); err != nil {
				t.Fatal(err)
			}
			var log []string
			for scanner.Scan() {
				log = append(log, scanner.Text())
			}
			if err := scanner.Err(); err != nil {
				t.Fatal(err)
			}
			if err := child.Wait(); err != nil {
				t.Fatalf("owner did not finish: %v: %s", err, strings.Join(log, "\n"))
			}
			finished, err := other.Result(ctx, first.SessionID, first.RequestID)
			if err != nil || finished.Status != session.Completed || finished.Reply != "part done" {
				t.Fatalf("owner's result was lost: %+v %v", finished, err)
			}
			second.RequestID = "after-release"
			turn, err = session.Send(ctx, other, engine, second)
			if err != nil || turn.Status != session.Completed || calls != 1 {
				t.Fatalf("ownership was not released: %+v, calls %d, error %v", turn, calls, err)
			}
		})
	}
}

func TestSessionLockRechecksReplacedEntry(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux permits replacing an open lock file")
	}
	path := filepath.Join(t.TempDir(), "owner.lock")
	lock := flock.New(path)
	defer lock.Close()
	renamed := false
	owned, err := tryStableLock(t.Context(), lock, func() (bool, error) {
		ok, err := lock.TryLock()
		if err != nil || !ok || renamed {
			return ok, err
		}
		renamed = true
		return true, os.Rename(path, path+".moved")
	})
	if err != nil || !owned {
		t.Fatalf("acquire after rename: %t %v", owned, err)
	}
	current, old := flock.New(path), flock.New(path+".moved")
	defer current.Close()
	defer old.Close()
	if ok, err := current.TryLock(); err != nil || ok {
		t.Fatalf("current directory entry is unlocked: %t %v", ok, err)
	}
	if ok, err := old.TryLock(); err != nil || !ok {
		t.Fatalf("replaced directory entry still locked: %t %v", ok, err)
	}
}
