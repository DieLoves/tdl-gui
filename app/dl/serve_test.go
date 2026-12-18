package dl

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gotd/td/tg"
	"github.com/stretchr/testify/require"

	"github.com/iyear/tdl/core/tmedia"
	"github.com/iyear/tdl/pkg/tmessage"
)

const testServeToken = "secret-token"

type serveFetcher struct {
	calls []serveItem
	err   error
}

func (f *serveFetcher) fetch(_ context.Context, item serveItem) (*media, error) {
	f.calls = append(f.calls, item)
	if f.err != nil {
		return nil, f.err
	}
	return &media{Media: &tmedia.Media{Name: "a.mp4", Size: 2}, mime: "video/mp4"}, nil
}

func newTestServeHandler(f *serveFetcher) http.Handler {
	dialogs := [][]*tmessage.Dialog{{
		{Peer: &tg.InputPeerChannel{ChannelID: 1, AccessHash: 10}, Messages: []int{2, 3}},
	}}
	return newServeHandler(testServeToken, newServeList(dialogs), f.fetch,
		func(w http.ResponseWriter, _ *http.Request, m *media) {
			_, _ = w.Write([]byte(m.Name))
		})
}

func serveGet(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestServeStreamsListedMessage(t *testing.T) {
	f := &serveFetcher{}
	h := newTestServeHandler(f)

	for range 2 {
		rec := serveGet(h, "/"+testServeToken+"/-1000000000001/2")
		require.Equal(t, http.StatusOK, rec.Code)
		require.Equal(t, "a.mp4", rec.Body.String())
	}

	require.Len(t, f.calls, 1, "media must be cached after the first request")
	require.Equal(t, &tg.InputPeerChannel{ChannelID: 1, AccessHash: 10}, f.calls[0].peer)
	require.Equal(t, 2, f.calls[0].msg)
}

func TestServeRejectsMessageOutsideList(t *testing.T) {
	f := &serveFetcher{}
	h := newTestServeHandler(f)

	for _, path := range []string{
		"/" + testServeToken + "/-1000000000001/4",
		"/" + testServeToken + "/777/2",
		"/" + testServeToken + "/1/2", // raw channel ID without the TDLib prefix
		"/" + testServeToken + "/username/2",
	} {
		require.Equal(t, http.StatusNotFound, serveGet(h, path).Code, path)
	}
	require.Empty(t, f.calls)
}

func TestServeRequiresToken(t *testing.T) {
	f := &serveFetcher{}
	h := newTestServeHandler(f)

	for _, path := range []string{"/", "/-1000000000001/2", "/wrong-token/1/2", "/wrong-token/"} {
		require.Equal(t, http.StatusNotFound, serveGet(h, path).Code, path)
	}
	require.Empty(t, f.calls)
}

func TestServeIndexListsOnlyListedMessages(t *testing.T) {
	h := newTestServeHandler(&serveFetcher{})

	rec := serveGet(h, "/"+testServeToken+"/")
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `href="-1000000000001/2"`)
	require.Contains(t, rec.Body.String(), `href="-1000000000001/3"`)
}

func TestServeHidesInternalErrors(t *testing.T) {
	h := newTestServeHandler(&serveFetcher{err: errors.New("CHANNEL_PRIVATE internal detail")})

	rec := serveGet(h, "/"+testServeToken+"/-1000000000001/2")
	require.Equal(t, http.StatusBadGateway, rec.Code)
	require.NotContains(t, rec.Body.String(), "internal detail")
}

func TestServeDownloadHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	setDownloadHeaders(rec, &media{Media: &tmedia.Media{Name: "a\"; b=c.mp4"}})

	disposition, params, err := mime.ParseMediaType(rec.Header().Get("Content-Disposition"))
	require.NoError(t, err)
	require.Equal(t, "attachment", disposition)
	require.Equal(t, "a\"; b=c.mp4", params["filename"])
	require.NotContains(t, params, "b")
	require.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
}

func TestServeAddrDefaultsToLoopback(t *testing.T) {
	require.Equal(t, "127.0.0.1:8080", serveAddr("127.0.0.1", 8080))
	require.Equal(t, "[::1]:8080", serveAddr("::1", 8080))
}

func TestNewServeTokenIsRandom(t *testing.T) {
	a, err := newServeToken()
	require.NoError(t, err)
	b, err := newServeToken()
	require.NoError(t, err)
	require.Len(t, a, 32)
	require.NotEqual(t, a, b)
}

func TestServeKeepsPeersWithSameRawID(t *testing.T) {
	user := &tg.InputPeerUser{UserID: 1}
	channel := &tg.InputPeerChannel{ChannelID: 1}
	list := newServeList([][]*tmessage.Dialog{{
		{Peer: user, Messages: []int{2}},
		{Peer: channel, Messages: []int{2}},
	}})

	require.Len(t, list.keys, 2)
	require.Equal(t, user, list.items["1/2"].peer)
	require.Equal(t, channel, list.items["-1000000000001/2"].peer)
}
