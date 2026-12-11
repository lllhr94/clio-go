package main

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func TestSampleIsLongOriginalProse(t *testing.T) {
	bs := sampleBlocks(sample)
	var prose []string
	imageCards, charts, files, code := 0, 0, 0, 0
	wide := 0
	for i, b := range bs {
		switch b.kind {
		case "prose":
			prose = append(prose, b.text)
		case "table":
			// A wide table: the header row's columns, from 2 on.
			cols := len(strings.Split(strings.Trim(b.text, "|"), "|"))
			if cols >= 8 {
				wide++
			}
		case "code":
			switch {
			case strings.HasPrefix(b.text, "```clio-image"):
				imageCards++
				// The image card sits between two paragraphs.
				if i == 0 || i+1 >= len(bs) || bs[i-1].kind != "prose" || bs[i+1].kind != "prose" {
					t.Fatalf("the image card is not between two paragraphs: %q", b.text)
				}
			case strings.HasPrefix(b.text, "```clio-chart"):
				charts++
			case strings.HasPrefix(b.text, "```clio-file"):
				files++
			case strings.HasPrefix(b.text, "```go"):
				code++
			}
		}
	}
	if len(prose) != 90 {
		t.Fatalf("the sample has %d paragraphs, want 90", len(prose))
	}
	chars := countHan(strings.Join(prose, ""))
	if chars < 4700 || chars > 5400 {
		t.Fatalf("the paragraphs have %d Chinese characters, want about five thousand", chars)
	}
	if wide == 0 {
		t.Fatal("the sample has no wide table of eight columns or more")
	}
	if imageCards != 1 || charts != 1 || files != 1 || code != 1 {
		t.Fatalf("the sample has %d image cards, %d charts, %d file cards and %d code blocks, want one of each",
			imageCards, charts, files, code)
	}
	t.Logf("sample: %d paragraphs, %d Chinese characters in them, %d blocks, of them %d wide table(s)",
		len(prose), chars, len(bs), wide)
}

func TestStreamShowsTheWholeSample(t *testing.T) {
	app := newReadingProbe()
	window := ui.NewTester(app.view, 800, 700)
	defer window.Close()
	if app.complete.Peek() {
		t.Fatal("the probe shows the whole reply at once: nothing streams")
	}
	partial, grew, frames := false, 0, 0
	for ; frames < 4000; frames++ {
		if app.complete.Peek() && app.doc.Revealed().Peek() {
			break
		}
		window.Advance(16 * time.Millisecond)
		text := app.reply.Peek()
		if !utf8.ValidString(text) {
			t.Fatalf("the stream split a UTF-8 character after %d runes", utf8.RuneCountInString(text))
		}
		n := utf8.RuneCountInString(text)
		if n < grew {
			t.Fatalf("the reply shrank from %d to %d runes", grew, n)
		}
		partial = partial || n < len(app.chars)
		grew = n
	}
	if !app.complete.Peek() {
		t.Fatalf("the stream did not finish: %d of %d runes after %d frames", app.shown, len(app.chars), frames)
	}
	if !app.doc.Revealed().Peek() {
		t.Fatal("the reply finished streaming but is not shown whole")
	}
	if !partial {
		t.Fatal("the reply never showed part of itself: nothing streamed")
	}
	if app.reply.Peek() != sample {
		t.Fatalf("the reply is %d runes, the sample %d", utf8.RuneCountInString(app.reply.Peek()), len(app.chars))
	}
	for _, want := range []string{"长夜读记", "一 · 起笔", "最后一行留给一句提醒"} {
		if !window.HasText(want) {
			t.Fatalf("the reply does not show %q", want)
		}
	}
	if app.scroll.MaxY() <= 0 {
		t.Fatal("the reply is not longer than the window: it does not scroll")
	}
	t.Logf("stream: %d runes in %d steps, scrolls %.0f DIPs", len(app.chars), frames, app.scroll.MaxY())
}

