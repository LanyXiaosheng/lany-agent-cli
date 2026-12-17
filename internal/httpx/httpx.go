// Package httpx holds HTTP transports shared by every provider build.
package httpx

import (
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// IsLoopbackHost reports whether host refers to the local machine
// (localhost, 127.0.0.0/8, ::1, or *.localhost).
func IsLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return false
	}
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// IsLoopbackURL reports whether rawURL targets a loopback address.
func IsLoopbackURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" {
		return false
	}
	return IsLoopbackHost(u.Hostname())
}

// ProxyBypassLoopback bypasses HTTP(S)_PROXY for local loopback gateways
// (such as Magpie on 127.0.0.1:3425 or CC-Switch on 127.0.0.1:15721) so
// system proxies (Clash, Surge, V2Ray) never hijack local gateway traffic.
func ProxyBypassLoopback(req *http.Request) (*url.URL, error) {
	if req != nil && req.URL != nil && IsLoopbackHost(req.URL.Hostname()) {
		return nil, nil
	}
	return http.ProxyFromEnvironment(req)
}

// LoopbackSafeTransport returns a shared transport cloned from
// http.DefaultTransport that always connects directly to loopback hosts.
var LoopbackSafeTransport = sync.OnceValue(func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = ProxyBypassLoopback
	return t
})

// LoopbackSafeHTTPClient returns an HTTP client whose transport bypasses
// system proxies for loopback addresses.
func LoopbackSafeHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: LoopbackSafeTransport(),
	}
}

// HTTP1Transport returns the process-wide HTTP/1.1 pool; do not modify it.
// It is shared so rebuilding a provider never leaves an idle pool behind.
var HTTP1Transport = sync.OnceValue(func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = ProxyBypassLoopback
	t.Protocols = new(http.Protocols)
	t.Protocols.SetHTTP1(true)
	t.ForceAttemptHTTP2 = false
	delete(t.TLSNextProto, "h2")
	if t.TLSClientConfig == nil {
		t.TLSClientConfig = &tls.Config{}
	}
	t.TLSClientConfig.NextProtos = []string{"http/1.1"}
	return t
})
