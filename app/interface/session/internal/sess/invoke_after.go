package sess

import (
	"context"
	"encoding/binary"
	"slices"
	"time"

	"github.com/teamgram/proto/mtproto"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/status"
)

// How long a request in invokeAfterMsg(s) waits, checked once a second
// (session.onTimer).
const (
	// invokeAfterWait bounds the wait for a message that is being handled.
	// Telegram gives up after 0.5 seconds, a "value [that] may change in the
	// future" (core.telegram.org/api/invoking). Here it is long enough for a
	// chain of messages written without a connection: the requests of a key
	// run one after another, and a chain cut in the middle is sent again.
	invokeAfterWait = 10 * time.Second
	// invokeAfterUnseenWait bounds the wait for a message that has not come:
	// it may still arrive on another connection of the session, or it was
	// handled by a session service that has restarted since.
	invokeAfterUnseenWait = 500 * time.Millisecond
)

// The requests one session may have waiting, and their size. When the first of
// a chain fails, all those behind it are answered at once, before anything is
// sent: their answers must fit in the outgoing queue, which drops the oldest.
const (
	maxInvokeAfterWaiting = maxOutgoingQueueSize * 3 / 4
	maxInvokeAfterBytes   = 4 << 20
)

// The answers to a request whose turn does not come
// (core.telegram.org/api/invoking, "Sequential Requests"); on both, the
// clients send it again after the messages it names. errors.json lists other
// codes too, and these are the ones all the clients take: iOS knows
// MSG_WAIT_TIMEOUT with 400 only, and MSG_WAIT_FAILED with 400 fails the
// message there (MTRequestMessageService.m:931-962), Android takes both
// (ConnectionsManager.cpp:1243-1250, 1305-1313), Desktop
// (mtp_instance.cpp:1630) and Web (apiManager.ts:1014) go by the text.
var (
	errMsgWaitFailed  = status.Error(mtproto.ErrInternal, "MSG_WAIT_FAILED")
	errMsgWaitTimeout = status.Error(mtproto.ErrBadRequest, "MSG_WAIT_TIMEOUT")
)

// waitingRequest is a request in invokeAfterMsg(s) that waits for the
// messages it names.
type waitingRequest struct {
	ctx      context.Context
	clientIp string
	msg      *inboxMsg
	query    mtproto.TLObject
	chain    invokeChain

	after []int64 // the messages named, each once
	left  int     // how many of them have not succeeded yet
	size  int
	since time.Time
	// seen: every message named had come when invokeAfterUnseenWait was over.
	seen bool
	done bool // answered, or handled
}

// invokeAfterQueue holds the waiting requests of a session. Like the rest of
// the session it belongs to the wrapper's runLoop.
type invokeAfterQueue struct {
	requests []*waitingRequest           // in the order they came, done ones too until the next expiry
	byMsgId  map[int64][]*waitingRequest // by the messages they wait for
	count    int                         // of those not done
	bytes    int
}

func newInvokeAfterQueue() *invokeAfterQueue {
	return &invokeAfterQueue{byMsgId: make(map[int64][]*waitingRequest)}
}

func (q *invokeAfterQueue) add(w *waitingRequest, waitFor []int64) {
	q.requests = append(q.requests, w)
	for _, id := range waitFor {
		q.byMsgId[id] = append(q.byMsgId[id], w)
	}
	q.count++
	q.bytes += w.size
}

// finish marks w done; the queue forgets it at the next expiry (compact).
func (q *invokeAfterQueue) finish(w *waitingRequest) {
	w.done = true
	q.count--
	q.bytes -= w.size
}

// compact forgets the done requests under the messages they still named: one
// of those may never come.
func (q *invokeAfterQueue) compact() {
	for id, waiting := range q.byMsgId {
		waiting = slices.DeleteFunc(waiting, func(w *waitingRequest) bool { return w.done })
		if len(waiting) == 0 {
			delete(q.byMsgId, id)
		} else {
			q.byMsgId[id] = waiting
		}
	}
}

// outcomeOf tells how the request msgId of the session ended; received is
// false for a message that has not come as a request.
func (c *session) outcomeOf(msgId int64) (outcome requestOutcome, received bool) {
	m := c.inQueue.Lookup(msgId)
	switch {
	case m == nil || m.state == NONE:
		// A container is known too, and nothing answers it.
		return outcomeNone, false
	case m.outcome != outcomeNone:
		return m.outcome, true
	case m.state&NEED_NO_ACK != 0:
		// A service message (ping, msgs_state_req) is handled as it comes.
		return outcomeSucceeded, true
	}
	return outcomeNone, true
}

