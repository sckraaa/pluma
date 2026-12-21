// Copyright 2026 The Pluma Authors
//  All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package sess

import (
	"context"
	"errors"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/interface/session/internal/dao"
	"github.com/teamgram/teamgram-server/app/service/authsession/authsession"
	"github.com/teamgram/teamgram-server/pkg/layercompat"
	"github.com/teamgram/teamgram-server/pkg/tlstrict"

	"github.com/zeromicro/go-zero/core/jsonx"
)

const capsTestLayer = 237

// paramsWith are initConnection params with tz_offset and the given numbers.
func paramsWith(numbers map[string]float64) *mtproto.JSONValue {
	number := func(v float64) *mtproto.JSONValue {
		return mtproto.MakeTLJsonNumber(&mtproto.JSONValue{Value_FLOAT64: v}).To_JSONValue()
	}
	fields := []*mtproto.JSONObjectValue{
		mtproto.MakeTLJsonObjectValue(&mtproto.JSONObjectValue{Key: "tz_offset", Value: number(10800)}).To_JSONObjectValue(),
	}
	for _, key := range []string{"pluma_cdn", layercompat.PlumaMusicParam} {
		if v, ok := numbers[key]; ok {
			fields = append(fields, mtproto.MakeTLJsonObjectValue(&mtproto.JSONObjectValue{Key: key, Value: number(v)}).To_JSONObjectValue())
		}
	}
	return mtproto.MakeTLJsonObject(&mtproto.JSONValue{Value_VECTORJSONOBJECTVALUE: fields}).To_JSONValue()
}

var (
	withMusic    = map[string]float64{layercompat.PlumaMusicParam: 1}
	withoutMusic = map[string]float64{}
)

// sendInitConnection has the session receive initConnection(help.getConfig)
// with the params, encoded and decoded as a client's message is.
func sendInitConnection(t *testing.T, sess *session, msgId int64, numbers map[string]float64) {
	t.Helper()
	query := mtproto.NewEncodeBuf(8)
	if err := (&mtproto.TLHelpGetConfig{Constructor: mtproto.CRC32_help_getConfig}).Encode(query, capsTestLayer); err != nil {
		t.Fatal(err)
	}
	x := mtproto.NewEncodeBuf(256)
	if err := (&mtproto.TLInitConnection{
		Constructor:    mtproto.CRC32_initConnection_c1cd5ea9,
		ApiId:          4,
		DeviceModel:    "Pixel 8",
		SystemVersion:  "SDK 35",
		AppVersion:     "13.4.0",
		SystemLangCode: "ru-RU",
		LangPack:       "android",
		LangCode:       "ru",
		Params:         paramsWith(numbers),
		Query:          query.GetBuf(),
	}).Encode(x, capsTestLayer); err != nil {
		t.Fatal(err)
	}
	processEncoded(t, sess, msgId, x.GetBuf())
}

// idOf is a constructor of the codec as the id a body carries.
func idOf(c mtproto.TLConstructor) uint32 { return uint32(c) }

func musicTrack() *mtproto.PlumaMusicTrack {
	return mtproto.MakeTLPlumaMusicTrack(&mtproto.PlumaMusicTrack{Id: 11, Title: "Song", Performer: "Band", Duration: 215}).To_PlumaMusicTrack()
}

// musicPush is what sync delivers when a contact sends a track while another
// starts listening: a new message with the track and Pluma's own update.
func musicPush() *mtproto.Updates {
	return mtproto.MakeTLUpdates(&mtproto.Updates{
		Updates: []*mtproto.Update{
			mtproto.MakeTLUpdateNewMessage(&mtproto.Update{Message_MESSAGE: musicMessage(), Pts_INT32: 10, PtsCount: 1}).To_Update(),
			mtproto.MakeTLUpdatePlumaUserListening(&mtproto.Update{
				Listening: mtproto.MakeTLPlumaUserListening(&mtproto.PlumaUserListening{UserId: 7, Track: musicTrack(), Expires: 1700000300}).To_PlumaUserListening(),
			}).To_Update(),
		},
		Users: []*mtproto.User{},
		Chats: []*mtproto.Chat{},
		Date:  1700000000,
	}).To_Updates()
}

