package main

import (
	"math"
	"testing"
)

// The tests of the old app's ChatWorkOrbMotionTests, ported: a change to the
// error shape settles into a closed ring of all 24 sectors, and the connecting
// shape keeps at most 18 links, nearby, at most four of them pulsing.

func TestErrorMorphSettlesIntoAClosedRing(t *testing.T) {
	orb := newOrbMotion(orbConnecting)
	if len(orb.links) == 0 {
		t.Fatal("the connecting shape has no links")
	}
	orb.change(orbError)
	if !orb.needsFrame() {
		t.Fatal("the change to the error shape needs no frame")
	}
	for range 45 {
		orb.advance(1.0 / 30)
	}

	if orb.needsFrame() {
		t.Error("the error shape never settles")
	}
	if len(orb.links) != 0 {
		t.Errorf("the error shape still has %d links", len(orb.links))
	}
	if got := len(orb.particles); got != orbCount {
		t.Fatalf("the ball has %d dots, want %d", got, orbCount)
	}
	sectors := map[int]bool{}
	for _, p := range orb.particles {
		position := p.position
		if math.Hypot(position.X, position.Y) < 0.7 || !(p.opacity > 0) {
			continue
		}
		angle := math.Atan2(position.Y, position.X) + math.Pi
		sectors[int(angle/(2*math.Pi)*24)%24] = true
	}
	if len(sectors) != 24 {
		t.Errorf("the ring covers %d of its 24 sectors: %v", len(sectors), sectors)
	}
}

func TestConnectingKeepsNearbyLinksAndAtMostFourPulses(t *testing.T) {
	orb := newOrbMotion(orbConnecting)
	for frame := range 160 {
		orb.advance(1.0 / 30)
		linked, pulsing := 0, 0
		seen := map[int]bool{}
		for _, link := range orb.links {
			if link.strength > 0 {
				linked++
			}
			if link.pulses {
				pulsing++
			}
			key := link.from*orbCount + link.to
			if seen[key] {
				t.Fatalf("frame %d: node %d links to node %d twice", frame, link.from, link.to)
			}
			seen[key] = true
		}
		if linked > 18 {
			t.Fatalf("frame %d: %d links, want at most 18", frame, linked)
		}
		if pulsing > 4 {
			t.Fatalf("frame %d: %d pulses, want at most 4", frame, pulsing)
		}
	}
	orb.change(orbWaiting)
	for range 45 {
		orb.advance(1.0 / 30)
	}
	if len(orb.links) != 0 {
		t.Errorf("the waiting shape still has %d links", len(orb.links))
	}
	if !orb.needsFrame() {
		t.Error("the waiting shape, which turns forever, needs no frame")
	}
}

// TestEveryShapeSettlesInOneValuePerDot guards the port's arithmetic: every
// shape, settled, has 120 dots whose numbers are real, and the shapes the orb
// stops in stop asking for frames.
func TestEveryShapeSettlesInOneValuePerDot(t *testing.T) {
	for _, mode := range orbModes {
		orb := newOrbMotion(orbWaiting)
		orb.change(mode)
		for range 45 {
			orb.advance(1.0 / 30)
		}
		if got := len(orb.particles); got != orbCount {
			t.Fatalf("%v: %d dots, want %d", mode, got, orbCount)
		}
		for i, p := range orb.particles {
			for _, v := range []float64{p.position.X, p.position.Y, p.position.Z,
				p.opacity, p.radius, p.light} {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatalf("%v: dot %d is %+v", mode, i, p)
				}
			}
		}
		wantFrame := !mode.terminal()
		if orb.needsFrame() != wantFrame {
			t.Errorf("%v: needs a frame %v, want %v", mode, orb.needsFrame(), wantFrame)
		}
		if mode == orbConnecting && len(orb.links) == 0 {
			t.Error("the connecting shape settled with no links")
		}
		if mode != orbConnecting && len(orb.links) != 0 {
			t.Errorf("%v settled with %d links", mode, len(orb.links))
		}
	}
}

// TestOrbIsDeterministic checks that two orbs of the same shape, advanced by
// the same frames, are the same: the seeds and the hash have no randomness,
// which is what makes the benchmarks repeatable.
func TestOrbIsDeterministic(t *testing.T) {
	one, two := newOrbMotion(orbThinking), newOrbMotion(orbThinking)
	for range 60 {
		one.advance(1.0 / 30)
		two.advance(1.0 / 30)
	}
	for i := range one.particles {
		if one.particles[i] != two.particles[i] {
			t.Fatalf("dot %d: %+v and %+v", i, one.particles[i], two.particles[i])
		}
	}
}

// TestProjectionPutsTheFrontDotInTheMiddle checks the unit canvas: a dot at
// the front of the sphere lands in the middle, nearer dots are bigger, and
// dots off the sphere's edge stay in the canvas.
func TestProjectionPutsTheFrontDotInTheMiddle(t *testing.T) {
	front := project(orbParticle{position: orbVector{0, 0, 1}, opacity: 1, radius: 1, light: 1})
	if x, y := front.point.X, front.point.Y; math.Abs(x-0.5) > 1e-9 || math.Abs(y-0.5) > 1e-9 {
		t.Errorf("the front dot is at (%v, %v), want the middle", x, y)
	}
	if front.depth != 1 || math.Abs(front.opacity-1) > 1e-9 {
		t.Errorf("the front dot has depth %v and opacity %v, want 1 and 1", front.depth, front.opacity)
	}
	back := project(orbParticle{position: orbVector{0, 0, -1}, opacity: 1, radius: 1, light: 1})
	if back.radius >= front.radius || back.opacity >= front.opacity {
		t.Errorf("the back dot (%v, %v) is not smaller and fainter than the front one (%v, %v)",
			back.radius, back.opacity, front.radius, front.opacity)
	}
	edge := project(orbParticle{position: orbVector{1, 1, 0}, opacity: 1, radius: 1, light: 1})
	if edge.point.X < 0 || edge.point.X > 1 || edge.point.Y < 0 || edge.point.Y > 1 {
		t.Errorf("a dot on the sphere's edge is off the canvas: %+v", edge.point)
	}
}
