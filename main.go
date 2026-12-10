package main

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

const report = "## 一周阅读记录\n\n这周共有七次阅读。前半周以短篇为主，后半周留出了完整的晚上。下图按天显示阅读时间。\n\n" +
	"```clio-chart\nreading-minutes\n```\n\n" +
	"### 每日记录\n\n图中最高点是周五。周六时间略低，但仍比周一多出一倍。\n\n" +
	"| 日期 | 阅读时间 |\n| --- | ---: |\n| 周一 | 15 分钟 |\n| 周五 | 48 分钟 |\n\n" +
	"```text\n周合计：216 分钟\n```\n\n"

const readingNote = "读书时把感兴趣的句子摘下来，单独记录它所在的段落。周末回看摘录，挑一段文字读第二遍，留意第一次读时略过的细节。\n\n"

var minutes = [...]int{15, 24, 18, 32, 48, 37, 42}

type readingProbe struct {
	input     *ui.Signal[string]
	reply     *ui.Signal[string]
	complete  *ui.Signal[bool]
	boardOpen *ui.Signal[bool]
	selected  *ui.Signal[int]
	frame     *ui.FrameLoop
	sample    []rune
	shown     int
	last      time.Duration
	scale     float32
	offset    ui.Point
	pointer   ui.Point
	dragging  bool
}

func newReadingProbe() *readingProbe {
	sample := report + strings.Repeat(readingNote, 90)
	return &readingProbe{
		input: ui.NewSignal(""), reply: ui.NewSignal(sample), complete: ui.NewSignal(true),
		boardOpen: ui.NewSignal(false), selected: ui.NewSignal(0), sample: []rune(sample), scale: 1,
	}
}

func (a *readingProbe) view() {
	a.frame = ui.OnFrame(a.stream)
	options := &markdown.Options{Code: map[string]func(*markdown.CodeBlockView){
		"clio-chart": func(_ *markdown.CodeBlockView) {
			ui.Column().Style(s.Gap(6), s.Padding(10)).Children(func() {
				a.plot(false)
				a.valueLabel()
				ui.Button("展开画布").OnClick(func() { a.boardOpen.Set(true) })
			})
		},
	}}
	page := s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(12))
	ui.Column().Style(page).Children(func() {
		// Keep the reading surface mounted while the board is open so the scroll offset survives.
		ui.Column().Style(s.Grow(1), s.MinHeight(0)).Hidden(a.boardOpen).Children(func() {
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
				markdown.Stream(a.reply, a.complete, options)
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.TextInput(a.input).Placeholder("输入一条消息").OnSubmit(a.replay).Label("消息").Style(s.Grow(1))
				ui.Button("播放示例回复").OnClick(a.replay)
			})
		})
		ui.Show(a.boardOpen, func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button("返回正文").OnClick(func() { a.boardOpen.Set(false) })
				a.valueLabel()
			})
			a.plot(true)
		})
	})
}

func (a *readingProbe) valueLabel() {
	ui.Text(func() string {
		day := a.selected.Get()
		return fmt.Sprintf("第 %d 天 · %d 分钟", day+1, minutes[day])
	})
}

func (a *readingProbe) replay() {
	a.shown = 0
	a.last = 0
	a.reply.Set("")
	a.complete.Set(false)
	a.frame.Start()
}

func (a *readingProbe) stream(frame ui.Frame) bool {
	if a.complete.Peek() {
		return false
	}
	a.last += frame.Delta
	if a.last < 65*time.Millisecond {
		return true
	}
	a.last = 0
	a.shown = min(a.shown+24, len(a.sample))
	a.reply.Set(string(a.sample[:a.shown]))
	done := a.shown == len(a.sample)
	a.complete.Set(done)
	return !done
}

func (a *readingProbe) plot(board bool) {
	surface := ui.Box().Label("每日阅读时间图").Style(s.Width(s.Fill), s.Height(128), s.Background(s.Palette.Surface), s.Radius(8))
	if board {
		surface.Style(s.Grow(1), s.MinHeight(128))
	}
	var width float32
	surface.Draw(func(p *ui.Painter, r ui.Rect) {
		width = r.W
		p.Clip(r, 8, func() {
			for i, value := range minutes {
				bar := a.bar(r, i, value, board)
				p.Fill(bar, p.Theme().Accent, 3)
			}
		})
	}).OnPointer(func(event ui.PointerEvent) {
		switch event.Kind {
		case ui.PointerPress:
			if event.Button != 0 || width <= 0 {
				return
			}
			if board {
				a.dragging = true
				a.pointer = event.Window
			}
		case ui.PointerMove:
			if board && a.dragging {
				a.offset.X += event.Window.X - a.pointer.X
				a.offset.Y += event.Window.Y - a.pointer.Y
				a.pointer = event.Window
				surface.Repaint()
			}
		case ui.PointerRelease:
			a.dragging = false
			if event.Button != 0 || width <= 0 {
				return
			}
			x := event.X
			if board {
				x = (x - a.offset.X) / a.scale
			}
			if x >= 0 && x < width {
				a.selected.Set(int(x / width * float32(len(minutes))))
			}
		case ui.PointerCancel:
			a.dragging = false
		}
	})
	if board {
		surface.OnPinch(func(event ui.Pinch) {
			a.scale = min(5, max(0.35, a.scale*event.Scale))
			surface.Repaint()
		}).OnScroll(func(event ui.ScrollEvent) bool {
			a.scale = min(5, max(0.35, a.scale*(1-event.DY/600)))
			surface.Repaint()
			return true
		})
	}
}

func (a *readingProbe) bar(r ui.Rect, index, value int, board bool) ui.Rect {
	step := r.W / float32(len(minutes))
	height := (r.H - 24) * float32(value) / 50
	bar := ui.Rect{X: step*float32(index) + step/4, Y: r.H - height - 12, W: step / 2, H: height}
	if board {
		bar.X = bar.X*a.scale + a.offset.X
		bar.Y = bar.Y*a.scale + a.offset.Y
		bar.W *= a.scale
		bar.H *= a.scale
	}
	bar.X += r.X
	bar.Y += r.Y
	return bar
}

func main() {
	app := newReadingProbe()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "Clio", Width: 840, Height: 720, Content: ui.View(app.view)})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
