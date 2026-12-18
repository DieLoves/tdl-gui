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

// errInvalidURL does not wrap the parse error: its text can quote parts of
// the URL, such as a password taken for a port in "socks5://user:password".
var errInvalidURL = errors.New("invalid proxy URL, expected protocol://username:password@host:port")

// NewDialer returns proxy.Direct for an empty proxyURL, otherwise NewProxy(proxyURL).
func NewDialer(proxyURL string) (proxy.ContextDialer, error) {
	if proxyURL == "" {
		return proxy.Direct, nil
	}
	return NewProxy(proxyURL)
}

// NewProxy returns a dialer for proxyUrl. HTTPS proxies are verified against
// the system roots; add the query "insecure=true" to skip verification.
// Errors do not include the URL or any part of it.
func NewProxy(proxyUrl string) (proxy.ContextDialer, error) {
	u, err := url.Parse(proxyUrl)
	if err != nil {
		return nil, errInvalidURL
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
	case "socks5", "socks5h":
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
	default:
		// the "scheme" may be a username when the protocol is missing
		return nil, errors.New("unsupported proxy protocol, use http, https, socks5 or socks5h")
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
		if IsCertificateError(err) {
			return nil, errors.Wrap(err, "proxy certificate is not trusted (add ?insecure=true to the https proxy URL to skip verification, unsafe)")
		}
		return nil, errors.Wrap(err, "tls handshake with proxy")
	}
	return tc, nil
}

// IsCertificateError reports whether err is a failed TLS certificate verification.
func IsCertificateError(err error) bool {
	var (
		verr     *tls.CertificateVerificationError
		unknown  x509.UnknownAuthorityError
		hostname x509.HostnameError
		invalid  x509.CertificateInvalidError
	)
	return errors.As(err, &verr) || errors.As(err, &unknown) ||
		errors.As(err, &hostname) || errors.As(err, &invalid)
}
