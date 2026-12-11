package main

import (
	_ "embed"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// sample is the long reply the probe streams: about five thousand Chinese
// characters in ninety paragraphs, with code, a wide table, a file card
// and an image card.
//
//go:embed testdata/reading-sample.md
var sample string

// minutes are the reading minutes the chart card draws, Monday first.
var minutes = [...]int{15, 24, 18, 32, 48, 37, 42}

// The boards the reader can open over the reply, and the pace of the
// stream.
const (
	boardNone  = ""
	boardChart = "chart"
	boardCard  = "card"

	chunk = 40
	pause = 80 * time.Millisecond
)

// The rhythms a model can deliver its reply in, for the probe's tests: at
// a steady pace, in bursts of uneven size and spacing, or steadily with
// one long pause in the middle of the wide table. A rhythm is drawn from
// a fixed seed, so that a test can replay it.
const (
	rhythmSteady = "steady"
	rhythmBurst  = "burst"
	rhythmPause  = "pause"
)

// tableAt is where the wide table starts in the sample, in runes: where
// the pause rhythm stops writing, to test a pause against a table half
// written.
var tableAt = func() int {
	i := strings.Index(sample, "\n| 日期")
	if i < 0 {
		return len(sample) / 3
	}
	return utf8.RuneCountInString(sample[:i+1])
}()

// cadence is how a rhythm delivers its reply: a chunk of the sample every
// wait, before the next frame.
type cadence struct {
	kind string
	seed int64
	rng  *rand.Rand
	wait time.Duration
	// paused tells the pause rhythm that its long pause is over.
	paused bool
}

// restart begins the rhythm again, from its fixed seed.
func (c *cadence) restart() {
	c.rng = rand.New(rand.NewSource(c.seed))
	c.paused = false
	if c.kind == rhythmBurst {
		c.wait = 40 * time.Millisecond
	} else {
		c.wait = pause
	}
}

// next returns the runes the model delivers now, and sets how long the
// chunk after them waits.
func (c *cadence) next(shown int) int {
	switch c.kind {
	case rhythmBurst:
		// Uneven gaps, and chunks of uneven size: now a few words, now a
		// paragraph, once in a while a page.
		c.wait = time.Duration(60+c.rng.Intn(420)) * time.Millisecond
		if c.rng.Intn(6) == 0 {
			c.wait += time.Duration(200+c.rng.Intn(300)) * time.Millisecond
		}
		n := 80 + c.rng.Intn(420)
		if c.rng.Intn(5) == 0 {
			n += 400 + c.rng.Intn(600)
		}
		return n
	case rhythmPause:
		if !c.paused && shown >= tableAt+80 {
			// The model stalls for a second and a half in the middle of
			// the table, then carries on at its usual pace.
			c.paused, c.wait = true, 1500*time.Millisecond
		} else {
			c.wait = pause
		}
		return chunk
	}
	c.wait = pause
	return chunk
}

// viewport is how a board shows its drawing: scaled about the board's
// corner, and moved by dragging it.
type viewport struct {
	scale  float32
	offset ui.Point
	drag   bool
	from   ui.Point
	// shown mirrors scale for the label beside the board.
	shown *ui.Signal[float32]
}

func newViewport() viewport {
	return viewport{scale: 1, shown: ui.NewSignal[float32](1)}
}

// reset shows the drawing whole again.
func (v *viewport) reset() {
	v.scale, v.offset, v.drag = 1, ui.Point{}, false
	v.shown.Set(1)
}

// zoom scales the drawing by factor, within bounds.
func (v *viewport) zoom(factor float32) {
	v.scale = min(5, max(0.35, v.scale*factor))
	v.shown.Set(v.scale)
}

// dragTo pans the drawing to the pointer. Called on the moves of a press.
func (v *viewport) dragTo(at ui.Point) {
	v.offset.X += at.X - v.from.X
	v.offset.Y += at.Y - v.from.Y
	v.from = at
}

// at places local, a box of the drawing's own frame, on the board.
func (v *viewport) at(local, board ui.Rect) ui.Rect {
	return ui.Rect{
		X: board.X + local.X*v.scale + v.offset.X,
		Y: board.Y + local.Y*v.scale + v.offset.Y,
		W: local.W * v.scale,
		H: local.H * v.scale,
	}
}

type readingProbe struct {
	input    *ui.Signal[string]
	reply    *ui.Signal[string]
	complete *ui.Signal[bool]
	board    *ui.Signal[string]
	selected *ui.Signal[int]
	opened   *ui.Signal[string]
	scroll   *ui.ScrollState
	doc      *markdown.ViewElement
	frame    *ui.FrameLoop
	chars    []rune
	shown    int
	waited   time.Duration
	rhythm   cadence
	chart    viewport
	card     viewport
	// bars and dots are where the last paint drew, for the tests.
	bars []ui.Rect
	dots []ui.Rect
}

func newReadingProbe() *readingProbe {
	a := &readingProbe{
		input: ui.NewSignal(""), reply: ui.NewSignal(""), complete: ui.NewSignal(false),
		board: ui.NewSignal(boardNone), selected: ui.NewSignal(0), opened: ui.NewSignal(""),
		scroll: ui.NewScrollState(), chart: newViewport(), card: newViewport(),
		chars: []rune(sample), rhythm: cadence{kind: rhythmSteady, seed: 1},
	}
	a.rhythm.restart()
	return a
}

// useRhythm makes the probe stream its reply in kind, from seed, so that
// a test can replay a model's bursts or pauses.
func (a *readingProbe) useRhythm(kind string, seed int64) {
	a.rhythm.kind, a.rhythm.seed = kind, seed
	a.rhythm.restart()
}

// open reports whether a board covers the reply.
func (a *readingProbe) open() bool { return a.board.Get() != boardNone }

// setBoard opens kind over the reply, or closes the board with boardNone.
func (a *readingProbe) setBoard(kind string) {
	switch kind {
	case boardChart:
		a.chart.reset()
	case boardCard:
		a.card.reset()
	}
	a.board.Set(kind)
}

// touchScreen says fingers scroll the reply. MyGo's Selectable text takes a
// finger's drag as a selection instead of a pan (egoist/mygo#3450), so on
// phones the reply is not selectable until that is fixed.
var touchScreen = runtime.GOOS == "ios" || runtime.GOOS == "android"

func (a *readingProbe) view() {
	a.frame = ui.OnFrame(a.stream)
	options := &markdown.Options{
		Code: map[string]func(*markdown.CodeBlockView){
			"clio-chart": func(*markdown.CodeBlockView) { a.chartCard() },
			"clio-image": a.imageCard,
			"clio-file":  a.fileCard,
		},
		Reveal:         &markdown.Reveal{Unit: markdown.ByWord, CatchUp: 150 * time.Millisecond, Fade: 200 * time.Millisecond},
		ShareSelection: touchScreen,
	}
	page := s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(12))
	ui.Column().Style(page).Children(func() {
		// The reply stays mounted while a board is open, so that the
		// reader comes back to where they were.
		ui.Column().Style(s.Grow(1), s.MinHeight(0)).Hidden(a.open).Children(func() {
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).TrackScroll(a.scroll).Label("正文").Children(func() {
				a.doc = markdown.Stream(a.reply, a.complete, options)
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.TextInput(a.input).Placeholder("输入一条消息").OnSubmit(a.replay).Label("消息").Style(s.Grow(1))
				ui.Button("播放示例回复").OnClick(a.replay)
			})
		})
		ui.Show(a.open, func() {
			ui.Row().Style(s.Gap(8), s.MinHeight(36)).Children(func() {
				ui.Button("返回正文").OnClick(func() { a.setBoard(boardNone) })
				ui.Text(a.boardLabel).Style(s.TextColor(s.Palette.TextMuted))
			})
			ui.Show(func() bool { return a.board.Get() == boardChart }, func() {
				a.plot(true)
				a.valueLabel()
			})
			ui.Show(func() bool { return a.board.Get() == boardCard }, a.figureBoard)
		})
	})
}

