package sess

import (
	"context"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	bffclient "github.com/teamgram/teamgram-server/app/bff/bff/client"
	"github.com/teamgram/teamgram-server/app/interface/session/internal/dao"
	"github.com/teamgram/teamgram-server/app/service/authsession/authsession"

	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

const afterSalt = int64(0x5a17)

// fakeBff serves messages.sendMessage and upload.getFile over gRPC and keeps
// the texts and the offsets it was asked for, in order.
type fakeBff struct {
	mtproto.UnimplementedRPCMessagesServer
	mtproto.UnimplementedRPCFilesServer

	mu    sync.Mutex
	calls []string
	// onCall, when set, runs before a call is answered; its error is the answer.
	onCall func(name string) error
}

func (f *fakeBff) call(name string) error {
	f.mu.Lock()
	f.calls = append(f.calls, name)
	onCall := f.onCall
	f.mu.Unlock()
	if onCall != nil {
		return onCall(name)
	}
	return nil
}

func (f *fakeBff) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *fakeBff) MessagesSendMessage(_ context.Context, in *mtproto.TLMessagesSendMessage) (*mtproto.Updates, error) {
	if err := f.call(in.GetMessage()); err != nil {
		return nil, err
	}
	return mtproto.MakeTLUpdatesTooLong(nil).To_Updates(), nil
}

func (f *fakeBff) UploadGetFile(_ context.Context, in *mtproto.TLUploadGetFile) (*mtproto.Upload_File, error) {
	if err := f.call(fmt.Sprintf("file %d", in.GetLimit())); err != nil {
		return nil, err
	}
	return mtproto.MakeTLUploadFile(&mtproto.Upload_File{Type: mtproto.MakeTLStorageFileUnknown(nil).To_Storage_FileType()}).To_Upload_File(), nil
}

type testRpcClient struct{ conn *grpc.ClientConn }

func (c testRpcClient) Conn() *grpc.ClientConn { return c.conn }

var _ zrpc.Client = testRpcClient{}

// afterHarness is a session of a logged-in key with bff behind it.
type afterHarness struct {
	t      *testing.T
	bff    *fakeBff
	w      *MainAuthWrapper
	sess   *session
	lastId int64
	seq    int32
}

