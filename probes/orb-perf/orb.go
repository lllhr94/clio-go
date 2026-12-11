package main

import (
	"math"
	"sort"
	"strings"
)

// The orb of ADR-0010: 120 ink dots on a turning sphere, one shape per state.
//
// orbMotion is a port of the old app's ChatWorkOrbMotion
// (F:\work\Antigravity\Clio\App\Sources\Reading\ChatWorkOrbMotion.swift), the
// 0.38 particle ball: the same seeds, the same targets, the same easing and the
// same link bookkeeping. Positions are pure arithmetic and carry no UI types,
// so the probe measures them without a window.

// orbMode is one of the shapes the orb takes.
type orbMode int

const (
	orbWaiting orbMode = iota
	orbThinking
	orbSearching
	orbWorking
	orbWriting
	orbConnecting
	orbApproval
	orbComplete
	orbStopped
	orbError
)

// orbModes are every shape, in the order above.
var orbModes = []orbMode{
	orbWaiting, orbThinking, orbSearching, orbWorking,
	orbWriting, orbConnecting, orbApproval, orbComplete, orbStopped, orbError,
}

// terminal reports whether the shape is one the orb stops in.
func (m orbMode) terminal() bool {
	return m == orbComplete || m == orbStopped || m == orbError
}

// String names the mode, for flags and logs.
func (m orbMode) String() string {
	switch m {
	case orbWaiting:
		return "waiting"
	case orbThinking:
		return "thinking"
	case orbSearching:
		return "searching"
	case orbWorking:
		return "working"
	case orbWriting:
		return "writing"
	case orbConnecting:
		return "connecting"
	case orbApproval:
		return "approval"
	case orbComplete:
		return "complete"
	case orbStopped:
		return "stopped"
	case orbError:
		return "error"
	}
	return "unknown"
}

// orbModeNamed returns the mode with the given name, and false for a name no
// mode has.
func orbModeNamed(name string) (orbMode, bool) {
	for _, m := range orbModes {
		if m.String() == name {
			return m, true
		}
	}
	return orbWaiting, false
}

// modeNames lists the shapes, for the flags' help.
func modeNames() string {
	names := make([]string, len(orbModes))
	for i, m := range orbModes {
		names[i] = m.String()
	}
	return strings.Join(names, ", ")
}

const (
	// orbCount is how many dots the ball is made of.
	orbCount = 120
	// orbNodes is how many of them are nodes of the connecting shape.
	orbNodes = 22
	// orbMorph is how long a change from one shape to the next takes.
	orbMorph = 1.24
	// orbTurn is a full turn, in radians.
	orbTurn = 2 * math.Pi
)

// orbGolden is the golden angle, which scatters the dots evenly.
var orbGolden = math.Pi * (3 - math.Sqrt(5))

// orbVector is a point or a direction in the orb's space, in a sphere of
// radius 1: z is toward the viewer.
type orbVector struct{ X, Y, Z float64 }

// sub returns v - o.
func (v orbVector) sub(o orbVector) orbVector {
	return orbVector{v.X - o.X, v.Y - o.Y, v.Z - o.Z}
}

// orbParticle is one dot: where it is, how opaque, how big and how lit.
type orbParticle struct {
	position orbVector
	opacity  float64
	radius   float64
	light    float64
}

// move eases the particle toward target by amount, in place.
func (p *orbParticle) move(toward orbParticle, by float64) {
	p.position.X += (toward.position.X - p.position.X) * by
	p.position.Y += (toward.position.Y - p.position.Y) * by
	p.position.Z += (toward.position.Z - p.position.Z) * by
	p.opacity += (toward.opacity - p.opacity) * by
	p.radius += (toward.radius - p.radius) * by
	p.light += (toward.light - p.light) * by
}

// orbProjection is a particle as the screen shows it, on a square unit canvas
// whose middle is (0.5, 0.5).
type orbProjection struct {
	point   orbUnitPoint
	depth   float64
	radius  float64
	opacity float64
	light   float64
}

// orbUnitPoint is a point of the unit canvas.
type orbUnitPoint struct{ X, Y float64 }

// project puts a particle on the unit canvas, nearer dots bigger and more
// opaque.
func project(p orbParticle) orbProjection {
	z := p.position.Z
	depth := unit((z + 1) * 0.5)
	scale := 0.417 / (1 - 0.17*z)
	return orbProjection{
		point:   orbUnitPoint{0.5 + scale*p.position.X, 0.5 + scale*p.position.Y},
		depth:   depth,
		radius:  p.radius * (0.61 + 0.64*depth),
		opacity: p.opacity * (0.28 + 0.72*math.Pow(depth, 1.25)),
		light:   p.light,
	}
}