// boardLabel says which drawing is open, and how far it is zoomed.
func (a *readingProbe) boardLabel() string {
	switch a.board.Get() {
	case boardChart:
		return fmt.Sprintf("阅读时间图 · 缩放 %d%%", int(a.chart.shown.Get()*100))
	case boardCard:
		return fmt.Sprintf("图卡 · 缩放 %d%%", int(a.card.shown.Get()*100))
	}
	return ""
}

// valueLabel names the day the reader picked on the chart.
func (a *readingProbe) valueLabel() {
	ui.Text(func() string {
		day := a.selected.Get()
		return fmt.Sprintf("第 %d 天 · %d 分钟", day+1, minutes[day])
	})
}

// chartCard is the chart in the reply: the same drawing, small, and a way
// to open it whole.
func (a *readingProbe) chartCard() {
	ui.Column().Style(s.Gap(6), s.Padding(10), s.Radius(8), s.Background(s.Palette.Surface)).Children(func() {
		a.plot(false)
		a.valueLabel()
		ui.Button("展开画布").OnClick(func() { a.setBoard(boardChart) })
	})
}

// imageCard is the image card in the reply: the drawing between two
// paragraphs, its caption, and a way to open it whole.
func (a *readingProbe) imageCard(b *markdown.CodeBlockView) {
	caption := func() string { return strings.TrimSpace(b.Code()) }
	ui.Column().Style(s.Gap(6), s.Padding(10), s.Radius(8), s.Background(s.Palette.Surface)).Children(func() {
		a.figure(false)
		ui.Text(caption).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		ui.Button("展开图卡").OnClick(func() { a.setBoard(boardCard) })
	})
}