func TestImageCardExpandsPansZoomsAndReturns(t *testing.T) {
	app := newReadingProbe()
	window := ui.NewTester(app.view, 800, 700)
	defer window.Close()
	finish(t, app, window)

	preview := bring(t, window, "图卡预览")
	before := app.scroll.Y()
	if before <= 0 {
		t.Fatalf("the reply did not scroll to reach the card: %.1f", before)
	}
	// The card sits between the two paragraphs of the sample around it.
	aboveText, belowText := paragraphsAroundCard(t)
	above, ok := window.Find(aboveText)
	if !ok {
		t.Fatalf("the paragraph before the card is not on the page: %q", aboveText)
	}
	below, ok := window.Find(belowText)
	if !ok {
		t.Fatalf("the paragraph after the card is not on the page: %q", belowText)
	}
	if above.Y+above.H > preview.Y || preview.Y+preview.H > below.Y {
		t.Fatalf("the card is not between the two paragraphs: above %v, card %v, below %v", above, preview, below)
	}
	if err := window.Click("展开图卡"); err != nil {
		t.Fatal(err)
	}
	if app.board.Peek() != boardCard {
		t.Fatalf("the image card opened %q, want %q", app.board.Peek(), boardCard)
	}
	if !window.HasText("图卡 · 缩放 100%") {
		t.Fatalf("the board does not say how far it is zoomed: %v", window.Texts())
	}
	board, ok := window.Find("图卡画布")
	if !ok {
		t.Fatal("the board shows no drawing")
	}
	dots := append([]ui.Rect(nil), app.dots...)
	if len(dots) != 6 {
		t.Fatalf("the board drew %d dots, want 6", len(dots))
	}

	// Pinching zooms the drawing, and what it draws grows.
	window.Pinch(board.Center(), 1.5)
	if app.card.scale <= 1 {
		t.Fatalf("pinching left the scale at %v", app.card.scale)
	}
	window.Frame()
	zoomed := append([]ui.Rect(nil), app.dots...)
	if zoomed[0].W <= dots[0].W {
		t.Fatalf("zooming did not enlarge the drawing: %v to %v", dots[0].W, zoomed[0].W)
	}
	if !window.HasText("缩放 150%") {
		t.Fatalf("the board does not say it zoomed: %v", window.Texts())
	}

	// Dragging pans the drawing, and what it draws moves.
	from, to := board.Center(), ui.Point{X: board.Center().X + 90, Y: board.Center().Y + 45}
	window.PressButton(from, 0, 1)
	window.MoveTo(to)
	window.ReleaseButton(to, 0)
	if app.card.offset.X == 0 && app.card.offset.Y == 0 {
		t.Fatal("dragging did not pan the drawing")
	}
	panned := append([]ui.Rect(nil), app.dots...)
	if panned[0].X <= zoomed[0].X || panned[0].Y <= zoomed[0].Y {
		t.Fatalf("panning did not move the drawing: %v to %v", zoomed[0], panned[0])
	}

	if err := window.Click("返回正文"); err != nil {
		t.Fatal(err)
	}
	if app.board.Peek() != boardNone {
		t.Fatalf("returning left the board open: %q", app.board.Peek())
	}
	if after := app.scroll.Y(); after != before {
		t.Fatalf("returning lost the reading position: %.1f to %.1f", before, after)
	}
	back, ok := window.Find("图卡预览")
	if !ok {
		t.Fatal("the image card is gone after returning")
	}
	if d := back.Center().Y - preview.Center().Y; d > 0.5 || d < -0.5 {
		t.Fatalf("the image card moved %.1f DIPs on the page after returning", d)
	}
	if err := window.Click("展开图卡"); err != nil {
		t.Fatalf("the image card cannot be opened again: %v", err)
	}
}

func TestChartCardOpensAndReturnsToReply(t *testing.T) {
	app := newReadingProbe()
	window := ui.NewTester(app.view, 800, 700)
	defer window.Close()
	finish(t, app, window)

	bring(t, window, "展开画布")
	before := app.scroll.Y()
	if before <= 0 {
		t.Fatalf("the reply did not scroll to reach the chart: %.1f", before)
	}
	if err := window.Click("展开画布"); err != nil {
		t.Fatal(err)
	}
	if app.board.Peek() != boardChart {
		t.Fatalf("the chart opened %q, want %q", app.board.Peek(), boardChart)
	}
	board, ok := window.Find("每日阅读时间图")
	if !ok {
		t.Fatal("the board shows no chart")
	}
	// The fifth of the seven bars sits at 4.5 steps from the start.
	window.ClickAt(ui.Point{X: board.X + board.W*4.5/7, Y: board.Center().Y})
	if app.selected.Peek() != 4 {
		t.Fatalf("clicking the fifth bar chose day %d", app.selected.Peek()+1)
	}
	if !window.HasText("第 5 天 · 48 分钟") {
		t.Fatalf("the board does not name the day clicked: %v", window.Texts())
	}
	if err := window.Click("返回正文"); err != nil {
		t.Fatal(err)
	}
	if app.board.Peek() != boardNone || app.selected.Peek() != 4 {
		t.Fatalf("returning lost the chart's selection: board %q, day %d", app.board.Peek(), app.selected.Peek())
	}
	if after := app.scroll.Y(); after != before {
		t.Fatalf("returning lost the reading position: %.1f to %.1f", before, after)
	}
	if err := window.Click("展开画布"); err != nil {
		t.Fatalf("the chart is gone after returning: %v", err)
	}
}