func musicMessage() *mtproto.Message {
	return mtproto.MakeTLMessage(&mtproto.Message{
		Id:     7,
		PeerId: mtproto.MakePeerUser(1),
		Date:   1700000000,
		Media:  mtproto.MakeTLMessageMediaPlumaTrack(&mtproto.MessageMedia{Track: musicTrack()}).To_MessageMedia(),
	}).To_Message()
}

// musicAnswer is messages.getMessages answering with that message.
func musicAnswer() *mtproto.Messages_Messages {
	return mtproto.MakeTLMessagesMessages(&mtproto.Messages_Messages{
		Messages: []*mtproto.Message{musicMessage()},
		Chats:    []*mtproto.Chat{},
		Users:    []*mtproto.User{},
	}).To_Messages_Messages()
}

// queuedBody is the body queued for the session under the id, nil for none.
func queuedBody(sess *session, id int64) []byte {
	oMsg := sess.outQueue.Lookup(id)
	if oMsg == nil {
		return nil
	}
	return oMsg.msg.Body
}

// decodeQueued decodes a queued body with the server's codec, which knows
// every constructor, and unpacks a gzip_packed.
func decodeQueued(t *testing.T, body []byte) mtproto.TLObject {
	t.Helper()
	d := mtproto.NewDecodeBuf(body)
	obj := d.Object()
	if err := d.GetError(); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if packed, ok := obj.(*mtproto.TLGzipPacked); ok {
		return packed.Obj
	}
	return obj
}

// mediaAndUpdates are the media of the first message and the predicates of
// the updates in a queued push.
func mediaAndUpdates(t *testing.T, body []byte) (media string, updates []string) {
	t.Helper()
	u, ok := decodeQueued(t, body).(interface{ To_Updates() *mtproto.Updates })
	if !ok {
		t.Fatalf("the push is %T", decodeQueued(t, body))
	}
	for _, update := range u.To_Updates().GetUpdates() {
		updates = append(updates, update.GetPredicateName())
		if m := update.GetMessage_MESSAGE(); m != nil && media == "" {
			media = m.GetMedia().GetPredicateName()
		}
	}
	return media, updates
}

func answeredMedia(t *testing.T, body []byte) string {
	t.Helper()
	result, ok := decodeQueued(t, body).(*mtproto.TLRpcResult)
	if !ok {
		t.Fatalf("the answer is %T", decodeQueued(t, body))
	}
	answer := result.Result
	if packed, ok := answer.(*mtproto.TLGzipPacked); ok {
		answer = packed.Obj
	}
	m, ok := answer.(interface {
		To_Messages_Messages() *mtproto.Messages_Messages
	})
	if !ok {
		t.Fatalf("the result is %T", answer)
	}
	return m.To_Messages_Messages().GetMessages()[0].GetMedia().GetPredicateName()
}

// wantReadable: an official client of the layer reads the body to its end.
// wantOwn: it stops at the constructor of Pluma's own with the id.
func wantReadable(t *testing.T, name string, body []byte, method string) {
	t.Helper()
	s, err := tlstrict.Load(capsTestLayer)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CheckMessage(body, method); err != nil {
		t.Errorf("%s: a client of layer %d cannot read it: %v", name, capsTestLayer, err)
	}
}

func wantOwn(t *testing.T, name string, body []byte, method string, id mtproto.TLConstructor) {
	t.Helper()
	s, err := tlstrict.Load(capsTestLayer)
	if err != nil {
		t.Fatal(err)
	}
	var unknown *tlstrict.UnknownConstructorError
	if err := s.CheckMessage(body, method); !errors.As(err, &unknown) || unknown.ID != uint32(id) {
		t.Errorf("%s: want the constructor %08x in it, the schema of the layer says: %v", name, uint32(id), err)
	}
}

