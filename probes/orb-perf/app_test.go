package main

import (
	"fmt"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// What a frame of the orb costs the page, counted by MyGo itself.
//
// MyGo counts the work of a window's frames (ui.Stats): how many nodes were
// measured anew, how many laid their children out anew, how many texts were
// shaped, how many nodes painted anew, and how many reused what they painted
// in the last frame. A frame that paints the orb alone, as ADR-0010 asks,
// leaves the first three at 0 and paints one node: the page does not lay
// itself out again.
//
// A Tester draws a window's frames in memory, one goroutine, at 60 refreshes a
// second, with the clock stepped by Advance: the same engine, layout and
// painter a window uses, without a GPU to wait for.

// delta returns the counts of the frames between before and after.
func delta(after, before ui.Stats) ui.Stats {
	return ui.Stats{
		Frames:   after.Frames - before.Frames,
		Made:     after.Made - before.Made,
		Measured: after.Measured - before.Measured,
		Arranged: after.Arranged - before.Arranged,
		Shaped:   after.Shaped - before.Shaped,
		Painted:  after.Painted - before.Painted,
		Reused:   after.Reused - before.Reused,
		Moved:    after.Moved - before.Moved,
		Bindings: after.Bindings - before.Bindings,
		Restyled: after.Restyled - before.Restyled,
		Layers:   after.Layers - before.Layers,
	}
}

// TestOrbFramesPaintTheOrbAlone is the acceptance measurement of issue #16: a
// second of the orb turning on a static session page measures nothing, arranges
// nothing and shapes no text, and paints the orb's own box.
func TestOrbFramesPaintTheOrbAlone(t *testing.T) {
	for _, tc := range []struct {
		name string
		size float32
		fps  float32
	}{
		{"chat size, 30 frames a second", 22, 30},
		{"chat size, 18 frames a second", 22, 18},
		{"240 DIPs, 30 frames a second", 240, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newProbe(orbThinking, tc.size, tc.fps)
			tt := ui.NewTester(func() { p.view() }, windowW, windowH)
			defer tt.Close()
			// The first frames lay the page out and paint it whole; what the
			// orb's frames cost is measured after that.
			tt.Advance(time.Second)
			before := tt.Stats()
			tt.Advance(time.Second)
			d := delta(tt.Stats(), before)

			// What one frame of the page costs when it does lay itself out
			// and paint itself whole, to compare the orb's frames with.
			whole := tt.Stats()
			tt.Resize(windowW, windowH+1)
			whole = delta(tt.Stats(), whole)

			t.Logf("%d frames of the orb: measured %d, arranged %d, shaped %d, painted %d, reused %d, bindings %d",
				d.Frames, d.Measured, d.Arranged, d.Shaped, d.Painted, d.Reused, d.Bindings)
			t.Logf("the page laid out and painted whole: measured %d, arranged %d, shaped %d, painted %d",
				whole.Measured, whole.Arranged, whole.Shaped, whole.Painted)
			if frames := int(tc.fps); d.Frames < frames*8/10 {
				t.Errorf("%d frames in a second, want about %d", d.Frames, frames)
			}
			if d.Measured != 0 || d.Arranged != 0 {
				t.Errorf("the page laid out again under the orb: %d measured, %d arranged",
					d.Measured, d.Arranged)
			}
			if d.Shaped != 0 {
				t.Errorf("the page shaped %d texts under the orb, want none", d.Shaped)
			}
			if d.Bindings != 0 {
				t.Errorf("%d bindings ran under the orb, want none", d.Bindings)
			}
			// An orb frame paints the orb's box and the ancestors whose ops
			// hold it, nowhere near the nodes the page paints whole.
			if d.Painted*4 > d.Frames*whole.Painted {
				t.Errorf("%d nodes painted in %d frames, want a quarter of the page's %d at most",
					d.Painted, d.Frames, whole.Painted)
			}
			if d.Reused < d.Frames {
				t.Errorf("%d nodes reused what they painted in %d frames, want the page's other nodes kept",
					d.Reused, d.Frames)
			}
		})
	}
}

