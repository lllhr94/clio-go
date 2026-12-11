package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The particle work of a frame, timed on its own: the position of every dot in
// its shape, eased from where it was, and its projection onto the canvas. A
// frame at 30 frames a second has 33.3 ms, of which this is the arithmetic.

// BenchmarkAdvance is one frame of the orb's motion: where each of the 120 dots
// belongs, and how far it has moved toward it.
func BenchmarkAdvance(b *testing.B) {
	for _, mode := range orbModes {
		mode := mode
		b.Run(mode.String(), func(b *testing.B) {
			orb := newOrbMotion(mode)
			// A shape the orb stops in settles and asks for no frames:
			// replay its arrival each frame, as first showing it does.
			replay := mode.terminal()
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				if replay {
					orb.replayReveal()
				}
				orb.advance(1.0 / 30)
			}
		})
	}
}

// BenchmarkProject is the projection of the 120 dots of a frame.
func BenchmarkProject(b *testing.B) {
	orb := newOrbMotion(orbThinking)
	for range 30 {
		orb.advance(1.0 / 30)
	}
	points := make([]orbProjection, 0, orbCount)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		points = points[:0]
		for _, particle := range orb.particles {
			points = append(points, project(particle))
		}
	}
	_ = points
}

// BenchmarkFrame is a frame's whole arithmetic: advance, then project.
func BenchmarkFrame(b *testing.B) {
	orb := newOrbMotion(orbThinking)
	points := make([]orbProjection, 0, orbCount)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		orb.advance(1.0 / 30)
		points = points[:0]
		for _, particle := range orb.particles {
			points = append(points, project(particle))
		}
	}
	_ = points
}

// BenchmarkPageFrame is a frame of the page laid out and painted into a scene
// in memory (ui.Recorder): the orb turning on the static page, with no window
// and no GPU, which bounds what the orb's frames cost above the particles'
// arithmetic. The frames come at 60 refreshes a second, of which the orb, at
// 30 frames a second, paints every other one.
func BenchmarkPageFrame(b *testing.B) {
	p := newProbe(orbThinking, 22, 30)
	r := ui.NewRecorder(func() { p.view() }, ui.RecorderOptions{
		Width: windowW, Height: windowH, Scale: 2, FrameRate: 60,
	})
	defer r.Close()
	// The first frame lays the page out; only the orb's frames follow.
	r.Frame(0, nil)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		r.Frame(time.Duration(i+2)*time.Second/60, nil)
	}
}
