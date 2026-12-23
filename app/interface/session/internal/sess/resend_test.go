package sess

import (
	"testing"

	"github.com/teamgram/proto/mtproto"
)

// TestResendAnswer: msg_resend_req names an answer of the server, by the
// answer_msg_id of its msg_detailed_info, and brings that answer again. The
// server looked for it among the messages of the client and said it knew
// nothing of it, so that a part of a file lost with its connection never
// came: a track stopped there and a picture stayed blurred.
func TestResendAnswer(t *testing.T) {
	for _, tc := range []struct {
		name  string
		acked bool
	}{
		{"kept", false},
		{"acknowledged", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, sess := newTestUnboundWrapper(t, &fakeAuthsessionClient{})
			req := testBindMsgId + 8
			answer := &mtproto.TLMessageRawData{MsgId: req + 101, Bytes: 5000, Body: make([]byte, 5000)}
			o := sess.outQueue.AddRpcResultMsg(req, answer)
			o.sent = 1 << 40 // sent, long before the next try
			if tc.acked {
				sess.outQueue.OnMsgsAck([]int64{answer.MsgId}, func(int64) {})
			}

			ask := &inboxMsg{msgId: req + 200}
			sess.onMsgResendReq(t.Context(), testGatewayId, ask, &mtproto.TLMsgResendReq{Data2: &mtproto.MsgResendReq{MsgIds: []int64{answer.MsgId}}})

			state := sess.outQueue.Lookup(ask.msgId)
			if tc.acked {
				if state == nil {
					t.Fatal("nothing said about an answer that is gone")
				}
				return
			}
			if state != nil {
				t.Fatal("msgs_state_info for an answer that is kept: the client takes it for the end")
			}
			if o.sent != 0 {
				t.Fatal("the answer is not sent again")
			}
		})
	}
}
