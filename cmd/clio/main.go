package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lllhr94/clio-go/cmd/clio/theme"
	"github.com/lllhr94/clio-go/internal/localnode"
)

func main() {
	dir := flag.String("data-dir", "", "Clio data directory (defaults to your user configuration directory)")
	demo := flag.Bool("demo", false, "use an offline demo model and a separate data directory")
	flag.Parse()
	if err := run(*dir, *demo); err != nil {
		log.Fatal(err)
	}
}

func run(dir string, demo bool) error {
	if dir == "" {
		userDir, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(userDir, "clio-go", "client")
	}
	if demo {
		dir = filepath.Join(dir, "demo")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var n *localnode.Node
	var err error
	if demo {
		n, err = localnode.Open(ctx, dir, demoEngine{}, demoApproval())
	} else {
		n, err = localnode.Open(ctx, dir, nil)
	}
	if err != nil {
		return fmt.Errorf("打开本机节点失败: %w", err)
	}
	defer n.Close()
	a, err := newApplication(ctx, n, demo, mygo.App.WhenReady)
	if err != nil {
		return err
	}
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title: "Clio", Width: theme.WindowWidth, Height: theme.WindowHeight,
			MinWidth: theme.WindowMinWidth, MinHeight: theme.WindowMinHeight, Content: ui.View(a.view),
		})
		w.OnClosed(mygo.App.Quit)
		a.startPolling()
	})
	err = mygo.App.Run()
	cancel()
	a.workers.Wait()
	return err
}

func buildVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			return v
		}
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" {
				const shortRevision = 12
				return "开发版 · " + setting.Value[:min(shortRevision, len(setting.Value))]
			}
		}
	}
	return "开发版"
}
