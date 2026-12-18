package tclient

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"

	"github.com/gotd/td/telegram/dcs"

	"github.com/iyear/tdl/core/util/netutil"
)

// warnCertificateErrors prints the first proxy certificate failure to w.
// gotd treats dial errors as temporary and retries them quietly until the
// reconnect timeout, so without this the user sees only a long hang.
func warnCertificateErrors(dial dcs.DialFunc, w io.Writer) dcs.DialFunc {
	var once sync.Once
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := dial(ctx, network, addr)
		if err != nil && netutil.IsCertificateError(err) {
			once.Do(func() {
				_, _ = fmt.Fprintf(w, "Warning: cannot connect through the proxy, retrying: %v\n", err)
			})
		}
		return conn, err
	}
}