func newAfterHarness(t *testing.T) *afterHarness {
	t.Helper()
	h := &afterHarness{t: t, bff: &fakeBff{}, lastId: time.Now().Unix() << 32}

	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	mtproto.RegisterRPCMessagesServer(srv, h.bff)
	mtproto.RegisterRPCFilesServer(srv, h.bff)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient("passthrough:///bff",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	cli := testRpcClient{conn}
	manager := NewMainAuthWrapperManager(&dao.Dao{
		AuthsessionClient: &fakeAuthsessionClient{},
		UserClient:        &fakeUserClient{},
		BFFProxyClient: &bffclient.BFFProxyClient{BFFClients: map[string]zrpc.Client{
			"TLMessagesSendMessage": cli,
			"TLUploadGetFile":       cli,
		}},
	})
	client := authsession.MakeTLClientSession(&authsession.ClientSession{AuthKeyId: testVictimPerm, Layer: 233}).To_ClientSession()
	h.w = newMainAuthWrapper(testVictimPerm, testHumanUser, mtproto.AuthStateNormal, client, 0, manager)
	now := int32(time.Now().Unix())
	h.w.mainAuth.cacheSalt = mtproto.MakeTLFutureSalt(&mtproto.FutureSalt{ValidSince: now - 60, ValidUntil: now + 3600, Salt: afterSalt})
	h.sess = newSession(testSessionId, h.w.mainAuth)
	h.w.mainAuth.sessions[testSessionId] = h.sess
	return h
}

// start runs the loops of the wrapper; the returned function stops them, and
// only then may the test look into the session.
func (h *afterHarness) start() (stop func()) {
	h.w.Start()
	var once sync.Once
	stop = func() {
		once.Do(func() {
			h.w.Stop()
			h.w.finish.Wait()
		})
	}
	h.t.Cleanup(stop)
	return stop
}

type testMsg struct {
	id   int64
	seq  int32
	body []byte
}

func (h *afterHarness) msg(o mtproto.TLObject) testMsg {
	h.lastId += 4
	h.seq += 2
	return testMsg{id: h.lastId, seq: h.seq - 1, body: encodeTL(h.t, o)}
}

func sendText(text string) mtproto.TLObject {
	return &mtproto.TLMessagesSendMessage{
		Constructor: mtproto.TLConstructor_CRC32_messages_sendMessage_fef48f62,
		Peer:        mtproto.MakeTLInputPeerSelf(nil).To_InputPeer(),
		Message:     text,
		RandomId:    1,
	}
}

func getFile(limit int32) mtproto.TLObject {
	return &mtproto.TLUploadGetFile{
		Constructor: mtproto.TLConstructor_CRC32_upload_getFile_be5335be,
		Location:    mtproto.MakeTLInputTakeoutFileLocation(nil).To_InputFileLocation(),
		Limit:       limit,
	}
}

func after(t *testing.T, id int64, o mtproto.TLObject) mtproto.TLObject {
	return &mtproto.TLInvokeAfterMsg{Constructor: mtproto.CRC32_invokeAfterMsg, MsgId: id, Query: encodeTL(t, o)}
}

func afterAll(t *testing.T, ids []int64, o mtproto.TLObject) mtproto.TLObject {
	return &mtproto.TLInvokeAfterMsgs{Constructor: mtproto.CRC32_invokeAfterMsgs, MsgIds: ids, Query: encodeTL(t, o)}
}

func (m testMsg) encode() []byte {
	x := mtproto.NewEncodeBuf(16 + len(m.body))
	x.Long(m.id)
	x.Int(m.seq)
	x.Int(int32(len(m.body)))
	x.Bytes(m.body)
	return slices.Clone(x.GetBuf())
}

// container packs msgs as a client does: its msg_id is above theirs.
func (h *afterHarness) container(msgs ...testMsg) testMsg {
	x := mtproto.NewEncodeBuf(256)
	x.Int(int32(mtproto.CRC32_msg_container))
	x.Int(int32(len(msgs)))
	for _, m := range msgs {
		x.Bytes(m.encode())
	}
	h.lastId += 4
	return testMsg{id: h.lastId, seq: h.seq, body: slices.Clone(x.GetBuf())}
}

// arrive hands m to the wrapper as the gateway does.
func (h *afterHarness) arrive(m testMsg) {
	h.t.Helper()
	if err := h.w.SessionDataArrived(context.Background(), mtproto.AuthKeyTypePerm, testVictimPerm, testGatewayId, testClientIp, testSessionId, afterSalt, m.encode()); err != nil {
		h.t.Fatal(err)
	}
}

// take handles m at once, for a wrapper that is not started.
func (h *afterHarness) take(m testMsg) {
	h.t.Helper()
	h.w.onSessionData(context.Background(), &sessionData{
		authType: mtproto.AuthKeyTypePerm, authId: testVictimPerm, gatewayId: testGatewayId, clientIp: testClientIp,
		sessionId: testSessionId, salt: afterSalt, buf: m.encode(),
	})
}

func (h *afterHarness) waitCalls(n int) []string {
	h.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if calls := h.bff.seen(); len(calls) >= n {
			return calls
		}
		time.Sleep(time.Millisecond)
	}
	h.t.Fatalf("bff was called for %q, want %d calls", h.bff.seen(), n)
	return nil
}

// wantError checks the answer queued for m: want is "" for none yet.
func (h *afterHarness) wantError(m testMsg, want string) {
	h.t.Helper()
	got := ""
	if e := rpcErrorInOutQueue(h.t, h.sess, m.id); e != nil {
		got = fmt.Sprintf("%d %s", e.Code(), e.Message())
	}
	if got != want {
		h.t.Fatalf("msg %d is answered %q, want %q", m.id-h.lastId, got, want)
	}
}

