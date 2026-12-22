package mtclient

import (
	"context"
	"errors"
	"fmt"

	"github.com/teamgram/proto/mtproto"
)

// Pending is a request sent with Start.
type Pending struct {
	cl    *call
	msgID int64
}

// MsgID is the msg_id the request was sent with first, what invokeAfterMsg
// names.
func (p *Pending) MsgID() int64 { return p.msgID }

// Wait returns the serialized result of the request, or its *RPCError.
func (p *Pending) Wait(ctx context.Context) ([]byte, error) {
	select {
	case <-p.cl.done:
		return p.cl.result, p.cl.err
	case <-ctx.Done():
		return nil, fmt.Errorf("mtclient: %s: %w", p.cl.name, ctx.Err())
	}
}

// Join opens one more connection of the session, for StartOn; the answers
// may come on any of them. It returns the number of the connection: Dial
// opened number 0.
func (c *Client) Join(ctx context.Context) (int, error) {
	t, err := c.cfg.dial(ctx)
	if err != nil {
		return 0, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil || c.closing {
		_ = t.Close()
		return 0, errors.Join(ErrClosed, c.err)
	}
	c.joined = append(c.joined, t)
	c.joinedReads.Add(1)
	go func() {
		defer c.joinedReads.Done()
		c.readFrom(t)
	}()
	return len(c.joined), nil
}

// Start sends the requests made by build in one packet (several in a
// container, in their order) without waiting for the answers. Each build is
// given the msg_ids of the requests before it in the packet.
func (c *Client) Start(build ...func(before []int64) mtproto.TLObject) ([]*Pending, error) {
	return c.StartOn(0, build...)
}

// StartOn is Start on the connection conn (Join).
func (c *Client) StartOn(conn int, build ...func(before []int64) mtproto.TLObject) ([]*Pending, error) {
	if len(build) == 0 {
		return nil, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return nil, c.err
	}
	t := c.t
	if conn != 0 {
		t = c.joined[conn-1]
	}
	var (
		started []*Pending
		msgs    []outMsg
		ids     []int64
	)
	for _, b := range build {
		req := b(ids)
		body, err := encodeObject(req, c.cfg.Layer)
		if err != nil {
			return nil, err
		}
		id := c.newMsgIDLocked()
		cl := &call{encode: func(int64) ([]byte, error) { return body, nil }, name: typeName(req), msgID: id, done: make(chan struct{})}
		started = append(started, &Pending{cl: cl, msgID: id})
		msgs = append(msgs, outMsg{id: id, seqno: c.seqNoLocked(true), body: body, name: cl.name})
		ids = append(ids, id)
	}
	for _, p := range started {
		c.calls[p.msgID] = p.cl
	}
	if err := c.writeToLocked(t, msgs); err != nil {
		for _, id := range ids {
			delete(c.calls, id)
		}
		return nil, err
	}
	return started, nil
}

// After wraps req to run after the requests ids of the session:
// invokeAfterMsg for one, invokeAfterMsgs otherwise.
func (c *Client) After(req mtproto.TLObject, ids ...int64) (mtproto.TLObject, error) {
	body, err := encodeObject(req, c.cfg.Layer)
	if err != nil {
		return nil, err
	}
	if len(ids) == 1 {
		return &mtproto.TLInvokeAfterMsg{Constructor: mtproto.CRC32_invokeAfterMsg, MsgId: ids[0], Query: body}, nil
	}
	return &mtproto.TLInvokeAfterMsgs{Constructor: mtproto.CRC32_invokeAfterMsgs, MsgIds: ids, Query: body}, nil
}