// unit clamps v to 0..1.
func unit(v float64) float64 { return min(1, max(0, v)) }

// orbLink is a line between two nodes of the connecting shape.
type orbLink struct {
	from, to int
	strength float64
	opacity  float64
	pulses   bool
}

// orbSeed is where one dot starts from, the same for every shape: its share of
// the sphere, and the jitters that keep it from lining up with its neighbours.
type orbSeed struct {
	index     int
	latitude  float64
	longitude float64
	row       float64
	y         float64
	jitter    float64
	phase     float64
	grain     float64
}

// orbSeeds are where the dots start: a grid of rows and columns across the
// sphere, made once.
var orbSeeds = func() []orbSeed {
	seeds := make([]orbSeed, orbCount)
	for index := range seeds {
		row := float64(index / 15)
		seeds[index] = orbSeed{
			index:     index,
			latitude:  math.Cos((row + 0.57) * math.Pi / 8.1),
			longitude: float64(index%15) / 15 * orbTurn,
			row:       row,
			y:         1 - 2*((float64(index)+0.5)/float64(orbCount)),
			jitter:    orbHash(index, 1),
			phase:     orbHash(index, 3) * orbTurn,
			grain:     0.009 + orbHash(index, 4)*0.010,
		}
	}
	return seeds
}()

// orbRotation turns the sphere by a tilt and a yaw, and places dots on it.
type orbRotation struct {
	cy, sy, cx, sx float64
}

// orientation returns the rotation a shape turns at time t.
func newOrbRotation(tilt, yaw float64) orbRotation {
	return orbRotation{cy: math.Cos(yaw), sy: math.Sin(yaw), cx: math.Cos(tilt), sx: math.Sin(tilt)}
}

// apply turns (x, y, z) by the rotation.
func (r orbRotation) apply(x, y, z float64) orbVector {
	forward := z*r.cy - x*r.sy
	return orbVector{x*r.cy + z*r.sy, y*r.cx - forward*r.sx, y*r.sx + forward*r.cx}
}

// sphere places a dot at latitude y, longitude and the given radius from the
// middle of the sphere.
func (r orbRotation) sphere(y, longitude, radius, opacity, grain, light float64) orbParticle {
	band := radius * math.Sqrt(max(0, 1-y*y))
	return orbParticle{
		position: r.apply(band*math.Cos(longitude), y*radius, band*math.Sin(longitude)),
		opacity:  opacity,
		radius:   grain,
		light:    light,
	}
}

// orbMotion is the ball's state: its shape, its dots, its links, and how far
// its shape change has come.
type orbMotion struct {
	mode      orbMode
	particles []orbParticle
	links     []orbLink
	scan      float64
	now       float64
	age       float64
	nextLink  float64
}

// newOrbMotion makes the orb in mode, in that shape at rest.
func newOrbMotion(mode orbMode) *orbMotion {
	m := &orbMotion{mode: mode, particles: make([]orbParticle, 0, orbCount), now: 0.74, age: orbMorph}
	m.settle()
	return m
}

// needsFrame reports whether the orb still moves: a shape change in progress,
// or a shape that turns forever.
func (m *orbMotion) needsFrame() bool { return !m.mode.terminal() || m.age < orbMorph }

// change starts a change to the next shape.
func (m *orbMotion) change(to orbMode) {
	if m.mode == to {
		return
	}
	m.mode = to
	m.age = 0
	m.nextLink = 0
}

// replayReveal starts a terminal shape's arrival again.
func (m *orbMotion) replayReveal() {
	m.age = 0
	m.nextLink = 0
}

// settle puts every dot where the shape puts it, with no easing, and drops the
// links of the shape before.
func (m *orbMotion) settle() {
	m.age = orbMorph
	rotation := m.orientation()
	// A ball made in a shape with links joins them before anything moved: it
	// needs its dots where the shape puts them first, as every settle does at
	// its end.
	fresh := len(m.particles) < len(orbSeeds)
	if fresh {
		m.particles = append(m.particles, make([]orbParticle, len(orbSeeds)-len(m.particles))...)
	}
	if m.mode == orbSearching {
		m.scan = 1
	} else {
		m.scan = 0
	}
	m.links = m.links[:0]
	if m.mode == orbConnecting {
		if fresh {
			for i, seed := range orbSeeds {
				m.particles[i] = m.target(seed, rotation)
			}
		}
		m.refreshLinks()
		for i := range m.links {
			m.links[i].opacity = m.links[i].strength
		}
	}
	for i, seed := range orbSeeds {
		m.particles[i] = m.target(seed, rotation)
	}
}

