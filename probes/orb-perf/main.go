// Command orb-perf draws the ink orb of ADR-0010 in a simulated session page:
// 120 dots on a turning sphere, from the old app's ChatWorkOrbMotion.
//
//	go run . -mode thinking -size 22 -fps 30
//
// The page is static while the orb turns, which is the point: the frames the
// orb asks for paint it alone, and lay nothing out again. probes/orb-perf reads
// them with MyGo's own frame statistics (MYGO_FRAME_STATS) and with a Tester's
// counts (ui.Stats).
package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// windowW and windowH are the size of the probe's window in DIPs.
const (
	windowW, windowH = 820, 720
)

func main() {
	mode := flag.String("mode", "thinking", "shape the orb starts in: "+modeNames())
	size := flag.Float64("size", 22, "size of the orb in DIPs, about a character of the reply at 22")
	fps := flag.Float64("fps", 30, "frames a second the orb asks for: 30 as ADR-0010 says, 18 when saving power, 0 rests it")
	seconds := flag.Float64("seconds", 0, "close the window after this many seconds, 0 to wait for its close button")
	flag.Parse()

	m, ok := orbModeNamed(*mode)
	if !ok {
		log.Fatalf("orb-perf: -mode %q is not one of %s", *mode, modeNames())
	}
	if *fps < 0 || *size <= 0 {
		log.Fatalf("orb-perf: -fps must not be negative and -size must be positive")
	}
	p := newProbe(m, float32(*size), float32(*fps))
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:   "Clio 粒子球探针",
			Width:   windowW,
			Height:  windowH,
			Content: ui.View(p.view),
		})
		if *seconds > 0 {
			time.AfterFunc(time.Duration(*seconds*float64(time.Second)), w.Close)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	fmt.Println(p.summary())
}
