package main

import (
	"fmt"
	"slices"
	"time"
)

// The cadence of the orb's frames over a run.
//
// A window's frame work is MyGo's own statistic (MYGO_FRAME_STATS: the
// animation, layout, paint and present of each frame, and how many nodes each
// measured, arranged, shaped, painted and reused), and the particles'
// arithmetic is the benchmarks. What neither shows is whether the frames came
// when the orb asked for them: this counts the time between them, and how many
// came late enough to show as a stutter.

// frameAt30 is how long a frame of 30 frames a second lasts.
const frameAt30 = time.Second / 30

// summary is the run's cadence, one line, printed when the window closes.
func (a *probe) summary() string {
	shape := fmt.Sprintf("orb %v, %v DIPs across, asked %.0f frames a second", a.orb.mode, a.size, a.fps)
	if len(a.frames) < 2 {
		return shape + ": no frames drew"
	}
	// The first second holds the window's own work (the swap chain, the mask
	// atlas, the first layout) and not the orb's; the frames after it are the
	// cadence a reader would feel.
	var elapsed time.Duration
	steady := len(a.frames)
	for i, d := range a.frames {
		if elapsed >= time.Second {
			steady = i
			break
		}
		elapsed += d
	}
	requested := frameAt30
	if a.fps > 0 {
		requested = time.Duration(float64(time.Second) / float64(a.fps))
	}
	line := fmt.Sprintf("%s: %d frames, %.1f a second; after the first second, %s",
		shape, len(a.frames), rate(a.frames), cadence(a.frames[steady:], requested))
	if longest(a.frames[steady:]) <= requested && longest(a.frames) > requested {
		line += fmt.Sprintf("; the longest frame of the run was a startup one, %.1f ms",
			ms(longest(a.frames)))
	}
	return line
}

// rate returns how many frames a second came between frames.
func rate(frames []time.Duration) float64 {
	var total time.Duration
	for _, d := range frames {
		total += d
	}
	if total == 0 {
		return 0
	}
	return float64(len(frames)) / total.Seconds()
}

// cadence describes the frames' spacing: the middle one, the slowest twentieth,
// the slowest of all, and how many came later than the frame the orb asked for,
// or later than two of them, which drops one.
func cadence(frames []time.Duration, requested time.Duration) string {
	if len(frames) == 0 {
		return "no frames"
	}
	var total time.Duration
	for _, d := range frames {
		total += d
	}
	average := total / time.Duration(len(frames))
	sorted := slices.Clone(frames)
	slices.Sort(sorted)
	percentile := func(p float64) time.Duration {
		i := int(p*float64(len(sorted)-1) + 0.5)
		return sorted[min(i, len(sorted)-1)]
	}
	over := func(limit time.Duration) int {
		n := 0
		for _, d := range frames {
			if d > limit {
				n++
			}
		}
		return n
	}
	return fmt.Sprintf("%d frames, %.1f a second, %.1f ms between (p50 %.1f, p95 %.1f, worst %.1f); "+
		"%d over the %.1f ms asked, %d over %.1f ms",
		len(frames), rate(frames), ms(average),
		ms(percentile(0.5)), ms(percentile(0.95)), ms(sorted[len(sorted)-1]),
		over(requested+time.Millisecond/10), ms(requested),
		over(2*requested), ms(2*requested))
}

// longest returns the longest of frames.
func longest(frames []time.Duration) time.Duration {
	longest := time.Duration(0)
	for _, d := range frames {
		longest = max(longest, d)
	}
	return longest
}

// ms returns d in milliseconds.
func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
