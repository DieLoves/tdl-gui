package dl

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"mime"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/fatih/color"
	"github.com/go-faster/errors"
	"github.com/gorilla/mux"
	"github.com/gotd/contrib/http_io"
	"github.com/gotd/contrib/partio"
	"github.com/gotd/contrib/tg_io"
	"github.com/gotd/td/constant"
	"github.com/gotd/td/tg"
	"github.com/spf13/viper"
	"go.uber.org/zap"

	"github.com/iyear/tdl/core/dcpool"
	"github.com/iyear/tdl/core/logctx"
	"github.com/iyear/tdl/core/tmedia"
	"github.com/iyear/tdl/core/util/tutil"
	"github.com/iyear/tdl/pkg/consts"
	"github.com/iyear/tdl/pkg/tmessage"
)

//go:embed serve.go.tmpl
var tmpl string

var serveIndex = template.Must(template.New("serve.go.tmpl").Parse(tmpl))

// serveItem is a message the user asked to serve.
type serveItem struct {
	peer tg.InputPeerClass
	msg  int
}

// serveList holds the only messages the server may expose, keyed by
// "peerID/messageID" with TDLib-style peer IDs, so users, chats and channels
// with the same raw ID do not collide.
type serveList struct {
	keys  []string
	items map[string]serveItem
}

func newServeList(dialogs [][]*tmessage.Dialog) serveList {
	list := serveList{items: make(map[string]serveItem)}
	for _, dialog := range dialogs {
		for _, d := range dialog {
			for _, m := range d.Messages {
				key := fmt.Sprintf("%d/%d", servePeerID(d.Peer), m)
				if _, ok := list.items[key]; ok {
					continue
				}
				list.keys = append(list.keys, key)
				list.items[key] = serveItem{peer: d.Peer, msg: m}
			}
		}
	}
	return list
}

func servePeerID(peer tg.InputPeerClass) int64 {
	var id constant.TDLibPeerID
	switch p := peer.(type) {
	case *tg.InputPeerUser:
		id.User(p.UserID)
	case *tg.InputPeerChat:
		id.Chat(p.ChatID)
	case *tg.InputPeerChannel:
		id.Channel(p.ChannelID)
	default:
		return tutil.GetInputPeerID(peer)
	}
	return int64(id)
}

type (
	serveFetch  func(ctx context.Context, item serveItem) (*media, error)
	serveStream func(w http.ResponseWriter, r *http.Request, m *media)
)

// newServeHandler exposes only the listed messages, under a secret path prefix.
func newServeHandler(token string, list serveList, fetch serveFetch, stream serveStream) http.Handler {
	validToken := func(r *http.Request) bool {
		return subtle.ConstantTimeCompare([]byte(mux.Vars(r)["token"]), []byte(token)) == 1
	}

	router := mux.NewRouter()
	cache := &sync.Map{} // map[string]*media

	router.HandleFunc("/{token}/", func(w http.ResponseWriter, r *http.Request) {
		if !validToken(r) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = serveIndex.Execute(w, list.keys)
	})

	router.HandleFunc("/{token}/{peer:-?[0-9]+}/{message:[0-9]+}", func(w http.ResponseWriter, r *http.Request) {
		vars := mux.Vars(r)
		key := vars["peer"] + "/" + vars["message"]
		item, ok := list.items[key]
		if !validToken(r) || !ok {
			http.NotFound(w, r)
			return
		}

		var m *media
		if cached, ok := cache.Load(key); ok {
			m = cached.(*media)
		} else {
			fetched, err := fetch(r.Context(), item)
			if err != nil {
				http.Error(w, http.StatusText(http.StatusBadGateway), http.StatusBadGateway)
				return
			}
			m = fetched
			cache.Store(key, m)
		}

		stream(w, r, m)
	})

	return router
}

func setDownloadHeaders(w http.ResponseWriter, m *media) {
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": m.Name})
	if disposition == "" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func serveAddr(host string, port int) string {
	return net.JoinHostPort(host, strconv.Itoa(port))
}

func newServeToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", errors.Wrap(err, "generate token")
	}
	return hex.EncodeToString(b), nil
}

func serve(ctx context.Context,
	pool dcpool.Pool,
	dialogs [][]*tmessage.Dialog,
	host string,
	port int,
	takeout bool,
	selector mediaSelector,
) error {
	log := logctx.From(ctx).Named("serve")

	token, err := newServeToken()
	if err != nil {
		return err
	}

	fetch := func(ctx context.Context, item serveItem) (*media, error) {
		msg, err := tutil.GetSingleMessage(ctx, pool.Default(ctx), item.peer, item.msg)
		if err != nil {
			log.Error("Resolve message", zap.Int("message", item.msg), zap.Error(err))
			return nil, errors.Wrap(err, "resolve message")
		}

		primary, ok := tmedia.GetMedia(msg)
		if !ok {
			log.Error("Message has no downloadable media", zap.Int("message", item.msg))
			return nil, errors.New("message has no downloadable media")
		}

		return selector.selectMedia(msg.Media, primary), nil
	}

	stream := func(w http.ResponseWriter, r *http.Request, m *media) {
		api := pool.Client(ctx, m.DC)
		if takeout {
			api = pool.Takeout(ctx, m.DC)
		}

		u := partio.NewStreamer(
			tg_io.NewDownloader(api).ChunkSource(m.Size, m.InputFileLoc),
			int64(viper.GetInt(consts.FlagPartSize)))

		setDownloadHeaders(w, m)

		http_io.NewHandler(u, m.Size).
			WithContentType(m.mime).
			WithLog(log).
			ServeHTTP(w, r)
	}

	addr := serveAddr(host, port)
	s := &http.Server{
		Addr:              addr,
		Handler:           newServeHandler(token, newServeList(dialogs), fetch, stream),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	go func() {
		<-ctx.Done()
		_ = s.Shutdown(ctx)
	}()

	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		color.Yellow("Listening on %s: anyone who can reach this address and knows the link below can download the files.", addr)
	}
	color.Green("(Beta) Serving on http://%s/%s/", addr, token)

	if err = s.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