// newCapsWrapper is a key on capsTestLayer with the sessions asked for, none
// of which has sent anything yet.
func newCapsWrapper(t *testing.T, client *fakeAuthsessionClient, sessionIds ...int64) (*MainAuthWrapper, []*session) {
	t.Helper()
	manager := NewMainAuthWrapperManager(&dao.Dao{AuthsessionClient: client, UserClient: &fakeUserClient{}})
	w := newMainAuthWrapper(testVictimPerm, 0, mtproto.AuthStateUnauthorized, nil, 0, manager)
	w.resetAuth(mtproto.AuthKeyTypePerm, testVictimPerm)
	var sessions []*session
	for _, id := range sessionIds {
		s := newSession(id, w.mainAuth)
		w.mainAuth.sessions[id] = s
		sessions = append(sessions, s)
	}
	return w, sessions
}

// Two processes of one app share a key, each with a session of its own
// (the app and its share extension). Only the one that declared pluma_music
// in its own initConnection receives constructors of Pluma's own; the other,
// which sent initConnection without it, gets what an official client reads:
// the media as messageMediaUnsupported and no update of Pluma's own, in
// pushes and in answers, whichever of the two spoke last.
func TestSessionWithoutCapabilityGetsNoOwnConstructor(t *testing.T) {
	ctx := context.Background()
	for _, order := range []string{"the app first", "the extension first"} {
		t.Run(order, func(t *testing.T) {
			w, sessions := newCapsWrapper(t, &fakeAuthsessionClient{}, testSessionId, testSessionId+1)
			app, extension := sessions[0], sessions[1]
			w.onUpdateLayer(ctx, capsTestLayer)
			if order == "the app first" {
				sendInitConnection(t, app, testBindMsgId+100, withMusic)
				sendInitConnection(t, extension, testBindMsgId+104, withoutMusic)
			} else {
				sendInitConnection(t, extension, testBindMsgId+104, withoutMusic)
				sendInitConnection(t, app, testBindMsgId+100, withMusic)
			}
			if got := app.clientCaps(); got != (layercompat.Caps{Music: 1}) {
				t.Fatalf("the app's session has %+v", got)
			}
			if got := extension.clientCaps(); got != layercompat.NoCaps {
				t.Fatalf("the extension's session has %+v", got)
			}

			push := musicPush()
			const pushId = 77
			app.sendPushToQueue(ctx, testGatewayId, pushId, push)
			extension.sendPushToQueue(ctx, testGatewayId, pushId, push)

			body := queuedBody(app, pushId)
			if body == nil {
				t.Fatal("nothing pushed to the app")
			}
			media, updates := mediaAndUpdates(t, body)
			if media != mtproto.Predicate_messageMediaPlumaTrack || len(updates) != 2 || updates[1] != mtproto.Predicate_updatePlumaUserListening {
				t.Errorf("the app got media %s and updates %v", media, updates)
			}
			wantOwn(t, "the app's push", body, "", mtproto.CRC32_messageMediaPlumaTrack)

			body = queuedBody(extension, pushId)
			if body == nil {
				t.Fatal("nothing pushed to the extension")
			}
			media, updates = mediaAndUpdates(t, body)
			if media != mtproto.Predicate_messageMediaUnsupported || len(updates) != 1 || updates[0] != mtproto.Predicate_updateNewMessage {
				t.Errorf("the extension got media %s and updates %v", media, updates)
			}
			wantReadable(t, "the extension's push", body, "")

			if len(push.GetUpdates()) != 2 || push.GetUpdates()[0].GetMessage_MESSAGE().GetMedia().GetPredicateName() != mtproto.Predicate_messageMediaPlumaTrack {
				t.Error("the push shared by the sessions was changed")
			}

			const reqMsgId = testBindMsgId + 200
			app.sendRpcResultToQueue(ctx, testGatewayId, reqMsgId, musicAnswer())
			extension.sendRpcResultToQueue(ctx, testGatewayId, reqMsgId, musicAnswer())
			body = queuedBody(app, reqMsgId)
			if got := answeredMedia(t, body); got != mtproto.Predicate_messageMediaPlumaTrack {
				t.Errorf("the app was answered with media %s", got)
			}
			wantOwn(t, "the app's answer", body, "messages.getMessages", mtproto.CRC32_messageMediaPlumaTrack)
			body = queuedBody(extension, reqMsgId)
			if got := answeredMedia(t, body); got != mtproto.Predicate_messageMediaUnsupported {
				t.Errorf("the extension was answered with media %s", got)
			}
			wantReadable(t, "the extension's answer", body, "messages.getMessages")

			// A push that is nothing but Pluma's own is not sent to the
			// session that cannot read it, not even as an empty list.
			listening := mtproto.MakeUpdatesByUpdates(musicPush().GetUpdates()[1])
			app.sendPushToQueue(ctx, testGatewayId, pushId+1, listening)
			extension.sendPushToQueue(ctx, testGatewayId, pushId+1, listening)
			if queuedBody(app, pushId+1) == nil {
				t.Error("the update of Pluma's own was not pushed to the app")
			}
			if body := queuedBody(extension, pushId+1); body != nil {
				t.Errorf("the extension was pushed %x", body)
			}

			// An answer that is one of Pluma's own objects has no form for
			// the extension: its request gets an error, never the object.
			home := mtproto.MakeTLPlumaMusicHomeNotModified(nil).To_PlumaMusic_Home()
			extension.sendRpcResultToQueue(ctx, testGatewayId, reqMsgId+4, home)
			if rpcErr := rpcErrorInOutQueue(t, extension, reqMsgId+4); rpcErr == nil || rpcErr.Code() != 400 || rpcErr.Message() != "ERR_ENTERPRISE_IS_BLOCKED" {
				t.Errorf("the extension was answered %v", rpcErr)
			}
			wantReadable(t, "the extension's error", queuedBody(extension, reqMsgId+4), "")
			app.sendRpcResultToQueue(ctx, testGatewayId, reqMsgId+4, home)
			if rpcErr := rpcErrorInOutQueue(t, app, reqMsgId+4); rpcErr != nil {
				t.Errorf("the app was answered %v", rpcErr)
			}
			wantOwn(t, "the app's own answer", queuedBody(app, reqMsgId+4), "", mtproto.CRC32_plumaMusic_homeNotModified)
		})
	}
}

