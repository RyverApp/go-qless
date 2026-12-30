package qless

import (
	"slices"
	"sync"

	"github.com/gomodule/redigo/redis"
)

type Events struct {
	pool *redis.Pool

	// locks following
	l           sync.Mutex
	c           *redis.PubSubConn
	subscribers []chan<- any
}

var channels = []any{"ql:log", "ql:canceled", "ql:completed", "ql:failed", "ql:popped", "ql:stalled", "ql:put", "ql:track", "ql:untrack"}

func (e *Events) Subscribe(ch chan<- any) error {
	e.l.Lock()
	defer e.l.Unlock()

	e.subscribers = append(e.subscribers, ch)

	if e.c == nil {
		return e.start()
	}
	return nil
}

func (e *Events) Unsubscribe(ch chan<- any) {
	e.l.Lock()
	defer e.l.Unlock()

	for i := 0; i < len(e.subscribers); i++ {
		if e.subscribers[i] == ch {
			close(ch)
			l := len(e.subscribers) - 1
			e.subscribers[i] = e.subscribers[l]
			e.subscribers[l] = nil
			e.subscribers = e.subscribers[:l]
		}
	}

	if len(e.subscribers) == 0 {
		e.subscribers = nil
	}
}

func (e *Events) start() error {
	psc := &redis.PubSubConn{Conn: e.pool.Get()}
	if err := psc.Subscribe(channels...); err != nil {
		_ = psc.Conn.Close()
		return err
	}

	e.c = psc
	go e.run(psc)

	return nil
}

func (e *Events) Close() {
	e.l.Lock()
	defer e.l.Unlock()

	e.closeSubscribers()

	if e.c != nil {
		// Only run may read from or close the connection, and the reply to this wakes it up to do so.
		_ = e.c.Unsubscribe()
		e.c = nil
	}
}

func (e *Events) run(psc *redis.PubSubConn) {
	// Closing returns the connection to the pool, which reads from it, so this must wait until nothing else is receiving.
	defer func() { _ = psc.Conn.Close() }()

	// Events can be any time apart, so the connection's read timeout must not apply.
	for e.dispatch(psc, psc.ReceiveWithTimeout(0)) {
	}
}

// dispatch sends val to the subscribers and reports whether to keep receiving from psc.
func (e *Events) dispatch(psc *redis.PubSubConn, val any) bool {
	e.l.Lock()
	defer e.l.Unlock()

	// Close was called, and any current subscribers belong to a newer connection.
	if e.c != psc {
		return false
	}

	e.subscribers = slices.DeleteFunc(e.subscribers, func(ch chan<- any) bool {
		select {
		case ch <- val:
			return false
		default:
			// blocking channels are removed
			close(ch)
			return true
		}
	})

	if _, ok := val.(error); ok {
		e.closeSubscribers()
	}

	if len(e.subscribers) == 0 {
		e.c = nil
		return false
	}
	return true
}

func (e *Events) closeSubscribers() {
	for _, ch := range e.subscribers {
		close(ch)
	}
	e.subscribers = nil
}
