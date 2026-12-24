package runner

import (
	"context"
	"sync"
)

// turnQueue runs jobs that share a key one at a time, in the order they joined.
type turnQueue struct {
	mu    sync.Mutex
	tails map[string]chan struct{}
}

func newTurnQueue() *turnQueue {
	return &turnQueue{tails: make(map[string]chan struct{})}
}

// turn is a place in the queue of one key.
type turn struct {
	ready <-chan struct{} // closed once the job before it is done; nil if there was none
	leave func()
}

func (q *turnQueue) join(key string) turn {
	q.mu.Lock()
	defer q.mu.Unlock()
	done := make(chan struct{})
	ready := q.tails[key]
	q.tails[key] = done
	return turn{ready: ready, leave: func() {
		q.mu.Lock()
		defer q.mu.Unlock()
		if q.tails[key] == done {
			delete(q.tails, key)
		}
		close(done)
	}}
}

// empty tells whether all jobs that joined are done.
func (q *turnQueue) empty() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.tails) == 0
}

// wait blocks until it is this job's turn. leave must be called either way.
func (t turn) wait(ctx context.Context) error {
	if t.ready == nil {
		return ctx.Err()
	}
	select {
	case <-t.ready:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}
