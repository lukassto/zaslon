package uiapp

import (
	"context"
	"sync"
	"time"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// hub fans the new audit entries out to the open live feeds. A slow feed loses
// messages instead of blocking the others.
type hub struct {
	mu   sync.Mutex
	subs map[chan uiapi.LiveMessage]struct{}
	buf  int
	last string
}

func newHub(buf int) *hub { return &hub{subs: map[chan uiapi.LiveMessage]struct{}{}, buf: buf} }

func (h *hub) publish(m uiapi.LiveMessage) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- m:
		default:
		}
	}
}

// Subscribe opens a feed that ends with ctx.
func (b *Backend) Subscribe(ctx context.Context) (<-chan uiapi.LiveMessage, error) {
	ch := make(chan uiapi.LiveMessage, b.hub.buf)
	b.hub.mu.Lock()
	b.hub.subs[ch] = struct{}{}
	b.hub.mu.Unlock()
	go func() {
		<-ctx.Done()
		b.hub.mu.Lock()
		delete(b.hub.subs, ch)
		b.hub.mu.Unlock()
		close(ch)
	}()
	return ch, nil
}

// Follow tails the audit log: it refreshes the index every poll interval and
// publishes new entries and changes of the index state, until ctx ends.
func (b *Backend) Follow(ctx context.Context) {
	tick := time.NewTicker(time.Duration(b.cfg.Live.PollMs) * time.Millisecond)
	defer tick.Stop()
	for {
		b.step(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (b *Backend) step(ctx context.Context) {
	fresh, err := b.deps.Index.Refresh(ctx)
	if err != nil {
		b.logf("index_refresh_failed", "error_class", "refresh")
	}
	if len(fresh) > 0 && len(fresh) <= b.cfg.Live.Buffer {
		last := b.deps.Index.Status().Entries
		first := last - len(fresh) + 1
		evs, ierr := b.deps.Index.After(ctx, first-1, len(fresh))
		if ierr == nil {
			for _, e := range evs {
				b.hub.publish(uiapi.LiveMessage{Event: &uiapi.LiveEvent{Event: e}})
			}
		}
	}
	st := b.indexStatus()
	key := st.State + st.Message
	if key != b.hub.last {
		b.hub.last = key
		b.hub.publish(uiapi.LiveMessage{Status: &uiapi.LiveStatus{Index: st}})
	}
}

// Refresh brings the index up to date once, for the first page load.
func (b *Backend) Refresh(ctx context.Context) { b.step(ctx) }