// advance moves the orb on by seconds, at most 60 ms, easing every dot toward
// where its shape puts it now.
func (m *orbMotion) advance(seconds float64) {
	if !m.needsFrame() {
		return
	}
	dt := min(0.06, max(0, seconds))
	m.now += dt
	m.age += dt
	if !m.needsFrame() {
		m.settle()
		return
	}

	amount := 1 - math.Exp(-dt*7.4)
	rotation := m.orientation()
	for i, seed := range orbSeeds {
		m.particles[i].move(m.target(seed, rotation), amount)
	}
	if m.mode == orbSearching {
		m.scan += (1 - m.scan) * amount
	} else {
		m.scan -= m.scan * amount
	}
	if m.mode == orbConnecting && m.now >= m.nextLink {
		m.refreshLinks()
	}
	for i := range m.links {
		link := &m.links[i]
		goal := 0.0
		if m.mode == orbConnecting {
			goal = link.strength
		}
		fade := 1 - math.Exp(-dt*4.5)
		if goal > link.opacity {
			fade = 1 - math.Exp(-dt*6.7)
		}
		link.opacity += (goal - link.opacity) * fade
	}
	connecting := m.mode == orbConnecting
	links := m.links[:0]
	for _, link := range m.links {
		if (!connecting || link.strength == 0) && link.opacity < 0.008 {
			continue
		}
		links = append(links, link)
	}
	m.links = links
}

// scanPoint returns a point of the light that sweeps the searching shape, the
// i-th of 27 along a spiral.
func (m *orbMotion) scanPoint(i int) orbProjection {
	latitude := 0.30 + float64(i)/26*(math.Pi-0.60)
	span := 0.94 * math.Sin(latitude)
	angle := m.now * 2.20
	return project(orbParticle{
		position: orbVector{span * math.Sin(angle), 0.94 * math.Cos(latitude), span * math.Cos(angle)},
		opacity:  1,
		radius:   0.009,
		light:    1,
	})
}

// orientation returns the turn of the current shape at the moment.
func (m *orbMotion) orientation() orbRotation {
	switch m.mode {
	case orbWaiting:
		return newOrbRotation(0.20, 0.19*math.Sin(m.now*0.64))
	case orbThinking:
		return newOrbRotation(0.34, m.now*0.43)
	case orbSearching:
		return newOrbRotation(0.23, m.now*0.66)
	case orbWorking:
		return newOrbRotation(0.53, m.now*0.51)
	case orbWriting:
		return newOrbRotation(0.27, m.now*0.48)
	case orbConnecting:
		return newOrbRotation(0.28, m.now*0.52)
	}
	return newOrbRotation(0, 0)
}

