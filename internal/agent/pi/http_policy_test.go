package pi

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/credentials"
	"golang.org/x/net/dns/dnsmessage"
)

func TestHTTPDestinationPolicy(t *testing.T) {
	for _, tc := range []struct {
		name, address          string
		throughTailnet, hasKey bool
		want                   bool
	}{
		{"IPv4 loopback with key", "127.53.1.1:80", false, true, true},
		{"IPv6 loopback with key", "[::1]:80", false, true, true},
		{"mapped loopback with key", "[::ffff:127.0.0.1]:80", false, true, true},
		{"CGNAT over WireGuard with key", "100.64.0.1:80", true, true, true},
		{"CGNAT outside WireGuard with key", "100.64.0.1:80", false, true, false},
		{"CGNAT outside WireGuard without key", "100.64.0.1:80", false, false, false},
		{"10/8 without key", "10.0.0.8:80", false, false, true},
		{"172.16/12 without key", "172.31.0.8:80", false, false, true},
		{"192.168/16 without key", "192.168.0.8:80", false, false, true},
		{"ULA without key", "[fc00::8]:80", false, false, true},
		{"IPv6 link local without key", "[fe80::8%test]:80", false, false, true},
		{"IPv4 link local outside allowed ranges", "169.254.0.8:80", false, false, false},
		{"LAN with key", "192.168.0.8:80", false, true, false},
		{"LAN with key over WireGuard", "192.168.0.8:80", true, true, true},
		{"IPv6 LAN with key", "[fd00::8]:80", false, true, false},
		{"public IP with key", "203.0.113.8:80", false, true, false},
		{"public IP without key", "203.0.113.8:80", false, false, false},
		{"unresolved hostname", "localhost:80", false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkHTTPDestination(tc.address, tc.throughTailnet, tc.hasKey)
			if tc.want && err != nil || !tc.want && !errors.Is(err, agent.ErrInsecureHTTP) {
				t.Fatalf("dial policy allowed %t, want %t", err == nil, tc.want)
			}
		})
	}
}

func TestHTTPPolicyAfterDNSResolution(t *testing.T) {
	for _, tc := range []struct {
		address [4]byte
		hasKey  bool
	}{
		{[4]byte{203, 0, 113, 8}, false},
		{[4]byte{192, 168, 0, 8}, true},
		{[4]byte{100, 64, 0, 8}, false},
	} {
		dialer := directHTTPDialer(tc.hasKey)
		dialer.Resolver = &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
			client, server := net.Pipe()
			go answerDNS(server, tc.address)
			return client, nil
		}}
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		conn, err := dialer.DialContext(ctx, "tcp4", "configured.test.:80")
		cancel()
		if conn != nil {
			conn.Close()
		}
		if !errors.Is(err, agent.ErrInsecureHTTP) {
			t.Fatalf("resolved unencrypted address was not rejected: %v", err)
		}
	}
}

func answerDNS(conn net.Conn, address [4]byte) {
	defer conn.Close()
	var size uint16
	if binary.Read(conn, binary.BigEndian, &size) != nil {
		return
	}
	packet := make([]byte, size)
	if _, err := io.ReadFull(conn, packet); err != nil {
		return
	}
	var query dnsmessage.Message
	if query.Unpack(packet) != nil || len(query.Questions) != 1 {
		return
	}
	question := query.Questions[0]
	answer := dnsmessage.Message{Header: dnsmessage.Header{ID: query.ID, Response: true}, Questions: query.Questions,
		Answers: []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: question.Name, Class: dnsmessage.ClassINET},
			Body: &dnsmessage.AResource{A: address}}}}
	if payload, err := answer.Pack(); err == nil {
		conn.Write(binary.BigEndian.AppendUint16(nil, uint16(len(payload))))
		conn.Write(payload)
	}
}

type fixtureTailnet struct {
	target string
	dials  atomic.Int32
}

func (t *fixtureTailnet) DialTailnet(ctx context.Context, network, address string) (net.Conn, error) {
	t.dials.Add(1)
	if address != "100.64.0.8:80" {
		return nil, errors.New("unexpected test destination")
	}
	return (&net.Dialer{}).DialContext(ctx, network, t.target)
}

func TestKeyedHTTPUsesExplicitTailnetDialer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testKey {
			t.Error("missing node key")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		streamText(w, "ok", "stop")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	key, err := Configure(Compatible, "http://100.64.0.8/v1")
	if err != nil {
		t.Fatal(err)
	}
	key.Key = []byte(testKey)
	vault := new(fixtureKey)
	if err := key.Save(vault); err != nil {
		t.Fatal(err)
	}
	tailnet := &fixtureTailnet{target: server.Listener.Addr().String()}
	run := func(engine agent.Engine) error {
		_, err := engine.Run(t.Context(), agent.RunInput{Prompt: "hello"}, func(string) error { return nil })
		return err
	}
	if err := run(New("remote", "selected-model", vault)); !errors.Is(err, agent.ErrInsecureHTTP) || tailnet.dials.Load() != 0 {
		t.Fatal("ordinary network treated CGNAT as encrypted", err)
	}
	if err := run(NewWithTailnet("remote", "selected-model", vault, tailnet)); err != nil || tailnet.dials.Load() != 1 {
		t.Fatal("explicit tailnet transport was not used", err)
	}
}

func TestKeylessServiceSendsNoAuthorization(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "ambient-fixture")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected key on anonymous request")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		streamText(w, "ok", "stop")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	record, err := Configure(Compatible, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	record.Keyless = true
	var vault fixtureKey
	if err := record.Save(&vault); err != nil {
		t.Fatal(err)
	}
	key, err := credentials.LoadModelKey(&vault, "local")
	if err != nil || len(key.Key) != 0 || !key.Keyless {
		t.Fatal("bad keyless configuration", err)
	}
	_, err = New("local", "test-model", &vault).Run(t.Context(), agent.RunInput{Prompt: "hello"}, func(string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
}