// A session that has sent no initConnection of its own goes by its key:
// nothing before any session of the key declared the capability, what the key
// declared last after that. Android sends initConnection once per version of
// the app, so most of its sessions are served this way.
func TestSessionWithoutInitConnectionGoesByItsKey(t *testing.T) {
	ctx := context.Background()
	w, sessions := newCapsWrapper(t, &fakeAuthsessionClient{}, testSessionId, testSessionId+1, testSessionId+2)
	first, silent, other := sessions[0], sessions[1], sessions[2]
	w.onUpdateLayer(ctx, capsTestLayer)

	const pushId = 80
	silent.sendPushToQueue(ctx, testGatewayId, pushId, musicPush())
	media, updates := mediaAndUpdates(t, queuedBody(silent, pushId))
	if media != mtproto.Predicate_messageMediaUnsupported || len(updates) != 1 {
		t.Errorf("before any initConnection: media %s, updates %v", media, updates)
	}
	wantReadable(t, "before any initConnection", queuedBody(silent, pushId), "")

	sendInitConnection(t, first, testBindMsgId+100, withMusic)
	silent.sendPushToQueue(ctx, testGatewayId, pushId+1, musicPush())
	media, updates = mediaAndUpdates(t, queuedBody(silent, pushId+1))
	if media != mtproto.Predicate_messageMediaPlumaTrack || len(updates) != 2 {
		t.Errorf("after the key declared pluma_music: media %s, updates %v", media, updates)
	}

	sendInitConnection(t, other, testBindMsgId+104, withoutMusic)
	if got := silent.clientCaps(); got != layercompat.NoCaps {
		t.Errorf("after the key's last initConnection had no pluma_music: %+v", got)
	}
	if got := first.clientCaps(); got != (layercompat.Caps{Music: 1}) {
		t.Errorf("the session that declared pluma_music itself has %+v", got)
	}
	silent.sendPushToQueue(ctx, testGatewayId, pushId+2, musicPush())
	wantReadable(t, "after the key's last initConnection had no pluma_music", queuedBody(silent, pushId+2), "")
}