// target returns where seed belongs in the current shape at the moment.
func (m *orbMotion) target(seed orbSeed, r orbRotation) orbParticle {
	i, fraction, grain := seed.index, float64(seed.index), seed.grain
	switch m.mode {
	case orbWaiting:
		outer := i < 72
		progress := fraction / 72
		rate, sheenRate := 0.34, 1.15
		if !outer {
			progress, rate, sheenRate = (fraction-72)/48, -0.44, -1.35
		}
		angle := orbTurn*progress + m.now*rate
		breath := math.Sin(m.now * 1.8)
		radius := 0.58 - 0.071*breath
		if outer {
			radius = 0.89 + 0.057*breath
		}
		sheen := orbWave(angle*2 - m.now*sheenRate)
		opacity, light := 0.62, 0.56
		if outer {
			opacity, light = 0.78, 0.44
		}
		return orbParticle{
			position: r.apply(radius*math.Cos(angle), radius*math.Sin(angle), 0.038*math.Sin(3*angle+seed.phase)),
			opacity:  opacity + 0.16*sheen,
			radius:   grain * (1.06 + 0.16*sheen),
			light:    light + 0.30*sheen,
		}
	case orbThinking:
		direction := 1.0
		if seed.index/15%2 == 0 {
			direction = -1
		}
		angle := seed.longitude + direction*(m.now*0.53+0.15*math.Sin(m.now*1.17))
		shimmer := orbWave(angle + seed.phase*0.26)
		return r.sphere(seed.latitude, angle, 0.94,
			0.72+0.22*orbWave(seed.row*0.80-m.now*1.65),
			grain*(1.06+0.16*shimmer),
			0.36+0.54*shimmer)
	case orbSearching:
		point := r.sphere(seed.y, fraction*orbGolden, 0.94, 0.34, grain, 0)
		longitude := math.Atan2(point.position.X, point.position.Z)
		shine := math.Pow(max(0, math.Cos(longitude-m.now*2.20)), 16)
		point.opacity += 0.59 * shine
		point.radius *= 1 + 0.54*shine
		point.light = 0.17 + 0.83*shine
		return point
	case orbWorking:
		arm := float64(i%3) / 3
		progress := float64(i/3) / 39
		y := -0.92 + progress*1.84 + 0.034*math.Sin(m.now*2.9+seed.phase)
		twist := orbTurn*(arm+0.97*progress) + m.now*(1.11+0.48*math.Cos(progress*orbTurn))
		pulse := orbWave(twist - m.now*2.8)
		return r.sphere(y, twist, 0.91+0.08*math.Sin(twist*2),
			0.44+0.46*pulse,
			grain*(1+0.36*pulse),
			0.35+0.65*pulse)
	case orbWriting:
		angle := fraction*orbGolden + 0.15*math.Sin(m.now*1.7+seed.phase*0.33)
		ripple := math.Sin(2.22*angle + seed.y*3.2 - m.now*3.9)
		radius := 0.94 + 0.165*ripple*math.Sqrt(max(0, 1-seed.y*seed.y))
		crest := max(0, ripple)
		crest *= crest
		return r.sphere(seed.y, angle, radius,
			0.38+0.52*crest,
			grain*(1+0.41*crest),
			0.19+0.81*crest)
	case orbConnecting:
		if i < orbNodes {
			y := 0.91 - (fraction+0.5)/float64(orbNodes)*1.82 + 0.12*math.Sin(m.now*1.13+seed.phase)
			radius := 0.69 + seed.jitter*0.14 + 0.035*math.Sin(m.now*1.31+seed.phase)
			angle := fraction*orbGolden + m.now*(0.22+seed.jitter*0.23)
			return r.sphere(y, angle, radius, 0.86, 0.017+0.007*seed.jitter, 0.90)
		}
		dust := float64(i - orbNodes)
		y := 1 - 2*(dust+0.5)/float64(orbCount-orbNodes)
		drift := newOrbRotation(0.27, m.now*0.68)
		radius := 0.97 + 0.023*math.Sin(m.now*1.9+seed.phase)
		return drift.sphere(y, dust*orbGolden, radius,
			0.34+0.15*seed.jitter, grain, 0.11)
	case orbApproval:
		if i < 94 {
			angle := float64(i%2)*math.Pi + 0.22 + float64(i/2)/46*(math.Pi-0.44)
			radius := 0.84 + 0.027*math.Sin(m.now*1.8)
			return orbParticle{
				position: orbVector{radius * math.Cos(angle), radius * math.Sin(angle), 0.12 + 0.06*math.Cos(angle)},
				opacity:  0.53,
				radius:   0.010 + grain*0.31,
				light:    0.75,
			}
		}
		n := i - 94
		x := 0.13
		if n%2 == 0 {
			x = -0.13
		}
		return orbParticle{
			position: orbVector{x, (float64(n/2) - 5.5) * 0.045, 0.31},
			opacity:  0.75,
			radius:   0.022,
			light:    1,
		}
	}
	return m.terminal(seed)
}

// terminal returns where seed belongs in a shape the orb stops in.
func (m *orbMotion) terminal(seed orbSeed) orbParticle {
	const rim = 84
	n := seed.index - rim
	if n < 0 {
		// Every rim dot spans a whole turn: even the top right of the
		// error ring, which a partial turn would leave empty.
		angle := orbTurn * (float64(seed.index) + 0.5) / rim
		spread := 0.0
		if m.mode == orbError {
			spread = (seed.jitter - 0.5) * 0.084
		}
		spring := 0.0
		if m.needsFrame() {
			spring = math.Sin(m.age*6.4) * math.Exp(-m.age*3.6) * 0.06
		}
		radius := 0.79 + spread + spring
		shape := func(v float64) float64 {
			if m.mode == orbStopped {
				return math.Copysign(math.Pow(math.Abs(v), 0.62), v)
			}
			return v
		}
		opacity, grain, light := 0.51, 0.88, 0.73
		if m.mode == orbStopped {
			opacity, grain, light = 0.68, 0.96, 0.62
		}
		return orbParticle{
			position: orbVector{radius * shape(math.Cos(angle)), radius * shape(math.Sin(angle)), 0.14},
			opacity:  opacity,
			radius:   seed.grain * grain,
			light:    light,
		}
	}
	switch m.mode {
	case orbComplete:
		progress := (float64(n) + 0.5) / (orbCount - rim)
		down := min(1, progress/0.38)
		up := max(0, (progress-0.38)/0.62)
		return orbParticle{
			position: orbVector{-0.34 + 0.24*down + 0.47*up, 0.01 + 0.22*down - 0.51*up, 0.32},
			opacity:  0.91,
			radius:   0.015 + seed.grain*0.22,
			light:    1,
		}
	case orbStopped:
		return orbParticle{
			position: orbVector{(float64(n%6) - 2.5) * 0.086, (float64(n/6) - 2.5) * 0.086, 0.30},
			opacity:  0.80,
			radius:   0.015,
			light:    0.94,
		}
	}
	if n < 26 {
		x := 0.023
		if n%2 == 0 {
			x = -0.023
		}
		return orbParticle{
			position: orbVector{x, -0.38 + float64(n/2)*0.036, 0.34},
			opacity:  0.80,
			radius:   0.015,
			light:    1,
		}
	}
	dot := n - 26
	opacity := 0.80
	if dot == 9 {
		opacity = 0
	}
	return orbParticle{
		position: orbVector{float64(dot%3-1) * 0.036, 0.30 + float64(dot/3)*0.034, 0.34},
		opacity:  opacity,
		radius:   0.015,
		light:    1,
	}
}

