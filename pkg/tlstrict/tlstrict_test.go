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

package tlstrict

import (
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/teamgram/proto/mtproto"
)

var layers = []int32{232, 233, 234, 235, 236, 237}

// idOf is a constructor of the codec as the id a body carries.
func idOf(c mtproto.TLConstructor) uint32 { return uint32(c) }

func load(t *testing.T, layer int32) *Schema {
	t.Helper()
	s, err := Load(layer)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func encode(t *testing.T, o mtproto.TLObject, layer int32) []byte {
	t.Helper()
	x := mtproto.NewEncodeBuf(512)
	if err := o.Encode(x, layer); err != nil {
		t.Fatalf("%T for layer %d: %v", o, layer, err)
	}
	return append([]byte(nil), x.GetBuf()...)
}

func photoMessage(id int32) *mtproto.Message {
	return mtproto.MakeTLMessage(&mtproto.Message{
		Out:     true,
		Id:      id,
		FromId:  mtproto.MakePeerUser(2),
		PeerId:  mtproto.MakePeerUser(1),
		Date:    1700000000,
		Message: strings.Repeat("a long caption ", 30),
		Media: mtproto.MakeTLMessageMediaPhoto(&mtproto.MessageMedia{
			Photo_FLAGPHOTO: mtproto.MakeTLPhotoEmpty(&mtproto.Photo{Id: 5}).To_Photo(),
		}).To_MessageMedia(),
		Entities: []*mtproto.MessageEntity{
			mtproto.MakeTLMessageEntityBold(&mtproto.MessageEntity{Offset: 0, Length: 1}).To_MessageEntity(),
		},
	}).To_Message()
}

func someUpdates() *mtproto.Updates {
	return mtproto.MakeTLUpdates(&mtproto.Updates{
		Updates: []*mtproto.Update{
			mtproto.MakeTLUpdateNewMessage(&mtproto.Update{Message_MESSAGE: photoMessage(7), Pts_INT32: 10, PtsCount: 1}).To_Update(),
			mtproto.MakeTLUpdateChannel(&mtproto.Update{ChannelId: 5}).To_Update(),
		},
		Users: []*mtproto.User{mtproto.MakeTLUserEmpty(&mtproto.User{Id: 2}).To_User()},
		Chats: []*mtproto.Chat{mtproto.MakeTLChatEmpty(&mtproto.Chat{Id: 3}).To_Chat()},
		Date:  1700000000,
	}).To_Updates()
}

func TestLoad(t *testing.T) {
	for _, layer := range layers {
		s := load(t, layer)
		if s.Layer != layer || len(s.byID) < 1500 || len(s.methods) < 700 {
			t.Errorf("layer %d: %d constructors, %d methods", layer, len(s.byID), len(s.methods))
		}
		if !s.HasConstructor(0x9f84f49e) { // messageMediaUnsupported
			t.Errorf("layer %d has no messageMediaUnsupported", layer)
		}
		if s.HasConstructor(idOf(mtproto.CRC32_messageMediaPlumaTrack)) {
			t.Errorf("layer %d has a constructor of Pluma's own", layer)
		}
	}
	if _, err := Load(231); err == nil {
		t.Error("a schema of layer 231")
	}
}

// What the codec writes for a layer is what the schema of that layer reads:
// objects with flags, optional fields, vectors and nested objects.
func TestReadsWhatTheCodecWrites(t *testing.T) {
	for _, layer := range layers {
		s := load(t, layer)
		for name, o := range map[string]mtproto.TLObject{
			"message":  photoMessage(7),
			"updates":  someUpdates(),
			"boolTrue": mtproto.BoolTrue,
			"chatBannedRights with Pluma's flags": mtproto.MakeTLChatBannedRights(&mtproto.ChatBannedRights{
				ViewMessages: true, MentionAll: true, MentionAllKnown: true, UntilDate: 5,
			}).To_ChatBannedRights(),
		} {
			if err := s.CheckObject(encode(t, o, layer)); err != nil {
				t.Errorf("layer %d, %s: %v", layer, name, err)
			}
		}
	}
}

func TestCheckResult(t *testing.T) {
	s := load(t, 237)
	longs := encode(t, &mtproto.Vector_Long{Datas: []int64{1, 2, 3}}, 237)
	if err := s.CheckResult("messages.receivedQueue", longs); err != nil {
		t.Errorf("Vector<long>: %v", err)
	}
	if err := s.CheckObject(longs); err == nil {
		t.Error("a bare vector read as an object")
	}
	if err := s.CheckResult("contacts.getContactIDs", longs); err == nil {
		t.Error("three longs read as Vector<int>")
	}
	if err := s.CheckResult("messages.getMessages", encode(t, mtproto.BoolTrue, 237)); err == nil || !strings.Contains(err.Error(), "boolTrue is a Bool, not a messages.Messages") {
		t.Errorf("a Bool for messages.Messages: %v", err)
	}
	messages := mtproto.MakeTLMessagesMessages(&mtproto.Messages_Messages{
		Messages: []*mtproto.Message{photoMessage(7)}, Chats: []*mtproto.Chat{}, Users: []*mtproto.User{},
	}).To_Messages_Messages()
	if err := s.CheckResult("messages.getMessages", encode(t, messages, 237)); err != nil {
		t.Errorf("messages.Messages: %v", err)
	}
	if err := s.CheckResult("plumaMusic.getHome", longs); err == nil || !strings.Contains(err.Error(), "no method plumaMusic.getHome") {
		t.Errorf("a method of Pluma's own: %v", err)
	}
}

// A constructor of Pluma's own, which the codec writes on every layer, is not
// read: the error names it and where it is.
func TestRejectsOwnConstructor(t *testing.T) {
	track := mtproto.MakeTLPlumaMusicTrack(&mtproto.PlumaMusicTrack{Id: 11, Title: "Song", Performer: "Band", Duration: 215}).To_PlumaMusicTrack()
	m := photoMessage(7)
	m.Media = mtproto.MakeTLMessageMediaPlumaTrack(&mtproto.MessageMedia{Track: track}).To_MessageMedia()
	sent := someUpdates()
	sent.Updates[0].Message_MESSAGE = m
	for _, layer := range layers {
		s := load(t, layer)
		var unknown *UnknownConstructorError

		err := s.CheckObject(encode(t, track, layer))
		if !errors.As(err, &unknown) || unknown.ID != idOf(mtproto.CRC32_plumaMusicTrack) || unknown.Offset != 0 || unknown.Path != "" {
			t.Errorf("layer %d, the track: %v", layer, err)
		}

		body := encode(t, sent, layer)
		err = s.CheckObject(body)
		if !errors.As(err, &unknown) || unknown.ID != idOf(mtproto.CRC32_messageMediaPlumaTrack) || unknown.Path != "updates.updates[0].updateNewMessage.message.message.media" {
			t.Errorf("layer %d, the updates: %v", layer, err)
			continue
		}
		if got := binary.LittleEndian.Uint32(body[unknown.Offset:]); got != unknown.ID {
			t.Errorf("layer %d: the offset %d holds %08x", layer, unknown.Offset, got)
		}
	}
}

func TestRejectsBrokenBodies(t *testing.T) {
	s := load(t, 237)
	body := encode(t, photoMessage(7), 237)
	for cut := 0; cut < len(body); cut += 3 {
		if err := s.CheckObject(body[:cut]); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("cut at %d of %d: %v", cut, len(body), err)
		}
	}
	if err := s.CheckObject(append(append([]byte(nil), body...), 0, 0, 0, 0)); err == nil || !strings.Contains(err.Error(), "after the end") {
		t.Errorf("a body with four bytes more: %v", err)
	}
	// an answer of another type than its method has
	wrong := encode(t, mtproto.MakeTLUpdateChannel(&mtproto.Update{ChannelId: 5}).To_Update(), 237)
	if err := s.CheckResult("help.getConfig", wrong); err == nil || !strings.Contains(err.Error(), "updateChannel is a Update, not a Config") {
		t.Errorf("an update for a Config: %v", err)
	}
	huge := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, idVector), 1<<30)
	if err := s.CheckResult("messages.receivedQueue", huge); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("a vector of 2^30 in no bytes: %v", err)
	}
}

