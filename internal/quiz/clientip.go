package quiz

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
)

const DefaultClientIPHeader = "CF-Connecting-IP"

var headerName = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

// DefaultTrustedProxies covers loopback and private ranges. The container is only
// reachable through 127.0.0.1 and the internal Docker network, so a peer in
// these ranges is the reverse proxy, never an end user.
func DefaultTrustedProxies() []netip.Prefix {
	return []netip.Prefix{
		netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128"),
		netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("fc00::/7"),
	}
}

// ParseTrustedProxies reads a comma- or space-separated list of IPs, CIDRs and
// the keywords "loopback" and "private". An empty value selects the defaults;
// "none" trusts no proxy.
func ParseTrustedProxies(value string) ([]netip.Prefix, error) {
	fields := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' })
	if len(fields) == 0 {
		return DefaultTrustedProxies(), nil
	}
	defaults := DefaultTrustedProxies()
	var out []netip.Prefix
	for _, field := range fields {
		switch strings.ToLower(field) {
		case "none", "off":
		case "loopback":
			out = append(out, defaults[:2]...)
		case "private":
			out = append(out, defaults[2:]...)
		default:
			if prefix, err := netip.ParsePrefix(field); err == nil {
				out = append(out, prefix.Masked())
				continue
			}
			addr, err := netip.ParseAddr(field)
			if err != nil {
				return nil, fmt.Errorf("QUIZ_TRUSTED_PROXIES: %q is not an IP address or CIDR", field)
			}
			out = append(out, netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()))
		}
	}
	return out, nil
}

// ParseClientIPHeader returns the header to read the client address from; "none" disables it.
func ParseClientIPHeader(value string) (string, error) {
	value = strings.TrimSpace(value)
	switch {
	case value == "":
		return DefaultClientIPHeader, nil
	case strings.EqualFold(value, "none"), strings.EqualFold(value, "off"):
		return "", nil
	case !headerName.MatchString(value):
		return "", errors.New("QUIZ_CLIENT_IP_HEADER must be a header name or \"none\"")
	}
	return http.CanonicalHeaderKey(value), nil
}

func (s *Server) trustedProxy(addr netip.Addr) bool {
	for _, prefix := range s.config.TrustedProxies {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// clientAddr is the peer address, or the address from the configured header
// when (and only when) the TCP peer is a trusted proxy. The header must hold
// exactly one valid IP; X-Forwarded-For is never consulted.
func (s *Server) clientAddr(r *http.Request) (netip.Addr, bool) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, false
	}
	peer = peer.Unmap().WithZone("")
	if s.config.ClientIPHeader != "" && s.trustedProxy(peer) {
		if client, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get(s.config.ClientIPHeader))); err == nil && client.Zone() == "" {
			return client.Unmap(), true
		}
	}
	return peer, true
}

// clientKey identifies the client in rate-limit keys. IPv6 clients are grouped
// by /64 because a single subscriber controls that whole range.
func (s *Server) clientKey(r *http.Request) string {
	addr, ok := s.clientAddr(r)
	if !ok {
		return r.RemoteAddr
	}
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}
