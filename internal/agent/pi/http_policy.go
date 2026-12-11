package pi

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"github.com/lllhr94/clio-go/internal/agent"
)

// TailnetDialer is supplied by the node when it has an authenticated Clio
// tsnet route. DialTailnet must pin the resolved IP to that route and fail if
// the destination can't be reached through WireGuard. A generic tsnet.Server
// Dial can fall back to the system network and cannot be used directly here.
type TailnetDialer interface {
	DialTailnet(ctx context.Context, network, address string) (net.Conn, error)
}

var (
	modelClient   = &http.Client{Timeout: 5 * time.Minute, CheckRedirect: noRedirect}
	keyedHTTP     = plainClient(directHTTPDialer(true).DialContext)
	anonymousHTTP = plainClient(directHTTPDialer(false).DialContext)
)

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func plainClient(dial func(context.Context, string, string) (net.Conn, error)) *http.Client {
	return &http.Client{Timeout: 5 * time.Minute, CheckRedirect: noRedirect,
		Transport: &http.Transport{DialContext: dial, IdleConnTimeout: 90 * time.Second}}
}

func directHTTPDialer(hasKey bool) *net.Dialer {
	return &net.Dialer{Control: func(_, address string, _ syscall.RawConn) error {
		return checkHTTPDestination(address, false, hasKey)
	}}
}

func tailnetHTTPClient(tailnet TailnetDialer, hasKey bool) *http.Client {
	return plainClient(func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := tailnet.DialTailnet(ctx, network, address)
		if err != nil {
			return nil, err
		}
		if conn == nil {
			return nil, agent.ErrInsecureHTTP
		}
		peer := conn.RemoteAddr()
		if peer == nil {
			conn.Close()
			return nil, agent.ErrInsecureHTTP
		}
		if err := checkHTTPDestination(peer.String(), true, hasKey); err != nil {
			conn.Close()
			return nil, err
		}
		return conn, nil
	})
}

func checkHTTPDestination(address string, throughTailnet, hasKey bool) error {
	peer, err := netip.ParseAddrPort(address)
	if err != nil {
		return agent.ErrInsecureHTTP
	}
	ip := peer.Addr().Unmap()
	if ip.IsLoopback() || throughTailnet || !hasKey && (ip.IsPrivate() || ip.Is6() && ip.IsLinkLocalUnicast()) {
		return nil
	}
	return agent.ErrInsecureHTTP
}
