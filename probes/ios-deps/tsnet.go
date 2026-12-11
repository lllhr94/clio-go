//go:build probe_tsnet

package main

import (
	"net/http"

	"tailscale.com/envknob"
	"tailscale.com/tsnet"
)

func init() {
	envknob.SetNoLogsNoSupport()
	dependencyChecks = append(dependencyChecks, checkTSNet)
}

func checkTSNet() string {
	server := &tsnet.Server{Hostname: "clio-ios-deps"}
	// HTTPClient only configures a transport. Its dialer starts the server
	// if called. Check that the dialer is wired without making a request.
	transport, ok := server.HTTPClient().Transport.(*http.Transport)
	if !ok || transport.DialContext == nil {
		return "tsnet 失败 · HTTP client 缺少拨号器"
	}
	return "tsnet 离线初始化 OK"
}