// refreshLinks joins nearby nodes of the connecting shape, at most 18 links,
// and keeps at most four of them pulsing.
func (m *orbMotion) refreshLinks() {
	const (
		join  = 0.68 * 0.68
		leave = 0.86 * 0.86
	)
	slots := 18
	pairs := make(map[int]int, len(m.links))
	for i := range m.links {
		link := &m.links[i]
		pairs[link.from*orbNodes+link.to] = i
		distance := m.squaredDistance(link.from, link.to)
		if link.strength > 0 && distance < leave {
			link.strength = orbLinkStrength(distance, leave)
			slots--
		} else {
			link.strength = 0
		}
	}

	if slots > 0 {
		candidates := orbCandidates[:0]
		for from := 0; from < orbNodes-1; from++ {
			for to := from + 1; to < orbNodes; to++ {
				key := from*orbNodes + to
				if i, ok := pairs[key]; ok && m.links[i].strength > 0 {
					continue
				}
				distance := m.squaredDistance(from, to)
				if distance < join {
					candidates = append(candidates, orbCandidate{from, to, key, distance})
				}
			}
		}
		sort.Slice(candidates, func(a, b int) bool {
			if candidates[a].distance != candidates[b].distance {
				return candidates[a].distance < candidates[b].distance
			}
			return candidates[a].key < candidates[b].key
		})
		orbCandidates = candidates
		for _, c := range candidates[:min(slots, len(candidates))] {
			strength := orbLinkStrength(c.distance, leave)
			if i, ok := pairs[c.key]; ok {
				m.links[i].strength = strength
			} else {
				m.links = append(m.links, orbLink{from: c.from, to: c.to, strength: strength})
			}
		}
	}

	pulses := 0
	for i := range m.links {
		if !m.links[i].pulses {
			continue
		}
		if m.links[i].strength > 0 || m.links[i].opacity > 0.10 {
			pulses++
		} else {
			m.links[i].pulses = false
		}
	}
	for i := range m.links {
		if pulses >= 4 {
			break
		}
		if m.links[i].strength > 0 && !m.links[i].pulses {
			m.links[i].pulses = true
			pulses++
		}
	}
	m.nextLink = m.now + 0.13
}

// orbCandidate is a link refreshLinks may add: two nodes, their key, and how
// near they are.
type orbCandidate struct {
	from, to, key int
	distance      float64
}

// orbCandidates holds the links refreshLinks may add, reused between calls so
// that a frame allocates nothing.
var orbCandidates []orbCandidate

// squaredDistance returns the squared distance between two dots.
func (m *orbMotion) squaredDistance(a, b int) float64 {
	delta := m.particles[a].position.sub(m.particles[b].position)
	return delta.X*delta.X + delta.Y*delta.Y + delta.Z*delta.Z
}

// orbLinkStrength returns how strongly two dots this far apart join.
func orbLinkStrength(distance, limit float64) float64 {
	return 0.24 + 0.76*min(1, max(0, (limit-distance)/0.62))
}

// orbWave maps an angle to 0..1, slowly at its ends.
func orbWave(angle float64) float64 { return (1 + math.Sin(angle)) * 0.5 }

// orbHash is the jitter of dot index under salt: fixed, so that every run
// draws the same ball.
func orbHash(index, salt int) float64 {
	bucket := (index*(salt*8+19) + salt*23 + 11) % 127
	return float64(bucket) / 127.0
}
