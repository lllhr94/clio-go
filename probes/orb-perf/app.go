package main

import (
	"math"
	"sort"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The simulated session page: a few paragraphs of a finished reply, and the
// orb where the next word would be written (ADR-0010). Nothing on the page
// changes while the orb turns, which is what the probes count: a frame of the
// orb paints the orb alone.

// maxFrames is how many frame intervals a run keeps, for its summary.
const maxFrames = 1 << 20

// probe is the page and the orb on it.
type probe struct {
	orb  *orbMotion
	box  ui.Element
	fps  float32
	size float32
	// last is when the orb last advanced, for its frame's delta.
	last time.Time
	// points, order and palette are reused by every frame, so that painting
	// the orb allocates nothing.
	points  []orbProjection
	order   []int
	palette [17]s.Color
	// frames are the times between the orb's frames, for the summary at the
	// end of a run: how steady the cadence was.
	frames []time.Duration
}

// newProbe makes the page with the orb in mode, size DIPs across, painting fps
// frames a second.
func newProbe(mode orbMode, size, fps float32) *probe {
	p := &probe{
		orb:    newOrbMotion(mode),
		fps:    fps,
		size:   size,
		points: make([]orbProjection, 0, orbCount),
		order:  make([]int, 0, orbCount),
	}
	// A ball made in a shape the orb stops in arrives as it does in the app:
	// a shape change, then rest.
	if mode.terminal() {
		p.orb.replayReveal()
	}
	return p
}

// paragraphs are the finished reply the orb sits after, static while it turns.
var paragraphs = []string{
	"这份材料一共有三章，主线是二〇二二年那次改版：作者先把旧版的排版问题列清楚，再说明新版为什么换掉了原来的表格实现。",
	"其中值得留意的是第二节。作者认为，读得快不快并不取决于字号，而取决于一行放得下多少字、段与段之间留多少空。他在脚注里给了一组对照数据，来自同一批读者的两轮测试。",
	"第三章更多是操作层面的建议：怎么在排长文时保住正文栏的宽度，怎么让表格边写边长时不来回跳列，以及遇到插图时留白的上下限。",
	"最后一页是附录，列了作者参考的排版手册和字体来源。有一点需要注意：附录里的链接是二〇二一年的，其中两个已经打不开了。",
}

// view makes the page.
func (a *probe) view() {
	page := s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Gap(16),
		s.Background(s.Palette.Background))
	ui.Column().Style(page).Children(func() {
		ui.Text("Clio").Style(s.FontSize(20), s.TextColor(s.Palette.Text))
		ui.Text("阅读总结 · 一份排版笔记").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		ui.Column().Style(s.Of(s.Gap(12), s.MaxWidth(640))).Children(func() {
			for _, text := range paragraphs {
				ui.Text(text).Style(s.FontSize(15), s.LineHeight(1.75), s.TextColor(s.Palette.Text))
			}
			// The orb sits where the next word will be written, the way a
			// character that has not been written yet would.
			ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
				a.box = ui.Box().
					Style(s.Of(s.Width(a.size), s.Height(a.size))).
					Draw(a.draw).
					Label("粒子球")
				ui.Text("正在想").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			})
		})
		// The six shapes of ADR-0010, and the four shapes the old app had
		// besides, to switch between without leaving the page.
		ui.Row().Style(s.Of(s.Gap(6), s.Wrap(true))).Children(func() {
			for _, m := range orbModes {
				ui.Button(m.String()).OnClick(func() { a.setMode(m) })
			}
		})
	})
}

// setMode turns the orb into another shape, painting it from the next frame on.
func (a *probe) setMode(m orbMode) {
	a.orb.change(m)
	a.box.Repaint()
}

// draw advances the orb to the frame's time and paints its dots: the port of
// the old app's ChatWorkOrbSurface.draw.
func (a *probe) draw(p *ui.Painter, r ui.Rect) {
	now := p.Now()
	delta := 0.0
	if !a.last.IsZero() {
		delta = now.Sub(a.last).Seconds()
		// maxFrames bounds the run's memory: at 40 frames a second this is
		// about seven hours of frames.
		if len(a.frames) < maxFrames {
			a.frames = append(a.frames, now.Sub(a.last))
		}
	}
	a.last = now

	still := p.ReduceMotion()
	switch {
	case still:
		if a.orb.needsFrame() {
			a.orb.settle()
		}
	case a.orb.needsFrame():
		a.orb.advance(delta)
	}

	size := min(r.W, r.H)
	if size > 0 {
		a.paint(p, r, size)
	}
	if !still && a.fps > 0 && a.orb.needsFrame() {
		p.AnimationFrameRate(a.fps)
	}
}

