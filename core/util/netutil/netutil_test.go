package netutil

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func startEcho(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}()
		}
	}()
	return ln.Addr().String()
}

func connectHandler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "connect only", http.StatusMethodNotAllowed)
			return
		}
		dst, err := net.Dial("tcp", r.Host)
		if err != nil {
			http.Error(w, "dial", http.StatusBadGateway)
			return
		}
		hj, ok := w.(http.Hijacker)
		if !ok {
			_ = dst.Close()
			t.Error("response writer is not a hijacker")
			return
		}
		w.WriteHeader(http.StatusOK)
		src, buf, err := hj.Hijack()
		if err != nil {
			_ = dst.Close()
			return
		}
		_ = buf.Flush()
		go func() {
			defer dst.Close()
			defer src.Close()
			go func() { _, _ = io.Copy(dst, buf) }()
			_, _ = io.Copy(src, dst)
		}()
	})
}

func startTLSProxy(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(connectHandler(t))
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

func proxyURL(t *testing.T, srv *httptest.Server, query string) string {
	t.Helper()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	u.RawQuery = query
	return u.String()
}

func dialEcho(t *testing.T, proxyURL, echo string) error {
	t.Helper()
	d, err := NewProxy(proxyURL)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := d.DialContext(ctx, "tcp", echo)
	if err != nil {
		return err
	}
	defer c.Close()
	if _, err := c.Write([]byte("ping")); err != nil {
		return err
	}
	got := make([]byte, 4)
	if _, err := io.ReadFull(c, got); err != nil {
		return err
	}
	if string(got) != "ping" {
		t.Fatalf("echo through proxy: got %q", got)
	}
	return nil
}

func TestHTTPSProxyRejectsUntrustedCertificate(t *testing.T) {
	srv := startTLSProxy(t)
	echo := startEcho(t)

	err := dialEcho(t, proxyURL(t, srv, ""), echo)
	if err == nil {
		t.Fatal("dial through HTTPS proxy with self-signed certificate succeeded, want certificate error")
	}
	var unknown x509.UnknownAuthorityError
	if !errors.As(err, &unknown) {
		t.Fatalf("want unknown authority error, got %v", err)
	}
}

func TestHTTPSProxyInsecureOptIn(t *testing.T) {
	srv := startTLSProxy(t)
	echo := startEcho(t)

	if err := dialEcho(t, proxyURL(t, srv, "insecure=true"), echo); err != nil {
		t.Fatalf("dial with insecure=true: %v", err)
	}
}

func TestHTTPSProxyVerifiesWithTrustedCA(t *testing.T) {
	srv := startTLSProxy(t)
	echo := startEcho(t)

	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	old := proxyRootCAs
	proxyRootCAs = pool
	t.Cleanup(func() { proxyRootCAs = old })

	// another HTTPS proxy created first must not change the server name used for this one
	if _, err := NewProxy("https://example.org:8443"); err != nil {
		t.Fatal(err)
	}

	if err := dialEcho(t, proxyURL(t, srv, ""), echo); err != nil {
		t.Fatalf("dial through trusted HTTPS proxy: %v", err)
	}
}

func TestHTTPProxyStillWorks(t *testing.T) {
	srv := httptest.NewServer(connectHandler(t))
	t.Cleanup(srv.Close)
	echo := startEcho(t)

	if err := dialEcho(t, srv.URL, echo); err != nil {
		t.Fatalf("dial through HTTP proxy: %v", err)
	}
}

func TestNewProxyRejectsBadInsecureOption(t *testing.T) {
	for _, u := range []string{
		"https://127.0.0.1:8443?insecure=maybe",
		"http://127.0.0.1:8080?insecure=true",
		"socks5://127.0.0.1:1080?insecure=true",
	} {
		if _, err := NewProxy(u); err == nil {
			t.Errorf("NewProxy(%q): want error", u)
		}
	}
}

func TestNewProxyErrorHidesCredentials(t *testing.T) {
	for _, u := range []string{
		"http://user:secretpw@127.0.0.1:8080/%zz",
		"ftp://user:secretpw@127.0.0.1:21",
	} {
		_, err := NewProxy(u)
		if err == nil {
			t.Fatalf("NewProxy(%q): want error", u)
		}
		if strings.Contains(err.Error(), "secretpw") {
			t.Errorf("NewProxy(%q) error leaks password: %v", u, err)
		}
	}
}
