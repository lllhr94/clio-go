package main

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestApprovalSurvivesProcessKill(t *testing.T) {
	buildCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	binary := filepath.Join(t.TempDir(), "pi-approval.exe")
	if output, err := exec.CommandContext(buildCtx, "go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}

	const pending = `pending: note-1 record_note text="hello from the probe" (approve/deny)`
	for _, tc := range []struct {
		decision string
		reply    string
		note     sql.NullString
	}{
		{"approve", "recorded: hello from the probe", sql.NullString{String: "hello from the probe", Valid: true}},
		{"deny", "denied: user denied approval", sql.NullString{}},
	} {
		t.Run(tc.decision, func(t *testing.T) {
			dbPath := filepath.Join(t.TempDir(), "approval.db")
			started := launch(t, binary, "start", dbPath)
			started.expect(t, pending)
			checkStoredOutcome(t, dbPath, sql.NullString{}, sql.NullString{})
			if err := started.cmd.Process.Kill(); err != nil {
				t.Fatalf("kill waiting process: %v", err)
			}
			if err := started.wait(); err == nil {
				t.Fatal("killed process exited successfully")
			}

			reopened := launch(t, binary, "resume", dbPath)
			reopened.expect(t, pending)
			checkStoredOutcome(t, dbPath, sql.NullString{}, sql.NullString{})
			if _, err := io.WriteString(reopened.input, tc.decision+"\n"); err != nil {
				t.Fatal(err)
			}
			reopened.expect(t, tc.reply)
			if err := reopened.wait(); err != nil {
				t.Fatalf("resume: %v: %s", err, reopened.stderr.String())
			}
			checkStoredOutcome(t, dbPath, sql.NullString{String: tc.decision, Valid: true}, tc.note)

			finished := launch(t, binary, "resume", dbPath)
			finished.expect(t, tc.reply)
			if err := finished.wait(); err != nil {
				t.Fatalf("reopen finished turn: %v: %s", err, finished.stderr.String())
			}
		})
	}
}

func checkStoredOutcome(t *testing.T, dbPath string, decision, note sql.NullString) {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var gotDecision, gotNote sql.NullString
	if err := db.QueryRow("SELECT decision, note FROM turn WHERE id = 1").Scan(&gotDecision, &gotNote); err != nil {
		t.Fatal(err)
	}
	if gotDecision != decision || gotNote != note {
		t.Fatalf("stored decision and tool effect = %v, %v; want %v, %v", gotDecision, gotNote, decision, note)
	}
}

type cliProcess struct {
	cmd    *exec.Cmd
	input  io.WriteCloser
	output *bufio.Reader
	stderr bytes.Buffer
	waited bool
}

func launch(t *testing.T, binary, command, dbPath string) *cliProcess {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	p := &cliProcess{cmd: exec.CommandContext(ctx, binary, command, dbPath)}
	var err error
	p.input, err = p.cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.input.Close() })
	stdout, err := p.cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	p.output = bufio.NewReader(stdout)
	p.cmd.Stderr = &p.stderr
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if !p.waited {
			_ = p.cmd.Process.Kill()
			_ = p.wait()
		}
	})
	return p
}

func (p *cliProcess) expect(t *testing.T, want string) {
	t.Helper()
	line, err := p.output.ReadString('\n')
	if err != nil {
		_ = p.wait()
		t.Fatalf("waiting for %q: %v: %s", want, err, p.stderr.String())
	}
	got := strings.TrimRight(line, "\r\n")
	if got != want {
		t.Fatalf("CLI printed %q, want %q", got, want)
	}
	t.Logf("%s: %s", p.cmd.Args[1], got)
}

func (p *cliProcess) wait() error {
	p.waited = true
	return p.cmd.Wait()
}
