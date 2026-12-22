package gnet

import (
	"errors"
	"sync"
)

// Limits of a send queue. A client has at most a few megabytes on their way
// (upload parts of 512 KB, several at once), so a queue this long means that
// session takes nothing: the connection is closed, and the client sends again
// what was not acknowledged.
const (
	maxQueuedSends     = 8192
	maxQueuedSendBytes = 64 << 20
)

var errSendQueueFull = errors.New("too many messages wait for session")

// sendQueue holds the messages of one connection on their way to session.
// They go one at a time, each when session has the one before: given to the
// worker pool on their own they overtook each other, and messages sent one
// right after another were stored in another order (task 163). A connection
// waits only for itself; session answers as soon as it has queued a message,
// not when the message is handled.
type sendQueue struct {
	mu      sync.Mutex
	tasks   []queuedSend
	bytes   int
	running bool // a worker is taking tasks
}

type queuedSend struct {
	size int
	run  func()
}

// push adds a task of size bytes and tells whether a worker must be started
// for it. force ignores the limits.
func (q *sendQueue) push(t queuedSend, force bool) (start bool, err error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !force && (len(q.tasks) >= maxQueuedSends || q.bytes+t.size > maxQueuedSendBytes) {
		return false, errSendQueueFull
	}
	q.tasks = append(q.tasks, t)
	q.bytes += t.size
	start = !q.running
	q.running = true
	return start, nil
}

// pop takes the next task; without one the worker is done.
func (q *sendQueue) pop() (func(), bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.tasks) == 0 {
		q.tasks = nil
		q.running = false
		return nil, false
	}
	t := q.tasks[0]
	q.tasks[0] = queuedSend{}
	q.tasks = q.tasks[1:]
	q.bytes -= t.size
	return t.run, true
}

// abandon drops the tasks of a queue whose worker could not be started.
func (q *sendQueue) abandon() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tasks, q.bytes, q.running = nil, 0, false
}

// submitInOrder runs task in the worker pool after the tasks given to q
// before it. A panic in a task closes connection connId, and the tasks behind
// it still run: the last one tells session that the connection is gone.
func (s *Server) submitInOrder(connId int64, q *sendQueue, size int, force bool, task func()) error {
	start, err := q.push(queuedSend{size: size, run: task}, force)
	if err != nil || !start {
		return err
	}
	err = s.pool.Submit(func() {
		for {
			run, ok := q.pop()
			if !ok {
				return
			}
			s.runTask(connId, run)
		}
	})
	if err != nil {
		q.abandon()
	}
	return err
}