// queued are the texts handed to the queue of the services by a wrapper that
// is not started.
func (h *afterHarness) queued() (texts []string) {
	for h.w.rpcQueue.Len() > 0 {
		for _, r := range h.w.rpcQueue.Pop().([]*rpcApiMessage) {
			texts = append(texts, r.reqMsg.(*mtproto.TLMessagesSendMessage).GetMessage())
		}
	}
	return texts
}

func (h *afterHarness) wantQueued(want ...string) {
	h.t.Helper()
	if got := h.queued(); !slices.Equal(got, want) {
		h.t.Fatalf("handed over %q, want %q", got, want)
	}
}

// answer finishes the request m with result.
func (h *afterHarness) answer(m testMsg, result mtproto.TLObject) {
	defer h.w.flushRpcRequests()
	h.sess.onRpcResult(context.Background(), &rpcApiMessage{
		ctx: context.Background(), sessList: h.w.mainAuth, sessionId: testSessionId, reqMsgId: m.id,
		reqMsg: sendText(""), rpcResult: &mtproto.TLRpcResult{ReqMsgId: m.id, Result: result},
	})
}

func sent() mtproto.TLObject { return mtproto.MakeTLUpdatesTooLong(nil).To_Updates() }

func refused() mtproto.TLObject { return mtproto.NewRpcError(mtproto.ErrPeerIdInvalid) }

const (
	waitFailed  = "500 MSG_WAIT_FAILED"
	waitTimeout = "400 MSG_WAIT_TIMEOUT"
)

// A chain of messages that arrives in any order, on any connection of the
// session, is handled in the order of the chain.
func TestInvokeAfterMsgKeepsOrder(t *testing.T) {
	h := newAfterHarness(t)
	h.start()
	const n = 60
	var (
		msgs []testMsg
		want []string
	)
	for i := range n {
		text := fmt.Sprintf("text %02d", i)
		want = append(want, text)
		if i == 0 {
			msgs = append(msgs, h.msg(sendText(text)))
		} else {
			msgs = append(msgs, h.msg(after(t, msgs[i-1].id, sendText(text))))
		}
	}
	for i := 0; i+1 < n; i += 2 { // 1 0 3 2 5 4 ...
		h.arrive(msgs[i+1])
		h.arrive(msgs[i])
	}
	if got := h.waitCalls(n); !slices.Equal(got, want) {
		t.Fatalf("handled in the order %q", got)
	}
}

// The request waits until the one it names is answered; the others of the
// session, and what they carry, do not wait for either.
func TestInvokeAfterMsgHoldsOnlyItself(t *testing.T) {
	h := newAfterHarness(t)
	release := make(chan struct{})
	h.bff.onCall = func(name string) error {
		if strings.HasPrefix(name, "file") {
			<-release
		}
		return nil
	}
	h.start()

	file := h.msg(getFile(4096))
	h.arrive(h.container(file, h.msg(after(t, file.id, sendText("after the file"))), h.msg(sendText("free 1"))))
	h.arrive(h.msg(getFile(8192)))
	h.arrive(h.msg(sendText("free 2")))
	h.waitCalls(3)
	time.Sleep(50 * time.Millisecond)
	calls := h.bff.seen()
	slices.Sort(calls)
	if want := []string{"file 4096", "free 1", "free 2"}; !slices.Equal(calls, want) {
		t.Fatalf("while the file is read: %q, want %q", calls, want)
	}
	close(release)
	if calls = h.waitCalls(5); !slices.Contains(calls, "after the file") {
		t.Fatalf("after the file: %q", calls)
	}
}

