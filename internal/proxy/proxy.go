package proxy

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	xproxy "golang.org/x/net/proxy"
)

// BuildTransport creates an http.Transport configured for the given proxy URL.
// Supported schemes: socks5, socks5h, http, https, or empty (direct).
func BuildTransport(proxyURL string, connectTimeout, tlsTimeout time.Duration) (*http.Transport, error) {
	if proxyURL == "" {
		return &http.Transport{
			DialContext: (&net.Dialer{
				Timeout: connectTimeout,
			}).DialContext,
			TLSHandshakeTimeout: tlsTimeout,
			TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		}, nil
	}

	parsed, err := url.Parse(proxyURL)
	if err != nil {
		return nil, fmt.Errorf("invalid proxy URL %q: %w", proxyURL, err)
	}

	switch parsed.Scheme {
	case "socks5", "socks5h":
		return buildSOCKS5Transport(parsed, connectTimeout, tlsTimeout)
	case "http", "https":
		return buildHTTPProxyTransport(parsed, connectTimeout, tlsTimeout)
	default:
		return nil, fmt.Errorf("unsupported proxy scheme %q (use socks5, http, or https)", parsed.Scheme)
	}
}

func buildSOCKS5Transport(u *url.URL, connectTimeout, tlsTimeout time.Duration) (*http.Transport, error) {
	addr := u.Host

	var auth *xproxy.Auth
	if u.User != nil {
		pass, _ := u.User.Password()
		auth = &xproxy.Auth{
			User:     u.User.Username(),
			Password: pass,
		}
	}

	// Use a direct dialer with connect timeout as the base.
	baseDial := &net.Dialer{Timeout: connectTimeout}
	dialer, err := xproxy.SOCKS5("tcp", addr, auth, baseDial)
	if err != nil {
		return nil, fmt.Errorf("SOCKS5 proxy setup failed: %w", err)
	}

	ctxDialer, ok := dialer.(xproxy.ContextDialer)
	if !ok {
		return nil, fmt.Errorf("SOCKS5 dialer does not support context")
	}

	return &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return ctxDialer.DialContext(ctx, network, addr)
		},
		TLSHandshakeTimeout: tlsTimeout,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
	}, nil
}

func buildHTTPProxyTransport(u *url.URL, connectTimeout, tlsTimeout time.Duration) (*http.Transport, error) {
	return &http.Transport{
		Proxy: http.ProxyURL(u),
		DialContext: (&net.Dialer{
			Timeout: connectTimeout,
		}).DialContext,
		TLSHandshakeTimeout: tlsTimeout,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
	}, nil
}

// BuildClient creates an http.Client with the given proxy transport.
// The client itself has no timeout — timeouts are per-request via context.
func BuildClient(proxyURL string, connectTimeout, tlsTimeout time.Duration) (*http.Client, error) {
	transport, err := BuildTransport(proxyURL, connectTimeout, tlsTimeout)
	if err != nil {
		return nil, err
	}
	return &http.Client{
		Transport: transport,
		Timeout:   0, // no overall timeout; use per-request context
	}, nil
}
