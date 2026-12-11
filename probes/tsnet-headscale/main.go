// Command tsnet-headscale checks that an embedded Tailscale node can join a
// self-hosted Headscale network and reach another embedded node.
//
// Run "serve" on the remote node and "fetch" on the client. Both read the
// pre-auth key from the file given by -authkey-file so the key never appears
// in shell history or process listings.
//
// Build with -tags ts_omit_logtail. The program also turns off log upload at
// run time, so no diagnostics leave the self-hosted network either way.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"tailscale.com/envknob"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/tsnet"
)

const (
	port         = "8080"
	joinTimeout  = time.Minute
	fetchTimeout = 30 * time.Second
	maxBody      = 1 << 10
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
	// TS_DEBUG_REGISTER makes the control client log the registration
	// request, which carries the pre-auth key.
	if envknob.Bool("TS_DEBUG_REGISTER") {
		return errors.New("refusing to run with TS_DEBUG_REGISTER set: it logs the pre-auth key")
	}
	envknob.SetNoLogsNoSupport()

	raw, err := os.ReadFile(*keyFile)
	if err != nil {
		return err
	}
	key := strings.TrimSpace(string(raw))
	if key == "" {
		// An empty AuthKey makes tsnet fall back to TS_AUTHKEY.
		return errors.New("pre-auth key file is empty")
	}
	if *name == "" {
		*name = "clio-probe-" + args[0]
	}
	s := &tsnet.Server{
		Hostname:   *name,
		ControlURL: *control,
		AuthKey:    key,
		Dir:        *state,
		Ephemeral:  true,
		Logf:       func(string, ...any) {},
	}
	if *verbose {
		s.Logf = func(format string, a ...any) { log.Print(redact(fmt.Sprintf(format, a...), key)) }
	}
	defer s.Close()

	joinCtx, cancel := context.WithTimeout(context.Background(), joinTimeout)
	defer cancel()
	start := time.Now()
	st, err := s.Up(joinCtx)
	if err != nil {
		return errors.New(redact("join network: "+err.Error(), key))
	}
	log.Printf("joined as %s %v in %s", *name, st.TailscaleIPs, time.Since(start).Round(time.Millisecond))

	if args[0] == "serve" {
		ln, err := s.Listen("tcp", ":"+port)
		if err != nil {
			return err
		}
		log.Printf("serving on :%s", port)
		srv := &http.Server{
			ReadHeaderTimeout: 10 * time.Second,
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, "hello from %s\n", *name)
			}),
		}
		return srv.Serve(ln)
	}
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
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
	// Pick exactly one online node by name; ephemeral nodes from earlier runs
	// can share it until Headscale removes them.
	var target *ipnstate.PeerStatus
	for _, p := range st.Peer {
		if p.HostName != peer || !p.Online || len(p.TailscaleIPs) == 0 {
			continue
		}
		if target != nil {
			return fmt.Errorf("more than one online node is named %q", peer)
		}
		target = p
	}
	if target == nil {
		return fmt.Errorf("no online node named %q in the network map", peer)
	}
	ip := target.TailscaleIPs[0]
	log.Printf("target %s (%s) at %s", peer, target.ID, ip)

	start := time.Now()
	url := "http://" + net.JoinHostPort(ip.String(), port) + "/"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	// Do not follow redirects: only the peer's own answer counts.
	hc := *s.HTTPClient()
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("fetch %s: %w", url, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return err
	}
	log.Printf("GET %s -> %s %q in %s", url, resp.Status, strings.TrimSpace(string(body)), time.Since(start).Round(time.Millisecond))
	if resp.StatusCode != http.StatusOK {
		return errors.New("unexpected status")
	}

	// A disco ping probes the candidate paths at once and reports the first
	// one that answers.
	pr, err := lc.Ping(ctx, ip, tailcfg.PingDisco)
	if err != nil {
		return fmt.Errorf("ping %s: %w", ip, err)
	}
	ms := pr.LatencySeconds * 1000
	switch {
	case pr.Err != "":
		return fmt.Errorf("ping %s: %s", ip, pr.Err)
	case pr.Endpoint != "":
		log.Printf("path to %s: direct %s, %.1f ms", peer, pr.Endpoint, ms)
	case pr.PeerRelay != "":
		log.Printf("path to %s: peer relay %s, %.1f ms", peer, pr.PeerRelay, ms)
	case pr.DERPRegionID != 0:
		log.Printf("path to %s: DERP region %d, %.1f ms", peer, pr.DERPRegionID, ms)
	default:
		return fmt.Errorf("ping %s: reply did not say which path it took", ip)
	}
	return nil
}

func redact(s, key string) string {
	return strings.ReplaceAll(s, key, "[redacted]")
}
