package cmd

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExtensionClientRejectsBadProxy(t *testing.T) {
	for _, p := range []string{"ftp://127.0.0.1:21", "localhost:1080", "https://127.0.0.1:8443?insecure=maybe"} {
		_, err := newExtensionClient(p)
		require.Error(t, err, p)
	}
}

func TestExtensionClientAcceptsProxy(t *testing.T) {
	for _, p := range []string{"", "socks5://127.0.0.1:1080", "http://127.0.0.1:8080", "https://127.0.0.1:8443"} {
		c, err := newExtensionClient(p)
		require.NoError(t, err, p)
		require.NotNil(t, c, p)
	}
}
