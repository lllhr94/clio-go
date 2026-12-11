// Command frametimes reads the frame statistics of a MyGo window
// (MYGO_FRAME_STATS=all) and summarizes them: how long a frame took and each of
// its parts, how many nodes laid themselves out and painted, and how big the
// area each frame redrew was.
//
//	orb-perf.exe -seconds 8 2> frames.log
//	go run ./cmd/frametimes frames.log
//
// It reads standard input when given no file.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// frameLine is the line MYGO_FRAME_STATS writes for a frame.
var frameLine = regexp.MustCompile(`frame (\d+) took ([0-9.]+) ms: animation ([0-9.]+), layout ([0-9.]+) ` +
	`\((\d+) measured, (\d+) arranged, (\d+) shaped\), paint ([0-9.]+) ` +
	`\((\d+) painted, (\d+) reused, (\d+) moved\), present ([0-9.]+)`)

// oneDamage is where the GPU redrew one rectangle of a frame, as "redrew 22×23
// at 20,354" or "redrew 203×203"; manyDamage several, as "redrew 2 rectangles
// of 28424 pixels in 635×81", whose width and height are their bounds.
var (
	oneDamage  = regexp.MustCompile(`redrew (\d+)×(\d+)`)
	manyDamage = regexp.MustCompile(`rectangles of \d+ pixels in (\d+)×(\d+)`)
)

// frame is one parsed line.
type frame struct {
	total, animation, layout, paint, present float64
	measured, arranged, shaped               int
	painted, reused, moved                   int
	damageW, damageH                         int
	damage                                   bool
}

// summary collects frames and reports them.
type summary struct {
	frames []frame
}

// add parses a log line, if it is a frame's.
func (s *summary) add(line string) {
	m := frameLine.FindStringSubmatch(line)
	if m == nil {
		return
	}
	number := func(i int) float64 {
		v, _ := strconv.ParseFloat(m[i], 64)
		return v
	}
	count := func(i int) int {
		v, _ := strconv.Atoi(m[i])
		return v
	}
	f := frame{
		total: number(2), animation: number(3), layout: number(4),
		measured: count(5), arranged: count(6), shaped: count(7),
		paint: number(8), painted: count(9), reused: count(10), moved: count(11),
		present: number(12),
	}
	if d := manyDamage.FindStringSubmatch(line); d != nil {
		f.damage = true
		f.damageW, _ = strconv.Atoi(d[1])
		f.damageH, _ = strconv.Atoi(d[2])
	} else if d := oneDamage.FindStringSubmatch(line); d != nil {
		f.damage = true
		f.damageW, _ = strconv.Atoi(d[1])
		f.damageH, _ = strconv.Atoi(d[2])
	}
	s.frames = append(s.frames, f)
}

// stat is how long one of a frame's parts took.
func (s *summary) stat(pick func(frame) float64) (avg, p50, p95, worst float64) {
	if len(s.frames) == 0 {
		return 0, 0, 0, 0
	}
	values := make([]float64, len(s.frames))
	total := 0.0
	for i, f := range s.frames {
		values[i] = pick(f)
		total += values[i]
	}
	sort.Float64s(values)
	percentile := func(p float64) float64 {
		i := int(p*float64(len(values)-1) + 0.5)
		return values[min(i, len(values)-1)]
	}
	return total / float64(len(values)), percentile(0.5), percentile(0.95), values[len(values)-1]
}

// write prints the summary.
func (s *summary) write(w io.Writer) {
	if len(s.frames) == 0 {
		fmt.Fprintln(w, "no frames in the log")
		return
	}
	fmt.Fprintf(w, "frames: %d\n", len(s.frames))
	fmt.Fprintf(w, "%-10s %8s %8s %8s %8s\n", "", "avg", "p50", "p95", "worst")
	for _, part := range []struct {
		name string
		pick func(frame) float64
	}{
		{"total", func(f frame) float64 { return f.total }},
		{"animation", func(f frame) float64 { return f.animation }},
		{"layout", func(f frame) float64 { return f.layout }},
		{"paint", func(f frame) float64 { return f.paint }},
		{"present", func(f frame) float64 { return f.present }},
	} {
		avg, p50, p95, worst := s.stat(part.pick)
		fmt.Fprintf(w, "%-10s %8.2f %8.2f %8.2f %8.2f ms\n", part.name, avg, p50, p95, worst)
	}

	measured, arranged, shaped := 0, 0, 0
	painted, reused, moved := 0, 0, 0
	laidOut := 0
	withDamage, whole := 0, 0
	damageW, damageH := []int{}, []int{}
	for _, f := range s.frames {
		measured += f.measured
		arranged += f.arranged
		shaped += f.shaped
		painted += f.painted
		reused += f.reused
		moved += f.moved
		if f.measured+f.arranged+f.shaped > 0 {
			laidOut++
		}
		if f.damage {
			withDamage++
			damageW = append(damageW, f.damageW)
			damageH = append(damageH, f.damageH)
		} else {
			whole++
		}
	}
	n := float64(len(s.frames))
	fmt.Fprintf(w, "nodes a frame: %.2f measured, %.2f arranged, %.2f shaped, %.2f painted, %.2f reused, %.2f moved\n",
		float64(measured)/n, float64(arranged)/n, float64(shaped)/n,
		float64(painted)/n, float64(reused)/n, float64(moved)/n)
	fmt.Fprintf(w, "frames that laid anything out: %d of %d\n", laidOut, len(s.frames))
	if withDamage > 0 {
		sort.Ints(damageW)
		sort.Ints(damageH)
		mid := func(v []int) int { return v[len(v)/2] }
		fmt.Fprintf(w, "frames redrawing part of the window: %d of %d, %d×%d pixels at the median (%d drew it whole)\n",
			withDamage, len(s.frames), mid(damageW), mid(damageH), whole)
	}
}

func main() {
	s := &summary{}
	if len(os.Args) > 1 {
		for _, name := range os.Args[1:] {
			f, err := os.Open(name)
			if err != nil {
				fmt.Fprintln(os.Stderr, "frametimes:", err)
				os.Exit(1)
			}
			s.read(f)
			f.Close()
		}
		s.write(os.Stdout)
		return
	}
	s.read(os.Stdin)
	s.write(os.Stdout)
}

// read parses every frame line of r.
func (s *summary) read(r io.Reader) {
	scan := bufio.NewScanner(r)
	scan.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scan.Scan() {
		s.add(strings.TrimRight(scan.Text(), "\r"))
	}
	if err := scan.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "frametimes:", err)
		os.Exit(1)
	}
}