// After a restart the key's params come from the storage: a session that has
// not sent initConnection yet is served by them.
func TestStoredCapabilityServesTheKey(t *testing.T) {
	ctx := context.Background()
	stored, err := jsonx.MarshalToString(paramsWith(withMusic))
	if err != nil {
		t.Fatal(err)
	}
	w, sessions := newCapsWrapper(t, &fakeAuthsessionClient{}, testSessionId)
	w.applyAuthStateData(ctx, &authsession.AuthKeyStateData{
		AuthKeyId: testVictimPerm,
		KeyState:  mtproto.AuthStateUnauthorized,
		Client: authsession.MakeTLClientSession(&authsession.ClientSession{
			AuthKeyId: testVictimPerm,
			Layer:     capsTestLayer,
			Params:    stored,
		}).To_ClientSession(),
	})
	if got := sessions[0].clientCaps(); got != (layercompat.Caps{Music: 1}) {
		t.Fatalf("the stored params %s give %+v", stored, got)
	}
	const pushId = 90
	sessions[0].sendPushToQueue(ctx, testGatewayId, pushId, musicPush())
	media, updates := mediaAndUpdates(t, queuedBody(sessions[0], pushId))
	if media != mtproto.Predicate_messageMediaPlumaTrack || len(updates) != 2 {
		t.Errorf("media %s, updates %v", media, updates)
	}
}

// A session whose key has no client at all (layer 0: neither invokeWithLayer
// nor initConnection yet, nothing stored) gets no constructor of Pluma's own:
// the capability is asked before the layer, and nothing is queued that an
// official client could not read.
func TestSessionWithLayerZeroGetsNoOwnConstructor(t *testing.T) {
	ctx := context.Background()
	w, sessions := newCapsWrapper(t, &fakeAuthsessionClient{}, testSessionId)
	sess := sessions[0]
	if w.Layer() != 0 || w.getClient() != nil {
		t.Fatalf("layer %d, client %v", w.Layer(), w.getClient())
	}
	if got := sess.clientCaps(); got != layercompat.NoCaps {
		t.Fatalf("no client, capabilities %+v", got)
	}

	const pushId = 95
	sess.sendPushToQueue(ctx, testGatewayId, pushId, musicPush())
	sess.sendPushToQueue(ctx, testGatewayId, pushId+1, mtproto.MakeUpdatesByUpdates(musicPush().GetUpdates()[1]))
	const reqMsgId = testBindMsgId + 300
	sess.sendRpcResultToQueue(ctx, testGatewayId, reqMsgId, musicAnswer())
	sess.sendRpcResultToQueue(ctx, testGatewayId, reqMsgId+4, mtproto.MakeTLPlumaMusicHomeNotModified(nil).To_PlumaMusic_Home())

	own := map[uint32]bool{
		idOf(mtproto.CRC32_messageMediaPlumaTrack):     true,
		idOf(mtproto.CRC32_updatePlumaUserListening):   true,
		idOf(mtproto.CRC32_plumaUserListening):         true,
		idOf(mtproto.CRC32_plumaMusicTrack):            true,
		idOf(mtproto.CRC32_plumaMusic_homeNotModified): true,
	}
	queued := 0
	for e := sess.outQueue.oMsgs.Front(); e != nil; e = e.Next() {
		queued++
		body := e.Value.(*outboxMsg).msg.Body
		for i := 0; i+4 <= len(body); i += 4 {
			if id := uint32(body[i]) | uint32(body[i+1])<<8 | uint32(body[i+2])<<16 | uint32(body[i+3])<<24; own[id] {
				t.Errorf("message %d: the constructor %08x of Pluma's own at %d", e.Value.(*outboxMsg).msgId, id, i)
			}
		}
	}
	// The two requests are answered with an error; the pushes have no form
	// for layer 0 and are not queued.
	if queued != 2 {
		t.Errorf("%d messages queued, want the 2 answers", queued)
	}
	// The messages have no constructor for layer 0, which is the server's
	// to answer for; the answer of Pluma's own is refused as it is on every
	// layer.
	for id, code := range map[int64]int{reqMsgId: 500, reqMsgId + 4: 400} {
		if rpcErr := rpcErrorInOutQueue(t, sess, id); rpcErr == nil || rpcErr.Code() != code {
			t.Errorf("request %d answered %v, want %d", id, rpcErr, code)
		}
	}
}

