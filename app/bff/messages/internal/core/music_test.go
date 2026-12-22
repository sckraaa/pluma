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

package core

import (
	"context"
	"errors"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"
	"github.com/teamgram/teamgram-server/app/bff/messages/internal/config"
	"github.com/teamgram/teamgram-server/app/bff/messages/internal/dao"
	"github.com/teamgram/teamgram-server/app/bff/messages/internal/svc"
	msg_client "github.com/teamgram/teamgram-server/app/messenger/msg/msg/client"
	msgpb "github.com/teamgram/teamgram-server/app/messenger/msg/msg/msg"
	channelpb "github.com/teamgram/teamgram-server/app/service/biz/channel/channel"
	channel_client "github.com/teamgram/teamgram-server/app/service/biz/channel/client"
	message_client "github.com/teamgram/teamgram-server/app/service/biz/message/client"
	"github.com/teamgram/teamgram-server/app/service/biz/message/message"
	idgen_client "github.com/teamgram/teamgram-server/app/service/idgen/client"
	media_client "github.com/teamgram/teamgram-server/app/service/media/client"
	mediapb "github.com/teamgram/teamgram-server/app/service/media/media"
	"github.com/teamgram/teamgram-server/pkg/business"
	"github.com/teamgram/teamgram-server/pkg/layercompat"
	"github.com/teamgram/teamgram-server/pkg/msgsearch"
	"github.com/teamgram/teamgram-server/pkg/musicswitch"
	"github.com/teamgram/teamgram-server/pkg/sendas"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

const (
	musicUserId = int64(7)
	musicKey    = int64(700)
)

// musicCatalog has one track, one album and one playlist, or fails.
type musicCatalog struct {
	err error
}

func (m *musicCatalog) PlumaMusicGetTracks(_ context.Context, in *mtproto.TLPlumaMusicGetTracks) (*mtproto.Vector_PlumaMusicTrack, error) {
	out := &mtproto.Vector_PlumaMusicTrack{}
	for _, id := range in.GetId() {
		if id == 11 {
			out.Datas = append(out.Datas, mtproto.MakeTLPlumaMusicTrack(&mtproto.PlumaMusicTrack{
				Id: 11, Title: "Song", Performer: "Band", Duration: 215,
			}).To_PlumaMusicTrack())
		}
	}
	return out, m.err
}

func (m *musicCatalog) PlumaMusicGetAlbum(_ context.Context, in *mtproto.TLPlumaMusicGetAlbum) (*mtproto.PlumaMusic_AlbumFull, error) {
	if m.err != nil {
		return nil, m.err
	}
	if in.GetId() != 21 {
		return nil, mtproto.ErrMusicAlbumInvalid
	}
	return mtproto.MakeTLPlumaMusicAlbumFull(&mtproto.PlumaMusic_AlbumFull{
		Album: mtproto.MakeTLPlumaMusicAlbum(&mtproto.PlumaMusicAlbum{Id: 21, Title: "LP", Performer: "Band", TracksCount: 9}).To_PlumaMusicAlbum(),
	}).To_PlumaMusic_AlbumFull(), nil
}

func (m *musicCatalog) PlumaMusicGetPlaylist(_ context.Context, in *mtproto.TLPlumaMusicGetPlaylist) (*mtproto.PlumaMusic_PlaylistFull, error) {
	if m.err != nil {
		return nil, m.err
	}
	return mtproto.MakeTLPlumaMusicPlaylistFull(&mtproto.PlumaMusic_PlaylistFull{
		Playlist: mtproto.MakeTLPlumaMusicPlaylist(&mtproto.PlumaMusicPlaylist{
			Creator: true, Id: in.GetPlaylist().GetId(), AccessHash: in.GetPlaylist().GetAccessHash(), OwnerId: musicUserId, Title: "Road",
		}).To_PlumaMusicPlaylist(),
	}).To_PlumaMusic_PlaylistFull(), nil
}

// musicMsg keeps what was sent and edited.
type musicMsg struct {
	msg_client.MsgClient
	sent   []*mtproto.Message
	edited *mtproto.Message
}

func (m *musicMsg) MsgSendMessageV2(_ context.Context, in *msgpb.TLMsgSendMessageV2) (*mtproto.Updates, error) {
	for _, o := range in.GetMessage() {
		m.sent = append(m.sent, o.GetMessage())
	}
	return mtproto.MakeTLUpdates(&mtproto.Updates{}).To_Updates(), nil
}

func (m *musicMsg) MsgEditMessageV2(_ context.Context, in *msgpb.TLMsgEditMessageV2) (*mtproto.Updates, error) {
	m.edited = in.GetNewMessage().GetMessage()
	return mtproto.MakeTLUpdates(&mtproto.Updates{}).To_Updates(), nil
}

// musicBox has one message of the account, with the media given.
type musicBox struct {
	message_client.MessageClient
	message *mtproto.Message
}

func (b *musicBox) MessageGetUserMessageList(context.Context, *message.TLMessageGetUserMessageList) (*message.Vector_MessageBox, error) {
	return &message.Vector_MessageBox{Datas: []*mtproto.MessageBox{{
		UserId: musicUserId, MessageId: b.message.GetId(), SenderUserId: musicUserId, PeerType: mtproto.PEER_USER, PeerId: 8, Message: b.message,
	}}}, nil
}

// musicFiles has the documents 31, an audio file, and 32, any other file.
// The file of a track, 33 and up, is not among the documents of media.
type musicFiles struct {
	media_client.MediaClient
}

// lostDocument is an id media fails to read.
const lostDocument = int64(30)

func (musicFiles) MediaGetDocument(_ context.Context, in *mediapb.TLMediaGetDocument) (*mtproto.Document, error) {
	if in.GetId() == lostDocument {
		return nil, status.Error(codes.Unavailable, "no connection")
	}
	d := &mtproto.Document{Id: in.GetId(), AccessHash: 1}
	if in.GetId() > 32 {
		return mtproto.MakeTLDocumentEmpty(d).To_Document(), nil
	}
	if in.GetId() == 31 {
		d.Attributes = []*mtproto.DocumentAttribute{mtproto.MakeTLDocumentAttributeAudio(&mtproto.DocumentAttribute{}).To_DocumentAttribute()}
	}
	return mtproto.MakeTLDocument(d).To_Document(), nil
}

// trackCopies names the tracks of documents, or fails, and keeps what it
// was asked.
type trackCopies struct {
	tracks map[int64]int64
	asked  []int64
	err    error
}

func (c *trackCopies) TrackOfDocument(_ context.Context, id int64) (int64, error) {
	c.asked = append(c.asked, id)
	return c.tracks[id], c.err
}

type keyClients struct {
	caps layercompat.Caps
	err  error
}

func (k *keyClients) Caps(_ context.Context, key int64) (layercompat.Caps, error) {
	if key != musicKey {
		return layercompat.NoCaps, errors.New("another key")
	}
	return k.caps, k.err
}

// musicIds is a connection to idgen that answers every call with one id.
type musicIds struct{}

func (musicIds) Conn() *grpc.ClientConn {
	conn, err := grpc.NewClient("passthrough:///idgen", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(func(_ context.Context, _ string, _, reply any, _ *grpc.ClientConn, _ grpc.UnaryInvoker, _ ...grpc.CallOption) error {
			reply.(*mtproto.Int64).V = 99
			return nil
		}))
	if err != nil {
		panic(err)
	}
	return conn
}

type musicEnv struct {
	catalog *musicCatalog
	msg     *musicMsg
	box     *musicBox
	copies  *trackCopies
	clients *keyClients
	svc     *svc.ServiceContext
}

func newMusicEnv() *musicEnv {
	e := &musicEnv{
		catalog: &musicCatalog{}, msg: &musicMsg{}, box: &musicBox{},
		copies: &trackCopies{tracks: map[int64]int64{}}, clients: &keyClients{caps: layercompat.Caps{Music: 1}},
	}
	e.svc = &svc.ServiceContext{
		Config:      config.Config{Music: musicswitch.Everyone()},
		Dao:         &dao.Dao{MsgClient: e.msg, MessageClient: e.box, MediaClient: musicFiles{}, IDGenClient2: idgen_client.NewIDGenClient2(musicIds{})},
		SendAs:      sendas.New(nil),
		Music:       e.catalog,
		MusicCopies: e.copies,
		Clients:     e.clients,
	}
	return e
}

func (e *musicEnv) core(bot bool) *MessagesCore {
	ctx := context.Background()
	return &MessagesCore{ctx: ctx, svcCtx: e.svc, Logger: logx.WithContext(ctx),
		MD: &metadata.RpcMetadata{UserId: musicUserId, PermAuthKeyId: musicKey, IsBot: bot}}
}

func (e *musicEnv) send(media *mtproto.InputMedia, caption string) (*mtproto.Message, error) {
	e.msg.sent = nil
	if _, err := e.core(false).MessagesSendMedia(&mtproto.TLMessagesSendMedia{Peer: toUser(8), Media: media, Message: caption, RandomId: 1}); err != nil {
		return nil, err
	}
	return e.msg.sent[0], nil
}

func inputTrack(id int64, start *wrapperspb.Int32Value) *mtproto.InputMedia {
	return mtproto.MakeTLInputMediaPlumaTrack(&mtproto.InputMedia{Id: id, StartTs: start}).To_InputMedia()
}

func inputAlbum(id int64) *mtproto.InputMedia {
	return mtproto.MakeTLInputMediaPlumaAlbum(&mtproto.InputMedia{Id: id}).To_InputMedia()
}

func inputPlaylist() *mtproto.InputMedia {
	return mtproto.MakeTLInputMediaPlumaPlaylist(&mtproto.InputMedia{
		Playlist: mtproto.MakeTLInputPlumaMusicPlaylist(&mtproto.InputPlumaMusicPlaylist{Id: 5, AccessHash: 55}).To_InputPlumaMusicPlaylist(),
	}).To_InputMedia()
}

func inputFile(id int64, start *wrapperspb.Int32Value) *mtproto.InputMedia {
	return mtproto.MakeTLInputMediaDocument(&mtproto.InputMedia{
		Id_INPUTDOCUMENT: mtproto.MakeTLInputDocument(&mtproto.InputDocument{Id: id, AccessHash: 1}).To_InputDocument(),
		VideoTimestamp:   start,
	}).To_InputMedia()
}

// A message with an item of the Music section carries the catalog's
// snapshot of it, its caption and the second to start from.
func TestSendMusic(t *testing.T) {
	e := newMusicEnv()
	m, err := e.send(inputTrack(11, wrapperspb.Int32(72)), "listen")
	if err != nil {
		t.Fatal(err)
	}
	if md := m.GetMedia(); md.GetPredicateName() != mtproto.Predicate_messageMediaPlumaTrack || md.GetTrack().GetTitle() != "Song" ||
		md.GetTrack().GetPerformer() != "Band" || md.GetStartTs().GetValue() != 72 || m.GetMessage() != "listen" {
		t.Errorf("a track: %v", m)
	}
	if m, err = e.send(inputTrack(11, nil), ""); err != nil || m.GetMedia().GetStartTs() != nil {
		t.Errorf("a track without a second: %v, %v", m, err)
	}
	if m, err = e.send(inputAlbum(21), ""); err != nil || m.GetMedia().GetAlbum().GetTracksCount() != 9 {
		t.Errorf("an album: %v, %v", m, err)
	}
	if m, err = e.send(inputPlaylist(), ""); err != nil || m.GetMedia().GetPlaylist().GetAccessHash() != 55 || m.GetMedia().GetPlaylist().GetCreator() {
		t.Errorf("a playlist: %v, %v", m, err)
	}
}

func TestSendMusicRefused(t *testing.T) {
	e := newMusicEnv()
	for name, c := range map[string]struct {
		media *mtproto.InputMedia
		down  error
		want  error
	}{
		"an unknown track":      {inputTrack(12, nil), nil, mtproto.ErrMusicTrackInvalid},
		"an unknown album":      {inputAlbum(22), nil, mtproto.ErrMusicAlbumInvalid},
		"a closed playlist":     {inputPlaylist(), status.Error(mtproto.ErrBadRequest, "MUSIC_PLAYLIST_INVALID"), status.Error(mtproto.ErrBadRequest, "MUSIC_PLAYLIST_INVALID")},
		"the service is down":   {inputTrack(11, nil), status.Error(codes.Unavailable, "no connection"), mtproto.ErrMusicUnavailable},
		"the service is silent": {inputAlbum(21), status.Error(codes.DeadlineExceeded, "deadline"), mtproto.ErrMusicUnavailable},
		"the service failed":    {inputTrack(11, nil), mtproto.ErrInternalServerError, mtproto.ErrMusicUnavailable},
	} {
		e.catalog.err = c.down
		if _, err := e.send(c.media, ""); !errors.Is(err, c.want) || len(e.msg.sent) != 0 {
			t.Errorf("%s: %v, want %v; %d sent", name, err, c.want, len(e.msg.sent))
		}
	}

	// The section is not the bots', nor of a bot that writes for an account.
	e = newMusicEnv()
	c := e.core(true)
	if _, err := c.makeMediaByInputMedia(inputTrack(11, nil)); !errors.Is(err, mtproto.ErrMediaInvalid) {
		t.Errorf("a bot: %v", err)
	}
	c.business = &business.Act{Connection: &business.Connection{UserID: 7, BotID: 9}, PeerID: 8}
	if _, err := c.makeMediaByInputMedia(inputTrack(11, nil)); !errors.Is(err, mtproto.ErrMediaInvalid) {
		t.Errorf("a business bot: %v", err)
	}
}

// Tracks sent together are messages of their own; the files of an album stay
// one.
func TestSendMusicTogether(t *testing.T) {
	e := newMusicEnv()
	single := func(media *mtproto.InputMedia, id int64) *mtproto.InputSingleMedia {
		return mtproto.MakeTLInputSingleMedia(&mtproto.InputSingleMedia{Media: media, RandomId: id}).To_InputSingleMedia()
	}
	if _, err := e.core(false).MessagesSendMultiMedia(&mtproto.TLMessagesSendMultiMedia{Peer: toUser(8), MultiMedia: []*mtproto.InputSingleMedia{
		single(inputTrack(11, wrapperspb.Int32(5)), 1), single(inputAlbum(21), 2), single(inputFile(31, nil), 3), single(inputFile(32, nil), 4),
	}}); err != nil {
		t.Fatal(err)
	}
	var grouped []bool
	for _, m := range e.msg.sent {
		grouped = append(grouped, m.GetGroupedId() != nil)
	}
	if len(grouped) != 4 || grouped[0] || grouped[1] || !grouped[2] || !grouped[3] {
		t.Errorf("grouped: %v, want [false false true true]", grouped)
	}
	if e.msg.sent[0].GetMedia().GetStartTs().GetValue() != 5 {
		t.Errorf("the track: %v", e.msg.sent[0].GetMedia())
	}
}

// A document that is the server's file of a track goes as the track; the
// documents of the users go as they are, and one whose origin cannot be told
// does not go.
func TestCopyOfTrackGoesAsTrack(t *testing.T) {
	e := newMusicEnv()
	e.copies.tracks[33] = 11
	m, err := e.send(inputFile(33, wrapperspb.Int32(40)), "")
	if err != nil || m.GetMedia().GetPredicateName() != mtproto.Predicate_messageMediaPlumaTrack ||
		m.GetMedia().GetTrack().GetId() != 11 || m.GetMedia().GetStartTs().GetValue() != 40 || m.GetMedia().GetDocument() != nil {
		t.Errorf("a copy: %v, %v", m, err)
	}

	// The files of the users do not depend on the music tables.
	e.copies.asked, e.copies.err = nil, errors.New("no database")
	for _, id := range []int64{31, 32} {
		if m, err = e.send(inputFile(id, nil), ""); err != nil || m.GetMedia().GetDocument().GetId() != id || len(e.copies.asked) != 0 {
			t.Errorf("the file %d: %v, %v; asked about %v", id, m, err, e.copies.asked)
		}
	}
	if _, err = e.send(inputFile(33, nil), ""); !errors.Is(err, mtproto.ErrInternalServerError) || len(e.msg.sent) != 0 {
		t.Errorf("the origin is not known: %v, %d sent", err, len(e.msg.sent))
	}
}

// boxTrack puts a message with a track and a caption into the box.
func (e *musicEnv) boxTrack(start int32) {
	m, _ := e.core(false).trackMedia(11, wrapperspb.Int32(start))
	e.box.message = mtproto.MakeTLMessage(&mtproto.Message{
		Id: 5, PeerId: mtproto.MakePeerUser(8), FromId: mtproto.MakePeerUser(musicUserId), Date: 100, Message: "listen", Media: m,
	}).To_Message()
}

func TestForwardMusic(t *testing.T) {
	e := newMusicEnv()
	forward := func(change func(*mtproto.TLMessagesForwardMessages)) *mtproto.Message {
		t.Helper()
		e.boxTrack(30)
		e.msg.sent = nil
		in := &mtproto.TLMessagesForwardMessages{FromPeer: toUser(8), ToPeer: toUser(9), Id: []int32{5}, RandomId: []int64{1}}
		change(in)
		if _, err := e.core(false).MessagesForwardMessages(in); err != nil {
			t.Fatal(err)
		}
		return e.msg.sent[0]
	}
	m := forward(func(*mtproto.TLMessagesForwardMessages) {})
	if m.GetMedia().GetStartTs().GetValue() != 30 || m.GetMedia().GetTrack().GetTitle() != "Song" || m.GetMessage() != "listen" ||
		m.GetFwdFrom().GetFromId().GetUserId() != musicUserId {
		t.Errorf("a forward: %v", m)
	}
	if m = forward(func(in *mtproto.TLMessagesForwardMessages) { in.VideoTimestamp = wrapperspb.Int32(72) }); m.GetMedia().GetStartTs().GetValue() != 72 {
		t.Errorf("a forward with a second: %v", m.GetMedia())
	}
	m = forward(func(in *mtproto.TLMessagesForwardMessages) { in.DropAuthor, in.DropMediaCaptions = true, true })
	if m.GetFwdFrom() != nil || m.GetMessage() != "" || m.GetMedia().GetStartTs().GetValue() != 30 {
		t.Errorf("a copy without the caption: %v", m)
	}
}

func TestEditMusicCaption(t *testing.T) {
	e := newMusicEnv()
	e.boxTrack(30)
	edit := func(in *mtproto.TLMessagesEditMessage) error {
		in.Peer, in.Id = toUser(8), 5
		_, err := e.core(false).MessagesEditMessage(in)
		return err
	}
	if err := edit(&mtproto.TLMessagesEditMessage{Message: wrapperspb.String("")}); err != nil {
		t.Fatalf("a caption taken off: %v", err)
	}
	if m := e.msg.edited; m.GetMessage() != "" || m.GetMedia().GetStartTs().GetValue() != 30 || m.GetMedia().GetTrack().GetId() != 11 {
		t.Errorf("a caption taken off: %v", m)
	}
	e.boxTrack(30)
	if err := edit(&mtproto.TLMessagesEditMessage{Media: inputAlbum(21)}); err != nil {
		t.Fatalf("another media: %v", err)
	}
	if m := e.msg.edited; m.GetMedia().GetAlbum().GetId() != 21 || m.GetMessage() != "listen" {
		t.Errorf("another media: %v", m)
	}
}

// musicSearch answers the searches and counts of channels and keeps the
// kinds they were asked for.
type musicSearch struct {
	channel_client.ChannelClient
	kinds []int32
}

func (s *musicSearch) ChannelSearchCount(_ context.Context, in *channelpb.TLChannelSearchCount) (*mtproto.Int32, error) {
	s.kinds = append(s.kinds, in.GetMediaType())
	return &mtproto.Int32{V: 1}, nil
}

// The list of music and its counter have the tracks of the section for a
// client that reads them, and only for it.
func TestMusicFilterByClient(t *testing.T) {
	music := mtproto.MakeTLInputMessagesFilterMusic(nil).To_MessagesFilter()
	photos := mtproto.MakeTLInputMessagesFilterPhotos(nil).To_MessagesFilter()
	for name, c := range map[string]struct {
		clients keyClients
		want    int32
	}{
		"reads the section":     {keyClients{caps: layercompat.Caps{Music: 1}}, mtproto.MEDIA_MUSIC},
		"does not":              {keyClients{}, msgsearch.KindMusicFiles},
		"it cannot be told now": {keyClients{caps: layercompat.Caps{Music: 1}, err: errors.New("down")}, msgsearch.KindMusicFiles},
	} {
		e := newMusicEnv()
		*e.clients = c.clients
		if c.clients.err != nil {
			e.clients.caps = layercompat.NoCaps
		}
		s := &musicSearch{}
		e.svc.Channel = s
		if kind, ok := e.core(false).searchKind(music); !ok || kind != c.want {
			t.Errorf("%s: kind %d, want %d", name, kind, c.want)
		}
		if kind, err := e.core(false).calendarKind(music); err != nil || kind != c.want {
			t.Errorf("%s: the calendar's kind %d, %v, want %d", name, kind, err, c.want)
		}
		if _, err := e.core(false).MessagesGetSearchCounters(&mtproto.TLMessagesGetSearchCounters{
			Peer:    mtproto.MakeTLInputPeerChannel(&mtproto.InputPeer{ChannelId: 100}).To_InputPeer(),
			Filters: []*mtproto.MessagesFilter{photos, music},
		}); err != nil {
			t.Fatal(err)
		}
		if len(s.kinds) != 2 || s.kinds[0] != mtproto.MEDIA_PHOTOS_ONLY || s.kinds[1] != c.want {
			t.Errorf("%s: counted the kinds %v, want [%d %d]", name, s.kinds, mtproto.MEDIA_PHOTOS_ONLY, c.want)
		}
	}
	if !isSentMediaKind(msgsearch.KindMusicFiles) {
		t.Error("messages.searchSentMedia refuses the filter of music of a client without the section")
	}
}

// While the section is off (ADR 0077 §11) none of it is sent, a file of a
// track neither; the users' files go as ever.
func TestSendMusicWhileOff(t *testing.T) {
	for name, off := range map[string]musicswitch.Switch{"for everyone": {}, "for the sender": musicswitch.Users(1 << 40)} {
		t.Run(name, func(t *testing.T) { sendMusicWhileOff(t, off) })
	}
}

func sendMusicWhileOff(t *testing.T, off musicswitch.Switch) {
	e := newMusicEnv()
	e.svc.Config.Music = off
	e.copies.tracks[33] = 11
	for name, media := range map[string]*mtproto.InputMedia{
		"a track": inputTrack(11, nil), "an album": inputAlbum(21), "a playlist": inputPlaylist(), "a file of a track": inputFile(33, nil),
	} {
		if _, err := e.send(media, ""); !errors.Is(err, mtproto.ErrMusicUnavailable) || len(e.msg.sent) != 0 {
			t.Errorf("%s: %v, %d sent", name, err, len(e.msg.sent))
		}
	}
	if m, err := e.send(inputFile(31, nil), ""); err != nil || m.GetMedia().GetDocument().GetId() != 31 {
		t.Errorf("a file: %v, %v", m, err)
	}
	e.svc.Config.Music = musicswitch.Users(e.core(false).MD.UserId)
	if m, err := e.send(inputTrack(11, nil), ""); err != nil || m.GetMedia().GetPredicateName() != mtproto.Predicate_messageMediaPlumaTrack {
		t.Errorf("a track of one of those it is on for: %v, %v", m, err)
	}
}

// A document there is not is MEDIA_EMPTY, sent alone or in an album, never a
// message with documentEmpty; one that could not be read is an error the
// clients repeat.
func TestSendUnknownDocument(t *testing.T) {
	e := newMusicEnv()
	for id, want := range map[int64]error{77: mtproto.ErrMediaEmpty, lostDocument: mtproto.ErrInternalServerError} {
		if _, err := e.send(inputFile(id, nil), "caption"); !errors.Is(err, want) || len(e.msg.sent) != 0 {
			t.Errorf("document %d: %v, want %v; %d sent", id, err, want, len(e.msg.sent))
		}
		single := func(id int64) *mtproto.InputSingleMedia {
			return mtproto.MakeTLInputSingleMedia(&mtproto.InputSingleMedia{Media: inputFile(id, nil), RandomId: id}).To_InputSingleMedia()
		}
		_, err := e.core(false).MessagesSendMultiMedia(&mtproto.TLMessagesSendMultiMedia{
			Peer: toUser(8), MultiMedia: []*mtproto.InputSingleMedia{single(31), single(id)},
		})
		if !errors.Is(err, want) || len(e.msg.sent) != 0 {
			t.Errorf("an album with document %d: %v, want %v; %d sent", id, err, want, len(e.msg.sent))
		}
	}
}