// TestOrbFramesAfterAShapeChange counts the frames that morph the orb from one
// shape to the next: a morph moves dots, and still lays nothing out.
func TestOrbFramesAfterAShapeChange(t *testing.T) {
	p := newProbe(orbWaiting, 22, 30)
	tt := ui.NewTester(func() { p.view() }, windowW, windowH)
	defer tt.Close()
	tt.Advance(time.Second)
	before := tt.Stats()
	p.setMode(orbConnecting)
	tt.Advance(500 * time.Millisecond)
	d := delta(tt.Stats(), before)
	t.Logf("%d frames of a morph: measured %d, arranged %d, shaped %d, painted %d, reused %d, bindings %d",
		d.Frames, d.Measured, d.Arranged, d.Shaped, d.Painted, d.Reused, d.Bindings)
	if d.Measured != 0 || d.Arranged != 0 || d.Shaped != 0 {
		t.Errorf("the morph laid the page out: %d measured, %d arranged, %d shaped",
			d.Measured, d.Arranged, d.Shaped)
	}
	if d.Painted > d.Frames*6 {
		t.Errorf("%d nodes painted in %d morphing frames", d.Painted, d.Frames)
	}
	if links := len(p.orb.links); links == 0 {
		t.Error("the orb morphed to the connecting shape with no links")
	}
}

// TestControlPerFrameTextLaysThePageOut is the other side of the measurement:
// the way a naive orb would move, writing a signal every frame, shows up in the
// same counters. Without it, the zeros above would prove nothing.
func TestControlPerFrameTextLaysThePageOut(t *testing.T) {
	frames := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Gap(12))).Children(func() {
			ui.Text(func() string { return fmt.Sprintf("画到第 %d 帧", frames.Get()) }).
				Style(s.FontSize(15))
			for _, text := range paragraphs {
				ui.Text(text).Style(s.FontSize(15), s.LineHeight(1.75))
			}
			ui.OnFrame(func(ui.Frame) bool {
				frames.Update(func(v int) int { return v + 1 })
				return true
			})
		})
	}, windowW, windowH)
	defer tt.Close()
	tt.Advance(500 * time.Millisecond)
	before := tt.Stats()
	tt.Advance(500 * time.Millisecond)
	d := delta(tt.Stats(), before)
	t.Logf("control, %d frames: measured %d, arranged %d, shaped %d, painted %d, reused %d",
		d.Frames, d.Measured, d.Arranged, d.Shaped, d.Painted, d.Reused)
	if d.Measured == 0 || d.Arranged == 0 || d.Shaped == 0 {
		t.Errorf("a text written every frame measured %d, arranged %d, shaped %d: the counters do not see a relayout",
			d.Measured, d.Arranged, d.Shaped)
	}
}

// TestOrbDrawsItsDots is the guard the counts cannot be: each shape paints ink
// inside its box, and only there. A Draw that painted nothing, or painted
// outside the box, would still pass the counts above.
func TestOrbDrawsItsDots(t *testing.T) {
	const (
		side  = 200 // DIPs of the orb's box
		page  = 220 // DIPs of the page around it
		scale = 2
	)
	for _, mode := range orbModes {
		p := newProbe(mode, side, 0)
		img := ui.Render(func() {
			ui.Column().
				Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background),
					s.Align(s.Center), s.Justify(s.Center))).
				Children(func() {
					ui.Box().Style(s.Of(s.Width(side), s.Height(side))).Draw(p.draw)
				})
		}, page, page, scale)

		// The box is in the middle of the page, in device pixels.
		left, top := (page-side)/2*scale, (page-side)/2*scale
		right, bottom := left+side*scale, top+side*scale
		ink, outside := 0, 0
		for y := range img.Rect.Dy() {
			for x := range img.Rect.Dx() {
				i := img.PixOffset(x, y)
				// Anything darker than the paper is ink: the dots go from a
				// faint grey to near black.
				if img.Pix[i] >= 200 {
					continue
				}
				if x < left || x >= right || y < top || y >= bottom {
					outside++
					continue
				}
				ink++
			}
		}
		if ink < 1000 {
			t.Errorf("%v: %d pixels of ink in a %d×%d DIP box, want the dots", mode, ink, side, side)
		}
		if outside != 0 {
			t.Errorf("%v: %d pixels of ink outside the box", mode, outside)
		}
		t.Logf("%v: %d pixels of ink", mode, ink)
	}
}
