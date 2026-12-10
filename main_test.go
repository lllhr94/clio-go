package main

import (
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func TestInlineChartOpensBoardAndReturnsToReply(t *testing.T) {
	app := newReadingProbe()
	window := ui.NewTester(app.view, 800, 700)
	if err := window.Click("展开画布"); err != nil {
		t.Fatal(err)
	}
	if !app.boardOpen.Peek() {
		t.Fatal("inline chart did not open the board")
	}
	app.selected.Set(4)
	if err := window.Click("返回正文"); err != nil {
		t.Fatal(err)
	}
	if app.boardOpen.Peek() || app.selected.Peek() != 4 {
		t.Fatal("returning to the reply lost the chart selection")
	}
	if err := window.Click("展开画布"); err != nil {
		t.Fatalf("inline chart unavailable after returning: %v", err)
	}
}

func TestReplayPreservesUTF8AndCompletes(t *testing.T) {
	app := newReadingProbe()
	app.complete.Set(false)
	for app.stream(ui.Frame{Delta: 70 * time.Millisecond}) {
		if !utf8.ValidString(app.reply.Peek()) {
			t.Fatal("stream split a UTF-8 character")
		}
	}
	if !app.complete.Peek() || app.reply.Peek() != string(app.sample) {
		t.Fatal("stream did not produce the complete reply")
	}
}
