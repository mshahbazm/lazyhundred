package fetch

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"app/crawl/fail"
)

var privateName = regexp.MustCompile(`\.(localhost|local|internal|lan|home|corp)$`)

// AssertPublicHTTPS refuses anything but an https URL to a public host name,
// and returns its host (with port). Company hosts come from outside data
// (Common Crawl, users), so without this a crafted entry could point the
// server at itself or its private network. IP literals are never a real job
// site's host: refusing them all is simpler and safer than listing ranges.
func AssertPublicHTTPS(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %v", errRefused, err)
	}
	if u.Scheme != "https" {
		return "", &fail.NotHTTPS{URL: raw}
	}
	if u.User != nil {
		return "", fmt.Errorf("%w: URL with credentials: %s", errRefused, raw)
	}
	// A trailing dot is the same name in DNS: it must not slip past a name check.
	h := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if h == "localhost" || privateName.MatchString(h) || !strings.Contains(h, ".") {
		return "", fmt.Errorf("%w: non-public host: %s", errRefused, raw)
	}
	if _, err := netip.ParseAddr(h); err == nil || strings.Contains(h, ":") {
		return "", fmt.Errorf("%w: IP host: %s", errRefused, raw)
	}
	if blockedHost(h) {
		return "", fmt.Errorf("%w: host is on CRAWL_BLOCKED_HOSTS: %s", errRefused, raw)
	}
	return strings.ToLower(u.Host), nil
}

// blockedHosts are the sites we never ask for anything (CRAWL_BLOCKED_HOSTS,
// comma-separated bare domains; each also blocks its subdomains): a site that
// asked us to stop, or whose owner reported us. Read once, from the process's
// environment, because every request passes AssertPublicHTTPS.
var blockedHosts = sync.OnceValue(func() []string {
	var out []string
	for _, h := range strings.Split(os.Getenv("CRAWL_BLOCKED_HOSTS"), ",") {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			out = append(out, h)
		}
	}
	return out
})

func blockedHost(host string) bool {
	for _, b := range blockedHosts() {
		if host == b || strings.HasSuffix(host, "."+b) {
			return true
		}
	}
	return false
}

// guardedTransport refuses, at connect time, any address that isn't public:
// a host name may resolve to this server, its private network or a cloud
// metadata address. Checking the address actually dialled leaves no window
// between the lookup and the connection.
func guardedTransport() http.RoundTripper {
	dialer := &net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip, err := netip.ParseAddr(host)
			if err != nil || !IsPublicIP(ip) {
				return fmt.Errorf("%w: non-public address %s", errRefused, host)
			}
			return nil
		},
	}
	return &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          200,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
}

// IsPublicIP says whether an address is on the public internet (not private,
// loopback, link-local, cloud metadata, carrier-grade NAT, multicast, reserved,
// documentation, NAT64 or IPv4-mapped).
func IsPublicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.Is4() {
		b := ip.As4()
		a, c := b[0], b[1]
		return !(a == 0 || a == 10 || a == 127 ||
			(a == 100 && c >= 64 && c <= 127) || // carrier-grade NAT
			(a == 169 && c == 254) || // link-local, cloud metadata
			(a == 172 && c >= 16 && c <= 31) ||
			(a == 192 && c == 168) ||
			(a == 192 && c == 0 && b[2] == 0) ||
			(a == 198 && (c == 18 || c == 19)) ||
			a >= 224) // multicast, reserved, broadcast
	}
	if !ip.Is6() || ip.IsUnspecified() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
		return false
	}
	for _, p := range blocked6 {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

var blocked6 = []netip.Prefix{
	netip.MustParsePrefix("64:ff9b::/96"),  // NAT64
	netip.MustParsePrefix("2001:db8::/32"), // documentation
	netip.MustParsePrefix("100::/64"),      // discard
}
