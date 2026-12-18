package downloader

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"

	"github.com/iyear/tdl/core/dcpool"
)

func TestDownloadReportsFailureToProgress(t *testing.T) {
	rejected := errors.New("FILE_REFERENCE_EXPIRED")
	elem := &failElem{}
	progress := &failProgress{done: map[Elem]error{}}

	d := New(Options{
		Pool:     failPool{client: tg.NewClient(failInvoker{err: rejected})},
		Threads:  1,
		Iter:     &failIter{elems: []Elem{elem}},
		Progress: progress,
	})

	if err := d.Download(context.Background(), 1); err != nil {
		t.Fatalf("Download() = %v, want nil so other files keep downloading", err)
	}

	err, ok := progress.done[elem]
	if !ok {
		t.Fatal("OnDone was not called")
	}
	if !errors.Is(err, rejected) {
		t.Fatalf("OnDone error = %v, want %v", err, rejected)
	}
}

type failPool struct {
	dcpool.Pool
	client *tg.Client
}

func (p failPool) Client(context.Context, int) *tg.Client { return p.client }

type failInvoker struct{ err error }

func (i failInvoker) Invoke(context.Context, bin.Encoder, bin.Decoder) error { return i.err }

type failFile struct{}

func (failFile) Location() tg.InputFileLocationClass { return &tg.InputDocumentFileLocation{ID: 1} }
func (failFile) Size() int64                         { return 10 }
func (failFile) DC() int                             { return 1 }

type failElem struct{}

func (*failElem) File() File      { return failFile{} }
func (*failElem) To() io.WriterAt { return discardWriterAt{} }
func (*failElem) AsTakeout() bool { return false }

type discardWriterAt struct{}

func (discardWriterAt) WriteAt(p []byte, _ int64) (int, error) { return len(p), nil }

type failIter struct {
	elems []Elem
	cur   Elem
}

func (i *failIter) Next(context.Context) bool {
	if len(i.elems) == 0 {
		return false
	}
	i.cur, i.elems = i.elems[0], i.elems[1:]
	return true
}

func (i *failIter) Value() Elem { return i.cur }
func (i *failIter) Err() error  { return nil }

type failProgress struct {
	mu   sync.Mutex
	done map[Elem]error
}

func (*failProgress) OnAdd(Elem)                     {}
func (*failProgress) OnDownload(Elem, ProgressState) {}
func (p *failProgress) OnDone(elem Elem, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.done[elem] = err
}