// A refused request refuses the whole chain behind it, whether the next came
// before or after the answer; what does not depend on it goes on.
func TestInvokeAfterMsgFailure(t *testing.T) {
	h := newAfterHarness(t)
	h.bff.onCall = func(name string) error {
		if name == "bad" {
			return status.Error(mtproto.ErrBadRequest, "PEER_ID_INVALID")
		}
		return nil
	}
	stop := h.start()
	bad := h.msg(sendText("bad"))
	second := h.msg(after(t, bad.id, sendText("second")))
	third := h.msg(after(t, second.id, sendText("third")))
	h.arrive(h.container(bad, second, third))
	h.arrive(h.msg(sendText("free")))
	h.waitCalls(2)
	late := h.msg(after(t, third.id, sendText("late")))
	h.arrive(late)
	h.arrive(h.msg(sendText("free 2")))
	if got, want := h.waitCalls(3), []string{"bad", "free", "free 2"}; !slices.Equal(got, want) {
		t.Fatalf("handled %q, want %q", got, want)
	}
	stop()
	h.wantError(bad, "400 PEER_ID_INVALID")
	h.wantError(second, waitFailed)
	h.wantError(third, waitFailed)
	h.wantError(late, waitFailed)
}

func TestInvokeAfterMsgs(t *testing.T) {
	h := newAfterHarness(t)
	a, b := h.msg(sendText("a")), h.msg(sendText("b"))
	c := h.msg(afterAll(t, []int64{a.id, b.id, a.id}, sendText("c")))
	d := h.msg(afterAll(t, []int64{b.id, a.id}, sendText("d")))
	none := h.msg(afterAll(t, nil, sendText("none")))
	for _, m := range []testMsg{a, b, c, none} {
		h.take(m)
	}
	h.wantQueued("a", "b", "none")
	h.answer(a, sent())
	h.wantQueued()
	h.answer(b, sent())
	h.wantQueued("c")
	h.take(d) // both have succeeded already
	h.wantQueued("d")

	// One of two fails: refused at once, whatever becomes of the other.
	e, f := h.msg(sendText("e")), h.msg(sendText("f"))
	g := h.msg(afterAll(t, []int64{e.id, f.id}, sendText("g")))
	for _, m := range []testMsg{e, f, g} {
		h.take(m)
	}
	h.wantQueued("e", "f")
	h.answer(f, refused())
	h.wantError(g, waitFailed)
	h.answer(e, sent())
	h.wantQueued()
	h.sess.expireAfter(time.Now())
	if n := len(h.sess.after.requests) + len(h.sess.after.byMsgId) + h.sess.after.count + h.sess.after.bytes; n != 0 {
		t.Fatalf("the queue keeps %+v", h.sess.after)
	}
}

// A message that never comes, one that is no request, a chain in a circle:
// the wait ends, and those behind it are refused with it.
func TestInvokeAfterMsgNeverComes(t *testing.T) {
	h := newAfterHarness(t)
	first := h.msg(sendText("first"))
	box := h.container(first)
	h.take(box)
	h.wantQueued("first")

	lost := h.msg(sendText("lost"))
	orphan := h.msg(after(t, lost.id, sendText("orphan")))
	child := h.msg(after(t, orphan.id, sendText("child")))
	afterBox := h.msg(after(t, box.id, sendText("after the container")))
	self := h.msg(sendText(""))
	self.body = encodeTL(t, after(t, self.id, sendText("self")))
	waiting := h.msg(after(t, first.id, sendText("waiting")))
	for _, m := range []testMsg{orphan, child, afterBox, self, waiting} {
		h.take(m)
		h.take(m) // sent again meanwhile
	}
	h.wantQueued()

	now := time.Now()
	h.sess.expireAfter(now)
	h.wantError(orphan, "")

	h.sess.expireAfter(now.Add(2 * invokeAfterUnseenWait))
	h.wantError(orphan, waitFailed)
	h.wantError(child, waitFailed)
	h.wantError(afterBox, waitFailed)
	h.wantError(self, "")
	h.wantError(waiting, "")

	h.sess.expireAfter(now.Add(2 * invokeAfterWait))
	h.wantError(self, waitTimeout)
	h.wantError(waiting, waitTimeout)
	h.answer(first, sent()) // too late for those refused
	h.wantQueued()
	if n := len(h.sess.after.requests) + h.sess.after.count + h.sess.after.bytes; n != 0 {
		t.Fatalf("the queue keeps %+v", h.sess.after)
	}
	// The lost message comes after all: it is handled, alone.
	h.take(lost)
	h.wantQueued("lost")
}