// paint draws the orb's dots, links and scan in the box r, in a square of size
// DIPs at its middle.
func (a *probe) paint(p *ui.Painter, r ui.Rect, size float32) {
	originX := r.X + (r.W-size)/2
	originY := r.Y + (r.H-size)/2
	at := func(pt orbUnitPoint) (float32, float32) {
		return originX + float32(pt.X)*size, originY + float32(pt.Y)*size
	}
	dip := func(unit float64) float32 { return float32(unit) * size }

	theme := p.Theme()
	ink := theme.Text
	dust := ink.Mix(theme.Background, 0.42)
	for i := range a.palette {
		a.palette[i] = dust.Mix(ink, float32(i)/float32(len(a.palette)-1))
	}
	// The old view lifted the ink by 1.22 where its dust was light, to keep
	// the dots apart in a light appearance. This palette's dust, a 42% mix
	// toward the paper, is never that light, so the lift stays at 1.
	lift := 1.0
	if float64(dust.R+dust.G+dust.B)/255 > 1.5 {
		lift = 1.22
	}

	points := a.points[:0]
	for _, particle := range a.orb.particles {
		points = append(points, project(particle))
	}
	a.points = points

	p.Clip(r, size/2, func() {
		if a.orb.scan >= 0.07 {
			for i := 1; i <= 26; i++ {
				from, to := a.orb.scanPoint(i-1), a.orb.scanPoint(i)
				x0, y0 := at(from.point)
				x1, y1 := at(to.point)
				depth := (from.depth + to.depth) / 2
				alpha := float32(a.orb.scan * (0.05 + 0.29*depth*depth))
				p.Line(x0, y0, x1, y1, dip(0.011), ink.Alpha(alpha))
			}
		}
		a.paintLinks(p, points, at, dip, ink)
		a.paintDots(p, points, at, dip, ink, lift)
	})
}

// paintLinks draws the lines between the nodes of the connecting shape, and
// the pulses that run along some of them.
func (a *probe) paintLinks(p *ui.Painter, points []orbProjection,
	at func(orbUnitPoint) (float32, float32), dip func(float64) float32, ink s.Color) {
	if len(a.orb.links) == 0 {
		return
	}
	width := max(0.009, 0.44/float64(a.size))
	var path ui.Path
	for _, link := range a.orb.links {
		if link.opacity < 0.02 {
			continue
		}
		a0, b0 := points[link.from], points[link.to]
		alpha := link.opacity * (0.22 + 0.35*(a0.depth+b0.depth)/2)
		bend := 0.14
		if (link.from+link.to)%2 == 0 {
			bend = -0.14
		}
		cx := (a0.point.X+b0.point.X)/2 - (b0.point.Y-a0.point.Y)*bend
		cy := (a0.point.Y+b0.point.Y)/2 + (b0.point.X-a0.point.X)*bend
		ax, ay := at(a0.point)
		bx, by := at(b0.point)
		ccx, ccy := at(orbUnitPoint{cx, cy})
		path.Reset()
		path.MoveTo(ax, ay)
		path.QuadTo(ccx, ccy, bx, by)
		p.StrokePath(&path, dip(width), ink.Alpha(float32(alpha*0.78)))
		if !link.pulses {
			continue
		}
		// A pulse runs the curve, fading in and out at its ends.
		offset := a.orb.now*0.64 + float64(link.from)*0.19 + float64(link.to)*0.037
		u := offset - float64(int64(offset))
		v := 1 - u
		control := 2 * u * v
		px := v*v*a0.point.X + control*cx + u*u*b0.point.X
		py := v*v*a0.point.Y + control*cy + u*u*b0.point.Y
		x, y := at(orbUnitPoint{px, py})
		radius := dip(max(0.019, 0.58/float64(a.size)))
		a.fillDot(p, x, y, radius, ink.Alpha(float32(alpha*math.Sin(math.Pi*u)*1.7)))
	}
}

// paintDots draws the dots, the far ones first, each at the size and color its
// depth and light give it.
func (a *probe) paintDots(p *ui.Painter, points []orbProjection,
	at func(orbUnitPoint) (float32, float32), dip func(float64) float32,
	ink s.Color, lift float64) {
	order := a.order[:0]
	for i := range points {
		order = append(order, i)
	}
	sort.Slice(order, func(i, j int) bool { return points[order[i]].depth < points[order[j]].depth })
	a.order = order

	for _, i := range order {
		point := points[i]
		// At chat size, foreground nodes stay legible and even subtle rings
		// hold a crisp optical floor.
		prominence := smooth((point.light*0.76 + point.depth*0.24 - 0.34) / 0.64)
		weight := 0.74
		if i%3 == 0 {
			weight = 0.94
		}
		weight += (1.30 - weight) * prominence
		radius := point.radius * (1 + 0.22*point.light)
		least := (0.36 + 0.30*prominence) / float64(a.size)
		radius = max(radius*(0.94+0.14*prominence), least)
		x, y := at(point.point)

		halo := smooth((point.light-0.54)/0.42) * point.opacity
		haloAlpha := 0.05
		if lift > 1 {
			haloAlpha = 0.08
		}
		a.fillDot(p, x, y, dip(radius*1.6), ink.Alpha(float32(halo*haloAlpha)))

		hue := smooth((point.light - 0.24) / 0.64)
		alpha := point.opacity * (0.72 + 0.44*point.light) * weight * lift
		color := a.palette[int(hue*16+0.5)]
		a.fillDot(p, x, y, dip(radius), color.Alpha(float32(alpha)))
	}
}

// fillDot fills the circle of radius at (x, y), and nothing fainter than a
// fiftieth of an opacity.
func (a *probe) fillDot(p *ui.Painter, x, y, radius float32, c s.Color) {
	if c.A < 5 || radius <= 0 {
		return
	}
	p.Fill(ui.Rect{X: x - radius, Y: y - radius, W: radius * 2, H: radius * 2}, c, radius)
}

// smooth maps v, clamped to 0..1, to an ease that starts and ends flat.
func smooth(v float64) float64 {
	t := min(1, max(0, v))
	return t * t * (3 - 2*t)
}
