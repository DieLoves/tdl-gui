package netutil

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/url"
	"strconv"

	"github.com/go-faster/errors"
	"github.com/iyear/connectproxy"
	"golang.org/x/net/proxy"
)

// proxyRootCAs overrides the system roots for HTTPS proxies; nil means system roots.
var proxyRootCAs *x509.CertPool

// NewProxy returns a dialer for proxyUrl. HTTPS proxies are verified against
// the system roots; add the query "insecure=true" to skip verification.
// Errors never contain the URL, which may carry credentials.
func NewProxy(proxyUrl string) (proxy.ContextDialer, error) {
	u, err := url.Parse(proxyUrl)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, errors.Wrap(err, "parse proxy url")
	}

	insecure := false
	q := u.Query()
	if v := q.Get("insecure"); q.Has("insecure") {
		if u.Scheme != "https" {
			return nil, errors.New("proxy option insecure is only valid for https proxies")
		}
		if insecure, err = strconv.ParseBool(v); err != nil {
			return nil, errors.New("proxy option insecure must be true or false")
		}
	}

	switch u.Scheme {
	case "http":
		return connectproxy.NewWithConfig(u, proxy.Direct, &connectproxy.Config{})
	case "https":
		host := u.Hostname()
		forward := &tlsDialer{config: &tls.Config{
			ServerName:         host,
			RootCAs:            proxyRootCAs,
			InsecureSkipVerify: insecure, //nolint:gosec // explicit opt-in via insecure=true
			MinVersion:         tls.VersionTLS12,
		}}
		plain := *u
		plain.Scheme = "http"
		return connectproxy.NewWithConfig(&plain, forward, &connectproxy.Config{})
	}

	dialer, err := proxy.FromURL(u, proxy.Direct)
	if err != nil {
		return nil, errors.Wrap(err, "proxy from url")
	}

	if d, ok := dialer.(proxy.ContextDialer); ok {
		return d, nil
	}

	return nil, errors.New("proxy dialer is not ContextDialer")
}

// tlsDialer opens a TLS connection to the proxy itself.
type tlsDialer struct {
	config *tls.Config
}

func (d *tlsDialer) Dial(network, addr string) (net.Conn, error) {
	return d.DialContext(context.Background(), network, addr)
}

func (d *tlsDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	var nd net.Dialer
	conn, err := nd.DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	tc := tls.Client(conn, d.config)
	if err := tc.HandshakeContext(ctx); err != nil {
		_ = conn.Close()
		return nil, errors.Wrap(err, "tls handshake with proxy")
	}
	return tc, nil
}