// A message that came late, within the wait, is waited for further.
func TestInvokeAfterMsgComesLate(t *testing.T) {
	h := newAfterHarness(t)
	h.take(h.msg(sendText("first")))
	late := h.msg(sendText("late"))
	next := h.msg(after(t, late.id, sendText("next")))
	h.take(next)
	h.take(late)
	h.wantQueued("first", "late")
	h.sess.expireAfter(time.Now().Add(2 * invokeAfterUnseenWait))
	h.wantError(next, "")
	h.answer(late, sent())
	h.wantQueued("next")
}

// A ping is answered as it comes, before or after the request that names it;
// a message the session has forgotten is not waited for.
func TestInvokeAfterServiceAndForgottenMessages(t *testing.T) {
	h := newAfterHarness(t)
	ping := func() testMsg { return h.msg(&mtproto.TLPing{Constructor: mtproto.CRC32_ping, PingId: 1}) }
	p1, p2 := ping(), ping()
	m1 := h.msg(after(t, p1.id, sendText("after ping 1")))
	m2 := h.msg(after(t, p2.id, sendText("after ping 2")))
	for _, m := range []testMsg{p1, m1, m2} {
		h.take(m)
	}
	h.wantQueued("after ping 1")
	h.take(p2)
	h.wantQueued("after ping 2")

	h.sess.inQueue.minMsgId = p1.id - 400
	old := h.msg(after(t, p1.id-404, sendText("old")))
	h.take(old)
	h.wantError(old, waitFailed)
	h.wantQueued()
}

// What one session keeps waiting is bounded.
func TestInvokeAfterLimits(t *testing.T) {
	h := newAfterHarness(t)
	h.w.rpcLimiter = nil // the requests of the test are over it
	first := h.msg(sendText("first"))
	h.take(first)
	h.wantQueued("first")
	for range maxInvokeAfterWaiting {
		h.sess.processAfter(context.Background(), testClientIp, newInboxMsg(h.msg(sendText("")).id), []int64{first.id}, sendText("x"), invokeChain{}, 10)
	}
	over := h.msg(after(t, first.id, sendText("one too many")))
	h.take(over)
	h.wantError(over, waitTimeout)

	h.answer(first, sent())
	if got := len(h.queued()); got != maxInvokeAfterWaiting {
		t.Fatalf("%d requests went on, want %d", got, maxInvokeAfterWaiting)
	}
	second := h.msg(sendText("second"))
	h.take(second)
	h.wantQueued("second")
	big := h.msg(after(t, second.id, sendText(strings.Repeat("x", maxInvokeAfterBytes))))
	h.take(big)
	h.wantError(big, waitTimeout)
}

// A failure ends the longest chain there may be, and every request of it is
// answered: the answers wait in the outgoing queue, which drops the oldest.
func TestInvokeAfterLongChainFails(t *testing.T) {
	h := newAfterHarness(t)
	h.w.rpcLimiter = nil // the requests of the test are over it
	first := h.msg(sendText("first"))
	h.take(first)
	chain := []testMsg{first}
	for range maxInvokeAfterWaiting {
		m := h.msg(after(t, chain[len(chain)-1].id, sendText("next")))
		h.take(m)
		chain = append(chain, m)
	}
	h.answer(first, refused())
	h.wantError(first, "400 PEER_ID_INVALID")
	for _, m := range chain[1:] {
		h.wantError(m, waitFailed)
	}
}

func TestEncodedOutcome(t *testing.T) {
	for _, tc := range []struct {
		result mtproto.TLObject
		want   requestOutcome
	}{{sent(), outcomeSucceeded}, {refused(), outcomeFailed}} {
		if got := encodedOutcome(encodeTL(t, &mtproto.TLRpcResult{ReqMsgId: 1, Result: tc.result})); got != tc.want {
			t.Errorf("%T: outcome %d, want %d", tc.result, got, tc.want)
		}
	}
	if got := encodedOutcome(nil); got != outcomeSucceeded {
		t.Errorf("an empty answer: outcome %d", got)
	}
}
