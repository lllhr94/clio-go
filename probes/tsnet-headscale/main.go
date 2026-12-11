// Command tsnet-headscale checks that an embedded Tailscale node can join a
// self-hosted Headscale network and reach another embedded node.
//
// Run "serve" on the remote node and "fetch" on the client. Both read the
// pre-auth key from the file given by -authkey-file so the key never appears
// in shell history or process listings.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"tailscale.com/tsnet"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || (args[0] != "serve" && args[0] != "fetch") {
		return errors.New("usage: tsnet-headscale <serve|fetch> -control URL -authkey-file FILE -state DIR [-peer HOST]")
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	control := fs.String("control", "", "Headscale server URL")
	keyFile := fs.String("authkey-file", "", "file holding a pre-auth key")
	state := fs.String("state", "", "directory for node state")
	name := fs.String("hostname", "", "node name (default: clio-probe-<mode>)")
	peer := fs.String("peer", "clio-probe-serve", "node to fetch from")
	verbose := fs.Bool("v", false, "print tsnet logs")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *control == "" || *keyFile == "" || *state == "" {
		return errors.New("-control, -authkey-file and -state are required")
	}
	key, err := os.ReadFile(*keyFile)
	if err != nil {
		return err
	}
	if *name == "" {
		*name = "clio-probe-" + args[0]
	}
	s := &tsnet.Server{
		Hostname:   *name,
		ControlURL: *control,
		AuthKey:    strings.TrimSpace(string(key)),
		Dir:        *state,
		Ephemeral:  true,
	}
	s.Logf = func(string, ...any) {}
	if *verbose {
		s.Logf = log.Printf
	}
	defer s.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	start := time.Now()
	st, err := s.Up(ctx)
	if err != nil {
		return fmt.Errorf("join network: %w", err)
	}
	log.Printf("joined as %s %v in %s", *name, st.TailscaleIPs, time.Since(start).Round(time.Millisecond))

	if args[0] == "serve" {
		ln, err := s.Listen("tcp", ":8080")
		if err != nil {
			return err
		}
		log.Printf("serving on :8080")
		return http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, "hello from %s\n", *name)
		}))
	}
	return fetch(ctx, s, *peer)
}

func fetch(ctx context.Context, s *tsnet.Server, peer string) error {
	lc, err := s.LocalClient()
	if err != nil {
		return err
	}
	st, err := lc.Status(ctx)
	if err != nil {
		return err
	}
	var addr string
	for _, p := range st.Peer {
		if p.HostName == peer && len(p.TailscaleIPs) > 0 {
			addr = p.TailscaleIPs[0].String()
		}
	}
	if addr == "" {
		return fmt.Errorf("peer %q not in the network map", peer)
	}
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+":8080/", nil)
	if err != nil {
		return err
	}
	resp, err := s.HTTPClient().Do(req)
	if err != nil {
		return fmt.Errorf("fetch %s: %w", addr, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	log.Printf("GET %s:8080 -> %s %q in %s", addr, resp.Status, strings.TrimSpace(string(body)), time.Since(start).Round(time.Millisecond))

	st, err = lc.Status(ctx)
	if err != nil {
		return err
	}
	for _, p := range st.Peer {
		if p.HostName == peer {
			path := "relay " + p.Relay
			if p.CurAddr != "" {
				path = "direct " + p.CurAddr
			}
			log.Printf("path to %s: %s", peer, path)
		}
	}
	if resp.StatusCode != http.StatusOK {
		return errors.New("unexpected status")
	}
	return nil
}
