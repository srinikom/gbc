// Adapted from golang.org/x/net/http/httpproxy (vendored in Go's
// standard library; Copyright 2017 The Go Authors; BSD license): the
// proxy configuration ProxyFromEnvironment reads (M99 T9,
// docs/design/0078-os-net-http-slog-coverage.md). Edits: the matchers
// are one struct with a kind instead of an interface; host names are
// not converted with IDNA (non-ASCII names are compared as written,
// docs/limitations.md); proxyFor returns a copy of the proxy URL.

package http

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strings"
)

// proxyConfig is httpproxy's config: the parsed proxies and the
// NO_PROXY matchers.
type proxyConfig struct {
	httpProxy      *url.URL
	httpsProxy     *url.URL
	cgi            bool
	ipMatchers     []proxyMatcher
	domainMatchers []proxyMatcher
}

// The kinds of a proxyMatcher (httpproxy's matcher implementations).
const (
	matchAll    = 0 // allMatch: "*"
	matchCIDR   = 1 // cidrMatch
	matchIP     = 2 // ipMatch
	matchDomain = 3 // domainMatch
)

type proxyMatcher struct {
	kind      int
	cidr      *net.IPNet
	ip        net.IP
	host      string
	port      string
	matchHost bool
}

// envProxyConfig is httpproxy.FromEnvironment().ProxyFunc()'s
// configuration.
func envProxyConfig() *proxyConfig {
	return newProxyConfig(getEnvAny("HTTP_PROXY", "http_proxy"), getEnvAny("HTTPS_PROXY", "https_proxy"), getEnvAny("NO_PROXY", "no_proxy"), os.Getenv("REQUEST_METHOD") != "")
}

func getEnvAny(a, b string) string {
	if val := os.Getenv(a); val != "" {
		return val
	}
	return os.Getenv(b)
}

// proxyFor is httpproxy's proxyForURL: the proxy to use for reqURL (a
// copy), or nil.
func (cfg *proxyConfig) proxyFor(reqURL *url.URL) (*url.URL, error) {
	https := false
	if reqURL.Scheme == "https" {
		if cfg.httpsProxy == nil {
			return nil, nil
		}
		https = true
	} else if reqURL.Scheme == "http" {
		if cfg.httpProxy == nil {
			return nil, nil
		}
		if cfg.cgi {
			return nil, errors.New("refusing to use HTTP_PROXY value in CGI environment; see golang.org/s/cgihttpproxy")
		}
	} else {
		return nil, nil
	}
	if !cfg.useProxy(canonicalAddr(reqURL)) {
		return nil, nil
	}
	if https {
		return cloneURL(cfg.httpsProxy), nil
	}
	return cloneURL(cfg.httpProxy), nil
}

func parseProxy(proxy string) (*url.URL, error) {
	if proxy == "" {
		return nil, nil
	}
	proxyURL, err := url.Parse(proxy)
	if err != nil || proxyURL.Scheme == "" || proxyURL.Host == "" {
		// proxy was bogus. Try prepending "http://" to it and
		// see if that parses correctly. If not, we fall
		// through and complain about the original one.
		if proxyURL, err := url.Parse("http://" + proxy); err == nil {
			return proxyURL, nil
		}
	}
	if err != nil {
		return nil, fmt.Errorf("invalid proxy address %q: %v", proxy, err)
	}
	return proxyURL, nil
}

// useProxy reports whether requests to addr should use a proxy,
// according to the NO_PROXY or no_proxy environment variable.
// addr is always a canonicalAddr with a host and port.
func (cfg *proxyConfig) useProxy(addr string) bool {
	if len(addr) == 0 {
		return true
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return false
	}
	nip, err := netip.ParseAddr(host)
	var ip net.IP
	if err == nil {
		ip = net.IP(nip.AsSlice())
		if ip.IsLoopback() {
			return false
		}
	}

	addr = strings.ToLower(strings.TrimSpace(host))

	if ip != nil {
		for i := range cfg.ipMatchers {
			if cfg.ipMatchers[i].match(addr, port, ip) {
				return false
			}
		}
	}
	for i := range cfg.domainMatchers {
		if cfg.domainMatchers[i].match(addr, port, ip) {
			return false
		}
	}
	return true
}

func newProxyConfig(httpProxy, httpsProxy, noProxy string, cgi bool) *proxyConfig {
	c := &proxyConfig{cgi: cgi}
	if parsed, err := parseProxy(httpProxy); err == nil {
		c.httpProxy = parsed
	}
	if parsed, err := parseProxy(httpsProxy); err == nil {
		c.httpsProxy = parsed
	}

	for _, p := range strings.Split(noProxy, ",") {
		p = strings.ToLower(strings.TrimSpace(p))
		if len(p) == 0 {
			continue
		}

		if p == "*" {
			c.ipMatchers = []proxyMatcher{{kind: matchAll}}
			c.domainMatchers = []proxyMatcher{{kind: matchAll}}
			return c
		}

		// IPv4/CIDR, IPv6/CIDR
		if _, pnet, err := net.ParseCIDR(p); err == nil {
			c.ipMatchers = append(c.ipMatchers, proxyMatcher{kind: matchCIDR, cidr: pnet})
			continue
		}

		// IPv4:port, [IPv6]:port
		phost, pport, err := net.SplitHostPort(p)
		if err == nil {
			if len(phost) == 0 {
				// There is no host part, likely the entry is malformed; ignore.
				continue
			}
			if phost[0] == '[' && phost[len(phost)-1] == ']' {
				phost = phost[1 : len(phost)-1]
			}
		} else {
			phost = p
		}
		// IPv4, IPv6
		if pip := net.ParseIP(phost); pip != nil {
			c.ipMatchers = append(c.ipMatchers, proxyMatcher{kind: matchIP, ip: pip, port: pport})
			continue
		}

		if len(phost) == 0 {
			// There is no host part, likely the entry is malformed; ignore.
			continue
		}

		// domain.com or domain.com:80
		// foo.com matches bar.foo.com
		// .domain.com or .domain.com:port
		// *.domain.com or *.domain.com:port
		if strings.HasPrefix(phost, "*.") {
			phost = phost[1:]
		}
		matchHost := false
		if phost[0] != '.' {
			matchHost = true
			phost = "." + phost
		}
		c.domainMatchers = append(c.domainMatchers, proxyMatcher{kind: matchDomain, host: phost, port: pport, matchHost: matchHost})
	}
	return c
}

func (m *proxyMatcher) match(host, port string, ip net.IP) bool {
	switch m.kind {
	case matchAll:
		return true
	case matchCIDR:
		return m.cidr.Contains(ip)
	case matchIP:
		if m.ip.Equal(ip) {
			return m.port == "" || m.port == port
		}
		return false
	}
	if len(ip) != 0 {
		return false
	}
	if strings.HasSuffix(host, m.host) || (m.matchHost && host == m.host[1:]) {
		return m.port == "" || m.port == port
	}
	return false
}
