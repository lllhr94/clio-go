// The device build links the real libtailscale_ios.a. libtailscale is not
// built for the simulator, so simulator builds (test-build, screenshots) get
// these stand-ins, which fail every call with a plain message.
#include <TargetConditionals.h>

#if TARGET_OS_SIMULATOR
#include <errno.h>
#include <string.h>
#include "tailscale.h"

static const char kMessage[] = "Tailscale is not available in the simulator";

tailscale tailscale_new(void) { return 1; }
int tailscale_start(tailscale sd) { (void)sd; return -1; }
int tailscale_up(tailscale sd) { (void)sd; return -1; }
int tailscale_close(tailscale sd) { (void)sd; return 0; }
int tailscale_set_dir(tailscale sd, const char *dir) { (void)sd; (void)dir; return 0; }
int tailscale_set_hostname(tailscale sd, const char *hostname) { (void)sd; (void)hostname; return 0; }
int tailscale_set_authkey(tailscale sd, const char *authkey) { (void)sd; (void)authkey; return 0; }
int tailscale_set_control_url(tailscale sd, const char *url) { (void)sd; (void)url; return 0; }
int tailscale_set_ephemeral(tailscale sd, int ephemeral) { (void)sd; (void)ephemeral; return 0; }
int tailscale_set_logfd(tailscale sd, int fd) { (void)sd; (void)fd; return 0; }
int tailscale_getips(tailscale sd, char *buf, size_t buflen) {
    (void)sd;
    if (buflen > 0) buf[0] = 0;
    return 0;
}
int tailscale_dial(tailscale sd, const char *network, const char *addr, tailscale_conn *conn_out) {
    (void)sd; (void)network; (void)addr; (void)conn_out;
    return -1;
}
int tailscale_listen(tailscale sd, const char *network, const char *addr, tailscale_listener *listener_out) {
    (void)sd; (void)network; (void)addr; (void)listener_out;
    return -1;
}
int tailscale_getremoteaddr(tailscale_listener l, tailscale_conn conn, char *buf, size_t buflen) {
    (void)l; (void)conn;
    if (buflen > 0) buf[0] = 0;
    return EBADF;
}
int tailscale_accept(tailscale_listener listener, tailscale_conn *conn_out) {
    (void)listener; (void)conn_out;
    return EBADF;
}
int tailscale_loopback(tailscale sd, char *addr_out, size_t addrlen, char *proxy_cred_out, char *local_api_cred_out) {
    (void)sd;
    if (addrlen > 0) addr_out[0] = 0;
    proxy_cred_out[0] = 0;
    local_api_cred_out[0] = 0;
    return -1;
}
int tailscale_status_json(tailscale sd, char **json_out) {
    (void)sd;
    *json_out = 0;
    return -1;
}
int tailscale_errmsg(tailscale sd, char *buf, size_t buflen) {
    (void)sd;
    if (buflen == 0) return ERANGE;
    strncpy(buf, kMessage, buflen - 1);
    buf[buflen - 1] = 0;
    return 0;
}
#endif
