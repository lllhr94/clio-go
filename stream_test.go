package main

import (
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// tableColumns are the columns of the sample's wide table, left to right.
var tableColumns = strings.Fields("日期 起读 读完 时长 看过页 摘句 页码 光线 打扰 状态")

// measureColumns finds the wide table's ten header cells on the page, and
// false while the table is not written yet. Their boxes give each column's
// x and width.
func measureColumns(window *ui.Tester) ([]ui.Rect, bool) {
	cols := make([]ui.Rect, len(tableColumns))
	for i, name := range tableColumns {
		r, ok := window.Find(name)
		if !ok || r.W <= 0 || r.H <= 0 {
			return nil, false
		}
		cols[i] = r
	}
	return cols, true
}

// tableBox returns the table's box from its columns and rows. The rows'
// boxes are clipped by the window, but their Y is where they were laid out,
// so the box reaches as far as the last row plus one row's height. It is
// false until the first row below the header is written.
func tableBox(window *ui.Tester, cols []ui.Rect) (ui.Rect, bool) {
	headerH := cols[0].H
	top, bottom := cols[0].Y, cols[0].Y+headerH
	rows := 0
	for _, a := range window.AccessAll() {
		if a.Role != ui.RoleRow {
			continue
		}
		rows++
		bottom = max(bottom, a.Bounds.Y+max(a.Bounds.H, headerH))
	}
	if rows < 2 {
		// Only the header row shows so far.
		return ui.Rect{}, false
	}
	last := cols[len(cols)-1]
	return ui.Rect{X: cols[0].X, Y: top, W: last.X + last.W - cols[0].X, H: bottom - top}, true
}

// visibleRunes counts the characters the reply shows in a frame, as the
// accessibility tree reports them: the text nodes of its paragraphs, code
// and table cells that are revealed. It is a proxy for what a reader sees,
// used to measure the rhythm of the stream.
func visibleRunes(window *ui.Tester) int {
	n := 0
	for _, a := range window.AccessAll() {
		if a.Role == ui.RoleText {
			n += utf8.RuneCountInString(a.Name)
		}
	}
	return n
}

// disjoint reports whether a and b, boxes of the page, do not overlap.
func disjoint(a, b ui.Rect) bool {
	return a.Y+a.H <= b.Y+0.5 || b.Y+b.H <= a.Y+0.5 ||
		a.X+a.W <= b.X+0.5 || b.X+b.W <= a.X+0.5
}

// logPace writes what the rhythm did: how many frames added text, how many
// added none, and how many runes a frame added at most, at the 95th
// percentile, and at the median.
func logPace(t *testing.T, kind string, deltas []int) (longest int) {
	t.Helper()
	if len(deltas) == 0 {
		t.Fatalf("%s: no frames", kind)
	}
	sorted := append([]int(nil), deltas...)
	sort.Ints(sorted)
	idle, most, run := 0, sorted[len(sorted)-1], 0
	for _, d := range sorted {
		if d == 0 {
			idle++
		}
	}
	for _, d := range deltas {
		if d == 0 {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	p95 := sorted[(len(sorted)-1)*95/100]
	median := sorted[len(sorted)/2]
	t.Logf("pace %s: %d frames, %d added no text (longest pause %d frames), max %d runes a frame, p95 %d, median %d",
		kind, len(sorted), idle, longest, most, p95, median)
	return longest
}

// TestBurstRhythmReplaysFromItsSeed checks that the burst switch, fixed by
// its seed, delivers the same reply frame by frame, as a test or a recording
// can replay it, and that another seed delivers another one.
func TestBurstRhythmReplaysFromItsSeed(t *testing.T) {
	run := func(seed int64) []int {
		app := newReadingProbe()
		app.useRhythm(rhythmBurst, seed)
		window := ui.NewTester(app.view, 800, 700)
		defer window.Close()
		var steps []int
		for i := 0; i < 200; i++ {
			window.Frame()
			steps = append(steps, utf8.RuneCountInString(app.reply.Peek()))
		}
		return steps
	}
	first, again, other := run(14), run(14), run(15)
	if !slices.Equal(first, again) {
		t.Fatalf("the same seed streamed differently: %v and %v", first, again)
	}
	if slices.Equal(first, other) {
		t.Fatal("two seeds streamed the same reply: the seed changes nothing")
	}
}

// TestTableHoldsThroughModelRhythms streams the sample at the default pace
// as a baseline, and in bursts and with a pause, and checks the table
// against the acceptance criteria: it covers no paragraph before or after
// it, every column only grows or stays and never moves left, and the reply
// shows at least as much text every frame. It also logs the pace, whose
// thresholds a later recording will set.
func TestTableHoldsThroughModelRhythms(t *testing.T) {
	aboveText, belowText := paragraphsAroundTable(t)
	for _, kind := range []string{rhythmSteady, rhythmBurst, rhythmPause} {
		t.Run(kind, func(t *testing.T) {
			app := newReadingProbe()
			app.useRhythm(kind, 14)
			window := ui.NewTester(app.view, 800, 700)
			defer window.Close()

			var prev []ui.Rect
			var deltas []int
			seenTable := false
			lastVisible := 0
			frames := 0
			for ; frames < 4000; frames++ {
				window.Frame()
				shown := visibleRunes(window)
				deltas = append(deltas, shown-lastVisible)
				if shown < lastVisible {
					t.Fatalf("frame %d shows %d runes, down from %d: the reply flashed", frames, shown, lastVisible)
				}
				lastVisible = shown

				cols, ok := measureColumns(window)
				if ok {
					if prev != nil {
						for i, c := range cols {
							if c.W < prev[i].W-0.01 {
								t.Fatalf("frame %d: column %q shrank from %.2f to %.2f DIPs", frames, tableColumns[i], prev[i].W, c.W)
							}
							if c.X < prev[i].X-0.01 {
								t.Fatalf("frame %d: column %q moved left from %.2f to %.2f DIPs", frames, tableColumns[i], prev[i].X, c.X)
							}
						}
					}
					prev = cols
					if box, ok := tableBox(window, cols); ok {
						seenTable = true
						if r, ok := window.Find(aboveText); ok && !disjoint(r, box) {
							t.Fatalf("frame %d: the table %v covers the paragraph before it %v", frames, box, r)
						}
						if r, ok := window.Find(belowText); ok && !disjoint(r, box) {
							t.Fatalf("frame %d: the table %v covers the paragraph after it %v", frames, box, r)
						}
					}
				}
				if app.complete.Peek() && app.doc.Revealed().Peek() {
					break
				}
			}
			if !seenTable {
				t.Fatal("the stream never wrote the wide table")
			}
			if !app.complete.Peek() || !app.doc.Revealed().Peek() {
				t.Fatalf("the stream did not finish: %d of %d runes after %d frames", app.shown, len(app.chars), frames)
			}
			longest := logPace(t, kind, deltas)
			if kind == rhythmPause && longest < 45 {
				t.Fatalf("the pause rhythm stopped writing for %d frames, want one of about a second", longest)
			}
		})
	}
}

// TestStopAndFinishDoNotJump checks that stopping the reply while the table
// is still being written, and letting it finish normally, move neither the
// table's columns nor the text around it between frames, and never show
// less text: no flash.
func TestStopAndFinishDoNotJump(t *testing.T) {
	aboveText, belowText := paragraphsAroundTable(t)
	for _, kind := range []string{rhythmBurst, rhythmPause} {
		t.Run(kind+"/stop", func(t *testing.T) {
			app := newReadingProbe()
			app.useRhythm(kind, 14)
			window := ui.NewTester(app.view, 800, 700)
			defer window.Close()

			var header, above ui.Rect
			var aboveOK bool
			stopped := false
			lastVisible := 0
			var jump float32
			for frames := 0; frames < 4000; frames++ {
				window.Frame()
				shown := visibleRunes(window)
				if stopped && shown < lastVisible {
					t.Fatalf("frame %d shows %d runes, down from %d: stopping flashed", frames, shown, lastVisible)
				}
				lastVisible = shown
				hdr, ok := window.Find("日期")
				if ok {
					if !stopped {
						header = hdr
						stopped = true
						app.stop()
					} else {
						jump = max(jump, abs(hdr.X-header.X), abs(hdr.Y-header.Y))
					}
				}
				if a, ok := window.Find(aboveText); ok {
					if aboveOK && stopped {
						jump = max(jump, abs(a.Y-above.Y))
					}
					above, aboveOK = a, true
				}
				if stopped && app.complete.Peek() && app.doc.Revealed().Peek() {
					break
				}
			}
			if !stopped {
				t.Fatal("the table never showed, so the stream was not stopped")
			}
			if app.shown >= len(app.chars) {
				t.Fatal("the reply had finished before it was stopped")
			}
			if jump > 0.5 {
				t.Fatalf("the table jumped %.2f DIPs after stopping", jump)
			}
			if _, ok := window.Find("日期"); !ok {
				t.Fatal("the table vanished when the reply stopped")
			}
			t.Logf("stop %s: stopped with %d of %d runes, table moved %.2f DIPs", kind, app.shown, len(app.chars), jump)
		})

		t.Run(kind+"/finish", func(t *testing.T) {
			app := newReadingProbe()
			app.useRhythm(kind, 14)
			window := ui.NewTester(app.view, 800, 700)
			defer window.Close()

			var header, above, below ui.Rect
			var headerOK, aboveOK, belowOK bool
			lastVisible := 0
			var jump float32
			for frames := 0; frames < 4000; frames++ {
				window.Frame()
				shown := visibleRunes(window)
				if shown < lastVisible {
					t.Fatalf("frame %d shows %d runes, down from %d: finishing flashed", frames, shown, lastVisible)
				}
				lastVisible = shown
				if hdr, ok := window.Find("日期"); ok {
					if headerOK && app.complete.Peek() {
						jump = max(jump, abs(hdr.X-header.X), abs(hdr.Y-header.Y))
					}
					if a, ok := window.Find(aboveText); ok && aboveOK && app.complete.Peek() {
						jump = max(jump, abs(a.Y-above.Y))
					}
					if b, ok := window.Find(belowText); ok && belowOK && app.complete.Peek() {
						jump = max(jump, abs(b.Y-below.Y))
					}
					header, headerOK = hdr, true
				}
				if a, ok := window.Find(aboveText); ok {
					above, aboveOK = a, true
				}
				if b, ok := window.Find(belowText); ok {
					below, belowOK = b, true
				}
				if app.complete.Peek() && app.doc.Revealed().Peek() {
					break
				}
			}
			if !app.complete.Peek() || !app.doc.Revealed().Peek() {
				t.Fatalf("the reply did not finish: %d of %d runes", app.shown, len(app.chars))
			}
			if !headerOK || !aboveOK || !belowOK {
				t.Fatal("the page lost the table or the paragraphs around it as the reply finished")
			}
			if jump > 0.5 {
				t.Fatalf("the page jumped %.2f DIPs as the reply finished", jump)
			}
			t.Logf("finish %s: finished with %d runes, table and text moved %.2f DIPs", kind, app.shown, jump)
		})
	}
}

// paragraphsAroundTable returns the paragraph before the sample's wide
// table and the heading after it.
func paragraphsAroundTable(t *testing.T) (above, below string) {
	t.Helper()
	bs := sampleBlocks(sample)
	for i, b := range bs {
		if b.kind != "table" {
			continue
		}
		if i == 0 || i+1 >= len(bs) || bs[i-1].kind != "prose" {
			t.Fatalf("the table is not between two blocks: %d", i)
		}
		return bs[i-1].text, strings.TrimPrefix(bs[i+1].text, "## ")
	}
	t.Fatal("the sample has no table")
	return "", ""
}

// abs returns the magnitude of f.
func abs(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}