// fileCard is the file card in the reply: the path and one line about it,
// and a button that marks it chosen.
func (a *readingProbe) fileCard(b *markdown.CodeBlockView) {
	lines := func() []string { return strings.Split(strings.TrimSpace(b.Code()), "\n") }
	line := func(i int) string {
		ls := lines()
		if i < len(ls) {
			return ls[i]
		}
		return ""
	}
	ui.Column().Style(s.Gap(6), s.Padding(10), s.Radius(8), s.Background(s.Palette.Surface)).Children(func() {
		ui.Text(func() string { return line(0) }).Style(s.FontSize(14))
		ui.Text(func() string { return line(1) }).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button("选中文件").OnClick(func() { a.opened.Set(line(0)) })
			ui.Show(func() bool { return a.opened.Get() != "" }, func() {
				ui.Text(func() string { return "已选中：" + a.opened.Get() }).
					Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
		})
	})
}

// figure is the drawing of the six ink dots: small in the reply, whole on
// a board of its own.
func (a *readingProbe) figure(board bool) {
	name := "图卡预览"
	st := s.Of(s.Width(s.Fill), s.Height(150), s.Background(s.Palette.Background), s.Radius(8))
	if board {
		name = "图卡画布"
		st = s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(220), s.Background(s.Palette.Background), s.Radius(8))
	}
	box := ui.Box().Label(name).Style(st)
	vp := &a.card
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		a.dots = a.dots[:0]
		place := func(local ui.Rect) ui.Rect {
			local.X += r.X
			local.Y += r.Y
			return local
		}
		if board {
			place = func(local ui.Rect) ui.Rect { return vp.at(local, r) }
		}
		p.Clip(r, 8, func() {
			for i := 0; i < 6; i++ {
				dot := place(dotAt(r.W, r.H, i))
				a.dots = append(a.dots, dot)
				p.Fill(dot, p.Theme().Text, dot.W/2)
				hole := ui.Rect{X: dot.X + dot.W/4, Y: dot.Y + dot.H/4, W: dot.W / 2, H: dot.H / 2}
				p.Fill(hole, p.Theme().Background, hole.W/2)
			}
		})
	})
	if board {
		a.pannable(box, vp, nil)
	}
}

// figureBoard is the image card opened whole, which pans and zooms.
func (a *readingProbe) figureBoard() {
	a.figure(true)
}