// processAfter handles query, received as msgId in invokeAfterMsg(s), once
// the requests after have succeeded: at once when they have, else when the
// last of them is answered (requestDone). It is answered MSG_WAIT_FAILED when
// one of them failed or does not come, MSG_WAIT_TIMEOUT when one takes too
// long. The other requests of the session do not wait for it.
func (c *session) processAfter(ctx context.Context, clientIp string, msgId *inboxMsg, after []int64, query mtproto.TLObject, chain invokeChain, size int) {
	named := make(map[int64]struct{}, len(after))
	ids := make([]int64, 0, len(after))
	for _, id := range after {
		if _, ok := named[id]; ok {
			continue
		}
		named[id] = struct{}{}
		// A message older than those the session remembers is refused should
		// it come now, and how it ended is forgotten.
		outcome, received := c.outcomeOf(id)
		if outcome == outcomeFailed || (!received && id < c.inQueue.GetMinMsgId()) {
			c.answerWaiting(ctx, msgId, errMsgWaitFailed)
			return
		}
		if outcome != outcomeSucceeded {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		c.processMsg(ctx, c.getGatewayId(), clientIp, msgId, query, chain)
		return
	}

	w := &waitingRequest{
		ctx:      ctx,
		clientIp: clientIp,
		msg:      msgId,
		query:    query,
		chain:    chain,
		after:    ids,
		left:     len(ids),
		size:     size + 8*len(ids),
		since:    time.Now(),
	}
	if c.after.count >= maxInvokeAfterWaiting || c.after.bytes+w.size > maxInvokeAfterBytes {
		logx.WithContext(ctx).Errorf("processAfter - msg_id %d: %d requests of %d bytes wait already", msgId.msgId, c.after.count, c.after.bytes)
		c.answerWaiting(ctx, msgId, errMsgWaitTimeout)
		return
	}
	// Received: the same message sent again is a duplicate.
	msgId.state = RECEIVED | RPC_PROCESSING
	c.after.add(w, ids)
}

// answerWaiting refuses a request whose turn does not come.
func (c *session) answerWaiting(ctx context.Context, msgId *inboxMsg, err error) {
	msgId.state = RECEIVED | RESPONSE_GENERATED
	c.sendRpcResultToQueue(ctx, c.getGatewayId(), msgId.msgId, mtproto.NewRpcError(err))
}

// requestDone records how the request msgId ended and lets the requests that
// wait for it go on. The requests it starts go to the services with the
// others of the wrapper (MainAuthWrapper.flushRpcRequests).
func (c *session) requestDone(ctx context.Context, msgId int64, outcome requestOutcome) {
	if m := c.inQueue.Lookup(msgId); m != nil && m.outcome == outcomeNone {
		m.outcome = outcome
	}

	waiting, ok := c.after.byMsgId[msgId]
	if !ok {
		return
	}
	delete(c.after.byMsgId, msgId)
	for _, w := range waiting {
		switch {
		case w.done:
		case outcome == outcomeFailed:
			c.after.finish(w)
			c.answerWaiting(w.ctx, w.msg, errMsgWaitFailed)
		default:
			w.left--
			if w.left > 0 {
				continue
			}
			c.after.finish(w)
			c.processMsg(w.ctx, c.getGatewayId(), w.clientIp, w.msg, w.query, w.chain)
			c.serviceMsgDone(w.ctx, w.msg)
		}
	}
}

// serviceMsgDone is requestDone for a service message, which is handled as it
// comes and has no rpc_result.
func (c *session) serviceMsgDone(ctx context.Context, msg *inboxMsg) {
	if msg.outcome == outcomeNone && msg.state&NEED_NO_ACK != 0 {
		c.requestDone(ctx, msg.msgId, outcomeSucceeded)
	}
}

// expireAfter answers the requests that have waited long enough.
func (c *session) expireAfter(now time.Time) {
	requests := c.after.requests
	if len(requests) == 0 {
		return
	}
	// Answering one ends the wait of those behind it, and may add new ones.
	c.after.requests = nil
	for _, w := range requests {
		if w.done {
			continue
		}
		waited := now.Sub(w.since)
		if !w.seen && waited >= invokeAfterUnseenWait {
			w.seen = true
			for _, id := range w.after {
				if _, received := c.outcomeOf(id); !received {
					w.seen = false
					break
				}
			}
			if !w.seen {
				c.expire(w, errMsgWaitFailed)
				continue
			}
		}
		if waited >= invokeAfterWait {
			c.expire(w, errMsgWaitTimeout)
			continue
		}
		c.after.requests = append(c.after.requests, w)
	}
	if len(c.after.requests) < len(requests) {
		c.after.compact()
	}
}

func (c *session) expire(w *waitingRequest, err error) {
	logx.WithContext(w.ctx).Infof("invokeAfterMsg - msg_id %d waited for %d messages: %v", w.msg.msgId, w.left, err)
	c.after.finish(w)
	c.answerWaiting(w.ctx, w.msg, err)
}

// encodedOutcome is the outcome of an rpc_result that is encoded already:
// constructor, req_msg_id, the result.
func encodedOutcome(rpcResult []byte) requestOutcome {
	const resultAt = 4 + 8
	if len(rpcResult) >= resultAt+4 &&
		mtproto.TLConstructor(int32(binary.LittleEndian.Uint32(rpcResult[resultAt:]))) == mtproto.CRC32_rpc_error {
		return outcomeFailed
	}
	return outcomeSucceeded
}
