package gnet

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand"
	"sync"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/crypto"
	"github.com/teamgram/teamgram-server/app/interface/gnetway/internal/dao"
	"github.com/teamgram/teamgram-server/app/interface/gnetway/internal/svc"
	"github.com/teamgram/teamgram-server/app/interface/session/session"

	"github.com/panjf2000/gnet/v2"
)

// orderDispatcher stands in for session: it keeps the msg_ids of each
// session in the order they came, 0 for the end of its connection.
type orderDispatcher struct {
	fakeDispatcher
	mu     sync.Mutex
	got    map[int64][]int64
	onSend func(sessionId, msgId int64) error
}

func (d *orderDispatcher) SendData(_ context.Context, _ int64, in *session.TLSessionSendDataToSession) error {
	sessionId, msgId := in.GetData().GetSessionId(), int64(binary.LittleEndian.Uint64(in.GetData().GetPayload()))
	var err error
	if d.onSend != nil {
		err = d.onSend(sessionId, msgId)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.got[sessionId] = append(d.got[sessionId], msgId)
	return err
}

func (d *orderDispatcher) CloseSession(_ context.Context, _ int64, in *session.TLSessionCloseSession) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.got[in.GetClient().GetSessionId()] = append(d.got[in.GetClient().GetSessionId()], 0)
	return nil
}

func (d *orderDispatcher) of(sessionId int64) []int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]int64(nil), d.got[sessionId]...)
}

func (h *testHarness) withOrder() *orderDispatcher {
	d := &orderDispatcher{got: map[int64][]int64{}}
	h.s.svcCtx = &svc.ServiceContext{Dao: &dao.Dao{SessionDispatcher: d}, GatewayId: "test-gateway"}
	return d
}

// orderFrame is a message msgId of sessionId with size bytes of content.
func orderFrame(key []byte, sessionId, msgId int64, size int) []byte {
	b := make([]byte, 0, 64+size)
	b = binary.LittleEndian.AppendUint64(b, 1)
	b = binary.LittleEndian.AppendUint64(b, uint64(sessionId))
	b = binary.LittleEndian.AppendUint64(b, uint64(msgId))
	b = binary.LittleEndian.AppendUint32(b, 1)
	b = binary.LittleEndian.AppendUint32(b, uint32(size))
	b = append(b, make([]byte, size)...)
	b = append(b, crypto.GenerateNonce(12+(16-(len(b)+12)%16)%16)...)
	frame, _ := clientEncrypt(testPermKeyId, key, b)
	return frame
}

func wantOrder(got []int64, n int) error {
	if len(got) != n+1 || got[n] != 0 {
		return fmt.Errorf("%d messages, the last %v; want %d and the end of the connection", len(got), got[max(len(got)-1, 0):], n)
	}
	for i, id := range got[:n] {
		if id != int64(i+1) {
			return fmt.Errorf("message %d is on place %d", id, i+1)
		}
	}
	return nil
}

// The messages of a connection reach session in the order they came, however
// long session takes for each, and its end comes after them; connections do
// not wait for each other.
func TestMessagesReachSessionInOrder(t *testing.T) {
	h := newTestHarness(t)
	d := h.withOrder()
	const stuck = int64(99)
	release := make(chan struct{})
	d.onSend = func(sessionId, _ int64) error {
		if sessionId == stuck {
			<-release
			return nil
		}
		time.Sleep(time.Duration(rand.Intn(300)) * time.Microsecond)
		if rand.Intn(10) == 0 {
			return errors.New("session is away")
		}
		return nil
	}
	info := testKeyInfo(t, testPermKeyId, mtproto.AuthKeyTypePerm, 0)
	h.s.PutAuthKey(newCheckedAuthKeyUtil(info, testNow, 0))

	const conns, messages = 5, 200
	slow := h.newConn(stuck, nil)
	h.sendFrame(slow, orderFrame(info.AuthKey, stuck, 1, 16))
	for id := int64(1); id <= conns; id++ {
		c := h.newConn(id, nil)
		for m := int64(1); m <= messages; m++ {
			if a := h.sendFrame(c, orderFrame(info.AuthKey, id, m, 16)); a != gnet.None {
				t.Fatalf("action %v", a)
			}
		}
		h.do(func() { h.s.OnClose(c, nil) })
	}
	for id := int64(1); id <= conns; id++ {
		h.waitFor("the end of the connection", func() bool { return len(d.of(id)) == messages+1 })
		if err := wantOrder(d.of(id), messages); err != nil {
			t.Errorf("connection %d: %v", id, err)
		}
	}
	if got := d.of(stuck); len(got) != 0 {
		t.Fatalf("the stuck connection passed %v", got)
	}
	close(release)
	h.waitFor("the stuck message", func() bool { return len(d.of(stuck)) == 1 })
}

// A panic on a message closes its connection, and session still learns that
// the connection is gone.
func TestSendQueueSurvivesPanic(t *testing.T) {
	h := newTestHarness(t)
	d := h.withOrder()
	d.onSend = func(_, msgId int64) error {
		if msgId == 2 {
			panic("boom")
		}
		return nil
	}
	info := testKeyInfo(t, testPermKeyId, mtproto.AuthKeyTypePerm, 0)
	h.s.PutAuthKey(newCheckedAuthKeyUtil(info, testNow, 0))
	c := h.newConn(1, nil)
	for m := int64(1); m <= 2; m++ {
		h.sendFrame(c, orderFrame(info.AuthKey, 7, m, 16))
	}
	h.waitFor("close", func() bool { return c.closed })
	h.do(func() { h.s.OnClose(c, nil) })
	h.waitFor("the end of the connection", func() bool { return len(d.of(7)) == 2 })
	if got := d.of(7); got[0] != 1 || got[1] != 0 {
		t.Fatalf("session got %v", got)
	}
}

// A connection whose messages session does not take is closed before it
// fills the memory.
func TestSendQueueLimits(t *testing.T) {
	h := newTestHarness(t)
	d := h.withOrder()
	release := make(chan struct{})
	d.onSend = func(int64, int64) error { <-release; return nil }
	info := testKeyInfo(t, testPermKeyId, mtproto.AuthKeyTypePerm, 0)
	h.s.PutAuthKey(newCheckedAuthKeyUtil(info, testNow, 0))
	c := h.newConn(1, nil)
	const size = 1 << 20
	accepted := 0
	for m := int64(1); m <= 2*maxQueuedSendBytes/size; m++ {
		if h.sendFrame(c, orderFrame(info.AuthKey, 7, m, size)) != gnet.None {
			break
		}
		accepted++
	}
	if most := maxQueuedSendBytes/size + 1; accepted > most || accepted < most-2 {
		t.Fatalf("%d messages of 1 MB accepted, want about %d", accepted, most)
	}
	h.do(func() { h.s.OnClose(c, nil) })
	close(release)
	h.waitFor("the end of the connection", func() bool { return len(d.of(7)) == accepted+1 })
	if err := wantOrder(d.of(7), accepted); err != nil {
		t.Fatal(err)
	}
	h.do(func() {})

	q := new(sendQueue)
	for range maxQueuedSends {
		if _, err := q.push(queuedSend{}, false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := q.push(queuedSend{}, false); !errors.Is(err, errSendQueueFull) {
		t.Fatalf("a queue of %d takes one more: %v", maxQueuedSends, err)
	}
	if _, err := q.push(queuedSend{}, true); err != nil {
		t.Fatalf("the end of the connection: %v", err)
	}
}