// A key that repeats initConnection with pluma_music added, raised or dropped
// has its params stored again: a session without an initConnection of its own
// is served by them after a restart, and bff reads them (ADR 0077 §6). Other
// params changing alone are not stored.
func TestInitConnectionStoresPlumaMusicChange(t *testing.T) {
	const authKeyID = int64(0x1a2b_0000_0000_0007)
	client := &fakeAuthsessionClient{}
	manager := NewMainAuthWrapperManager(&dao.Dao{AuthsessionClient: client})
	w := newMainAuthWrapper(authKeyID, 0, mtproto.AuthStateNew, nil, 0, manager)
	initConn := func(params *mtproto.JSONValue) {
		w.onUpdateInitConnection(context.Background(), testClientIp, &mtproto.TLInitConnection{
			ApiId:          4,
			DeviceModel:    "Pixel 8",
			SystemVersion:  "SDK 35",
			AppVersion:     "13.4.0",
			SystemLangCode: "ru-RU",
			LangPack:       "android",
			LangCode:       "ru",
			Params:         params,
		})
	}
	stored := func() layercompat.Caps { return layercompat.CapsFromParams(client.setInitConnectionIn.Params) }

	initConn(paramsWith(map[string]float64{"pluma_cdn": 1}))
	if client.setInitConnectionCalls != 1 {
		t.Fatalf("first initConnection: %d stores", client.setInitConnectionCalls)
	}
	if got := w.keyCaps(); got != layercompat.NoCaps {
		t.Fatalf("no pluma_music, the key has %+v", got)
	}

	initConn(paramsWith(map[string]float64{"pluma_cdn": 1, layercompat.PlumaMusicParam: 1}))
	if client.setInitConnectionCalls != 2 || stored() != (layercompat.Caps{Music: 1}) {
		t.Fatalf("pluma_music added: %d stores, stored %+v", client.setInitConnectionCalls, stored())
	}
	if got := w.keyCaps(); got != (layercompat.Caps{Music: 1}) {
		t.Fatalf("pluma_music added, the key has %+v", got)
	}

	initConn(paramsWith(map[string]float64{"pluma_cdn": 1, layercompat.PlumaMusicParam: 1}))
	if client.setInitConnectionCalls != 2 {
		t.Fatalf("the same params: %d stores, want 2", client.setInitConnectionCalls)
	}

	initConn(paramsWith(map[string]float64{"pluma_cdn": 1, layercompat.PlumaMusicParam: 2}))
	if client.setInitConnectionCalls != 3 || stored() != (layercompat.Caps{Music: 2}) {
		t.Fatalf("pluma_music raised: %d stores, stored %+v", client.setInitConnectionCalls, stored())
	}

	initConn(paramsWith(map[string]float64{"pluma_cdn": 1}))
	if client.setInitConnectionCalls != 4 || stored() != layercompat.NoCaps {
		t.Fatalf("pluma_music dropped: %d stores, stored %+v", client.setInitConnectionCalls, stored())
	}
	if got := w.keyCaps(); got != layercompat.NoCaps {
		t.Fatalf("pluma_music dropped, the key has %+v", got)
	}

	// A write that failed is made again by the next initConnection, the
	// same one included.
	client.setInitConnectionErr = errors.New("authsession is away")
	initConn(paramsWith(map[string]float64{"pluma_cdn": 1, layercompat.PlumaMusicParam: 1}))
	if client.setInitConnectionCalls != 5 || stored() != layercompat.NoCaps {
		t.Fatalf("a failed write: %d stores, stored %+v", client.setInitConnectionCalls, stored())
	}
	client.setInitConnectionErr = nil
	initConn(paramsWith(map[string]float64{"pluma_cdn": 1, layercompat.PlumaMusicParam: 1}))
	if client.setInitConnectionCalls != 6 || stored() != (layercompat.Caps{Music: 1}) {
		t.Fatalf("after a failed write: %d stores, stored %+v", client.setInitConnectionCalls, stored())
	}
	initConn(paramsWith(map[string]float64{"pluma_cdn": 1, layercompat.PlumaMusicParam: 1}))
	if client.setInitConnectionCalls != 6 {
		t.Fatalf("the same params after a write that passed: %d stores, want 6", client.setInitConnectionCalls)
	}
}

