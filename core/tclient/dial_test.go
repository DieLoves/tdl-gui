package tclient

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
)

func TestWarnCertificateErrorsPrintsOnce(t *testing.T) {
	certErr := fmt.Errorf("tls handshake with proxy: %w", x509.UnknownAuthorityError{})
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		return nil, certErr
	}

	var out bytes.Buffer
	d := warnCertificateErrors(dial, &out)
	for i := 0; i < 3; i++ {
		if _, err := d(context.Background(), "tcp", "149.154.167.50:443"); !errors.Is(err, certErr) {
			t.Fatalf("dial error = %v, want the original error", err)
		}
	}

	if n := strings.Count(out.String(), "certificate"); n != 1 {
		t.Fatalf("warning printed %d times, want once: %q", n, out.String())
	}
}

func TestWarnCertificateErrorsIgnoresOtherErrors(t *testing.T) {
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		return nil, errors.New("connection refused")
	}

	var out bytes.Buffer
	d := warnCertificateErrors(dial, &out)
	_, _ = d(context.Background(), "tcp", "149.154.167.50:443")

	if out.Len() != 0 {
		t.Fatalf("unexpected warning: %q", out.String())
	}
}