func TestFileCardShowsItsPathAndCanBeChosen(t *testing.T) {
	app := newReadingProbe()
	window := ui.NewTester(app.view, 800, 700)
	defer window.Close()
	finish(t, app, window)

	bring(t, window, "选中文件")
	if !window.HasText("notes/reading-log.md") {
		t.Fatal("the file card does not show its path")
	}
	if err := window.Click("选中文件"); err != nil {
		t.Fatal(err)
	}
	if !window.HasText("已选中：notes/reading-log.md") {
		t.Fatalf("choosing the file showed nothing: %q", app.opened.Peek())
	}
}

// paragraphsAroundCard returns the two paragraphs of the sample that the
// image card sits between.
func paragraphsAroundCard(t *testing.T) (above, below string) {
	t.Helper()
	bs := sampleBlocks(sample)
	for i, b := range bs {
		if b.kind == "code" && strings.HasPrefix(b.text, "```clio-image") {
			if i == 0 || i+1 >= len(bs) || bs[i-1].kind != "prose" || bs[i+1].kind != "prose" {
				t.Fatalf("the image card is not between two paragraphs: %q", b.text)
			}
			return bs[i-1].text, bs[i+1].text
		}
	}
	t.Fatal("the sample has no image card")
	return "", ""
}

// finish advances frames until the sample has streamed in and shows whole.
func finish(t *testing.T, app *readingProbe, window *ui.Tester) {
	t.Helper()
	for i := 0; i < 4000; i++ {
		if app.complete.Peek() && app.doc.Revealed().Peek() {
			return
		}
		window.Advance(16 * time.Millisecond)
	}
	t.Fatalf("the stream did not finish: %d of %d runes, revealed %v", app.shown, len(app.chars), app.doc.Revealed().Peek())
}

// bring wheels the reply so that the box of the element labeled label is
// inside the window, and returns that box.
func bring(t *testing.T, window *ui.Tester, label string) ui.Rect {
	t.Helper()
	for i := 0; i < 40; i++ {
		r, ok := window.Find(label)
		if !ok {
			t.Fatalf("the reply holds no %q", label)
		}
		if c := r.Center(); c.Y >= 24 && c.Y <= 620 {
			return r
		}
		window.Scroll(ui.Point{X: 400, Y: 300}, 0, r.Center().Y-320)
		window.Frame()
	}
	t.Fatalf("%q stayed out of the window", label)
	return ui.Rect{}
}

// sampleBlock is a block of the sample's Markdown: prose, a heading, a
// table, or a fenced code block.
type sampleBlock struct {
	kind string
	text string
}

// sampleBlocks splits src into its Markdown blocks, the way the sample is
// written: one paragraph a line, blocks apart by blank lines, fences kept
// whole.
func sampleBlocks(src string) []sampleBlock {
	var out []sampleBlock
	var buf []string
	var fenced bool
	flush := func() {
		if len(buf) == 0 {
			return
		}
		b := sampleBlock{kind: "prose", text: strings.Join(buf, "\n")}
		switch {
		case strings.HasPrefix(buf[0], "```"):
			b.kind = "code"
		case strings.HasPrefix(buf[0], "#"):
			b.kind = "heading"
		case strings.HasPrefix(buf[0], "|"):
			b.kind = "table"
		}
		out = append(out, b)
		buf = nil
	}
	for _, line := range strings.Split(src, "\n") {
		if strings.HasPrefix(line, "```") {
			if fenced {
				buf = append(buf, line)
				fenced = false
				flush()
				continue
			}
			flush()
			fenced, buf = true, []string{line}
			continue
		}
		if !fenced && strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		buf = append(buf, line)
	}
	flush()
	return out
}

// countHan counts the Chinese characters of s.
func countHan(s string) (n int) {
	for _, r := range s {
		if r >= '\u4e00' && r <= '\u9fff' {
			n++
		}
	}
	return n
}

// On phones a finger dragged over the reply's text scrolls it.
func TestFingerDragScrollsReplyOnPhones(t *testing.T) {
	defer func(was bool) { touchScreen = was }(touchScreen)
	touchScreen = true
	app := newReadingProbe()
	window := ui.NewTester(app.view, 390, 760)
	defer window.Close()
	finish(t, app, window)
	before := app.scroll.Y()
	window.FingerDown(ui.Point{X: 200, Y: 500})
	window.Advance(150 * time.Millisecond)
	for i := 1; i <= 20; i++ {
		window.FingerMove(ui.Point{X: 200, Y: 500 - float32(i)*15})
		window.Advance(16 * time.Millisecond)
	}
	window.FingerUp(ui.Point{X: 200, Y: 200})
	window.Advance(16 * time.Millisecond)
	if moved := app.scroll.Y() - before; moved < 200 {
		t.Fatalf("a finger held then dragged over the text scrolled %.0f DIPs", moved)
	}
}