// The bodies of a session: answers, packed pushes, containers and service
// messages, as the session encodes them.
func TestCheckMessage(t *testing.T) {
	s := load(t, 237)
	updates := encode(t, someUpdates(), 237)
	packed := encode(t, &mtproto.TLGzipPacked{PackedData: updates}, 237)
	if len(packed) >= len(updates) {
		t.Fatalf("packed %d bytes into %d", len(updates), len(packed))
	}
	answer := encode(t, &mtproto.TLRpcResult{ReqMsgId: 9, Result: &mtproto.Vector_Long{Datas: []int64{1, 2}}}, 237)
	failed := encode(t, &mtproto.TLRpcResult{ReqMsgId: 9, Result: mtproto.NewRpcError(mtproto.ErrInternalServerError)}, 237)
	pong := encode(t, mtproto.MakeTLPong(&mtproto.Pong{MsgId: 1, PingId: 2}).To_Pong(), 237)
	created := encode(t, mtproto.MakeTLNewSessionCreated(&mtproto.NewSession{FirstMsgId: 1, UniqueId: 2, ServerSalt: 3}).To_NewSession(), 237)
	acks := encode(t, mtproto.MakeTLMsgsAck(&mtproto.MsgsAck{MsgIds: []int64{1, 2}}).To_MsgsAck(), 237)
	salts := encode(t, mtproto.MakeTLFutureSalts(&mtproto.FutureSalts{ReqMsgId: 1, Now: 2, Salts: []*mtproto.TLFutureSalt{
		mtproto.MakeTLFutureSalt(&mtproto.FutureSalt{ValidSince: 1, ValidUntil: 2, Salt: 3}),
		mtproto.MakeTLFutureSalt(&mtproto.FutureSalt{ValidSince: 2, ValidUntil: 3, Salt: 4}),
	}}).To_FutureSalts(), 237)
	destroyed := encode(t, mtproto.MakeTLDestroySessionOk(&mtproto.DestroySessionRes{SessionId: 5}).To_DestroySessionRes(), 237)
	allInfo := encode(t, mtproto.MakeTLMsgsAllInfo(&mtproto.MsgsAllInfo{MsgIds: []int64{1}, Info: "\x01"}).To_MsgsAllInfo(), 237)
	dropped := encode(t, &mtproto.TLRpcResult{ReqMsgId: 9, Result: mtproto.MakeTLRpcAnswerDropped(&mtproto.RpcDropAnswer{MsgId: 1, SeqNo: 2, Bytes: 3}).To_RpcDropAnswer()}, 237)

	container := binary.LittleEndian.AppendUint32(nil, idMsgContainer)
	container = binary.LittleEndian.AppendUint32(container, 2)
	for i, body := range [][]byte{packed, answer} {
		container = binary.LittleEndian.AppendUint64(container, uint64(100+i))
		container = binary.LittleEndian.AppendUint32(container, uint32(i))
		container = binary.LittleEndian.AppendUint32(container, uint32(len(body)))
		container = append(container, body...)
	}

	for name, c := range map[string]struct {
		body   []byte
		method string
	}{
		"updates":             {updates, ""},
		"packed updates":      {packed, ""},
		"an answer":           {answer, "messages.receivedQueue"},
		"an error":            {failed, "messages.receivedQueue"},
		"an error, no method": {failed, ""},
		"pong":                {pong, ""},
		"new_session_created": {created, ""},
		"msgs_ack":            {acks, ""},
		"future_salts":        {salts, ""},
		"destroy_session_ok":  {destroyed, ""},
		"msgs_all_info":       {allInfo, ""},
		"rpc_answer_dropped":  {dropped, ""},
		"a container":         {container, "messages.receivedQueue"},
	} {
		if err := s.CheckMessage(c.body, c.method); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	if err := s.CheckMessage(answer, ""); err == nil {
		t.Error("a bare vector answered to no method was read")
	}
	if err := s.CheckMessage(container, ""); err == nil || !strings.Contains(err.Error(), "msg_container[1]") {
		t.Errorf("a container with such an answer: %v", err)
	}

	track := mtproto.MakeTLPlumaMusicTrack(&mtproto.PlumaMusicTrack{Id: 11, Title: strings.Repeat("Song ", 80), Performer: "Band"}).To_PlumaMusicTrack()
	own := encode(t, &mtproto.TLGzipPacked{PackedData: encode(t, &mtproto.TLRpcResult{ReqMsgId: 9, Result: track}, 237)}, 237)
	var unknown *UnknownConstructorError
	if err := s.CheckMessage(own, ""); !errors.As(err, &unknown) || unknown.ID != idOf(mtproto.CRC32_plumaMusicTrack) {
		t.Errorf("an answer of Pluma's own, packed: %v", err)
	}
	if err := s.CheckMessage(salts[:len(salts)-4], ""); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("future_salts cut short: %v", err)
	}
	if err := s.CheckMessage([]byte{1, 2}, ""); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("two bytes: %v", err)
	}
}