// The stored client a refresh of the key's state brings is older than the one
// whose write failed: it does not take its place, so the key keeps the
// capability its last initConnection declared.
func TestUnsavedClientOutlivesAuthStateRefresh(t *testing.T) {
	const authKeyID = int64(0x1a2b_0000_0000_0008)
	client := &fakeAuthsessionClient{
		setInitConnectionErr: errors.New("authsession is away"),
		authStateData: authsession.MakeTLAuthKeyStateData(&authsession.AuthKeyStateData{
			AuthKeyId: authKeyID,
			KeyState:  mtproto.AuthStateNormal,
			UserId:    7,
			Client: authsession.MakeTLClientSession(&authsession.ClientSession{
				AuthKeyId: authKeyID,
				Layer:     capsTestLayer,
				Params:    `{"pluma_cdn":1}`,
			}).To_ClientSession(),
		}).To_AuthKeyStateData(),
	}
	manager := NewMainAuthWrapperManager(&dao.Dao{AuthsessionClient: client})
	w := newMainAuthWrapper(authKeyID, 0, mtproto.AuthStateUnauthorized, nil, 0, manager)
	w.onUpdateInitConnection(context.Background(), testClientIp, &mtproto.TLInitConnection{
		ApiId:          4,
		DeviceModel:    "Pixel 8",
		SystemVersion:  "SDK 35",
		AppVersion:     "13.4.0",
		SystemLangCode: "ru-RU",
		LangPack:       "android",
		LangCode:       "ru",
		Params:         paramsWith(map[string]float64{"pluma_cdn": 1, layercompat.PlumaMusicParam: 1}),
	})
	if client.setInitConnectionCalls != 1 || client.getAuthStateDataCalls != 1 {
		t.Fatalf("%d stores, %d refreshes", client.setInitConnectionCalls, client.getAuthStateDataCalls)
	}
	if w.state != mtproto.AuthStateNormal {
		t.Fatalf("the refresh was not applied: state %d", w.state)
	}
	if got := w.keyCaps(); got != (layercompat.Caps{Music: 1}) {
		t.Errorf("after a failed write and a refresh the key has %+v", got)
	}
}

// A message with a track that reached a session before its initConnection
// was a message it does not support; asked for again after it, the message
// has its track: it is stored whole and shown to each session by what the
// session reads at that moment (task 139).
func TestTrackIsReadAgainAfterInitConnection(t *testing.T) {
	ctx := context.Background()
	w, sessions := newCapsWrapper(t, &fakeAuthsessionClient{}, testSessionId)
	sess := sessions[0]
	w.onUpdateLayer(ctx, capsTestLayer)

	const pushId, reqMsgId = 120, testBindMsgId + 400
	sess.sendPushToQueue(ctx, testGatewayId, pushId, musicPush())
	if media, _ := mediaAndUpdates(t, queuedBody(sess, pushId)); media != mtproto.Predicate_messageMediaUnsupported {
		t.Errorf("before initConnection: %s", media)
	}
	sendInitConnection(t, sess, testBindMsgId+100, withMusic)
	sess.sendRpcResultToQueue(ctx, testGatewayId, reqMsgId, musicAnswer())
	if got := answeredMedia(t, queuedBody(sess, reqMsgId)); got != mtproto.Predicate_messageMediaPlumaTrack {
		t.Errorf("after initConnection: %s", got)
	}
}