// plot is the chart: small in the reply, whole and pannable on its board.
func (a *readingProbe) plot(board bool) {
	st := s.Of(s.Width(s.Fill), s.Height(128), s.Background(s.Palette.Surface), s.Radius(8))
	if board {
		st = s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(200), s.Background(s.Palette.Surface), s.Radius(8))
	}
	box := ui.Box().Label("每日阅读时间图").Style(st)
	vp := &a.chart
	var width float32
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		width = r.W
		a.bars = a.bars[:0]
		place := func(local ui.Rect) ui.Rect {
			local.X += r.X
			local.Y += r.Y
			return local
		}
		if board {
			place = func(local ui.Rect) ui.Rect { return vp.at(local, r) }
		}
		p.Clip(r, 8, func() {
			for i, value := range minutes {
				bar := place(barAt(r.W, r.H, i, value))
				a.bars = append(a.bars, bar)
				p.Fill(bar, p.Theme().Accent, 3)
			}
		})
	})
	if board {
		a.pannable(box, vp, func(event ui.PointerEvent) {
			if width <= 0 {
				return
			}
			x := (event.X - vp.offset.X) / vp.scale
			if x >= 0 && x < width {
				a.selected.Set(int(x / width * float32(len(minutes))))
			}
		})
	}
}

// pannable makes surface drag, pinch and scroll its board: dragging pans
// the drawing, pinching or scrolling zooms it, and letting go calls pick.
func (a *readingProbe) pannable(surface ui.Element, vp *viewport, pick func(ui.PointerEvent)) {
	surface.OnPointer(func(event ui.PointerEvent) {
		switch event.Kind {
		case ui.PointerPress:
			if event.Button != 0 {
				return
			}
			vp.drag, vp.from = true, event.Window
		case ui.PointerMove:
			if !vp.drag {
				return
			}
			vp.dragTo(event.Window)
			surface.Repaint()
		case ui.PointerRelease:
			vp.drag = false
			if event.Button == 0 && pick != nil {
				pick(event)
			}
		case ui.PointerCancel:
			vp.drag = false
		}
	}).OnPinch(func(event ui.Pinch) {
		vp.zoom(event.Scale)
		surface.Repaint()
	}).OnScroll(func(event ui.ScrollEvent) bool {
		vp.zoom(1 - event.DY/600)
		surface.Repaint()
		return true
	})
}

// dotAt returns where dot i of the figure sits, in a w×h drawing of two
// rows of three.
func dotAt(w, h float32, i int) ui.Rect {
	cols, rows := float32(3), float32(2)
	cellW, cellH := w/cols, h/rows
	size := min(cellW, cellH) * 0.34
	return ui.Rect{
		X: float32(i%3)*cellW + (cellW-size)/2,
		Y: float32(i/3)*cellH + (cellH-size)/2,
		W: size, H: size,
	}
}

// barAt returns where bar i of the chart sits, in a w×h drawing.
func barAt(w, h float32, i, value int) ui.Rect {
	step := w / float32(len(minutes))
	height := (h - 24) * float32(value) / 50
	return ui.Rect{X: step*float32(i) + step/4, Y: h - height - 12, W: step / 2, H: height}
}

// replay streams the sample from its start.
func (a *readingProbe) replay() {
	a.shown = 0
	a.waited = 0
	a.rhythm.restart()
	a.reply.Set("")
	a.complete.Set(false)
	a.frame.Start()
}

// stop ends the reply early, as a reader stopping the model does: what
// came already still shows, and no more comes.
func (a *readingProbe) stop() { a.complete.Set(true) }

// stream appends a chunk of the sample to the reply each pause, and ends
// the reply when the sample is whole.
func (a *readingProbe) stream(frame ui.Frame) bool {
	if a.complete.Peek() {
		return false
	}
	a.waited += frame.Delta
	if a.waited < a.rhythm.wait {
		return true
	}
	a.waited = 0
	a.shown = min(a.shown+a.rhythm.next(a.shown), len(a.chars))
	a.reply.Set(string(a.chars[:a.shown]))
	done := a.shown == len(a.chars)
	a.complete.Set(done)
	return !done
}

func main() {
	rhythm := flag.String("rhythm", rhythmSteady, "how the simulated model delivers the reply: steady, burst or pause")
	seed := flag.Int64("rhythm-seed", 1, "the seed the burst rhythm draws its gaps and chunks from")
	flag.Parse()
	app := newReadingProbe()
	app.useRhythm(*rhythm, *seed)
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "Clio", Width: 840, Height: 720, Content: ui.View(app.view)})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
