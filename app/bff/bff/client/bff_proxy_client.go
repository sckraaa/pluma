// Copyright (c) 2021-present,  Teamgram Studio (https://teamgram.io).
//  All rights reserved.
//
// Author: teamgramio (teamgram.io@gmail.com)
//

package bff_proxy_client

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/teamgram/marmota/pkg/net/rpcx"
	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
)

type BFFProxyClient struct {
	// zrpc.Client
	BFFClients map[string]zrpc.Client
}

func NewBFFProxyClients(cList []zrpc.RpcClientConf, idMap map[string]string) *BFFProxyClient {
	var (
		clients   = make(map[string]zrpc.Client)
		registers = mtproto.GetRPCContextRegisters()
	)

	for _, c := range cList {
		cli := rpcx.GetCachedRpcClient(c)
		for k, v := range idMap {
			if v == c.Etcd.Key {
				clients[k] = cli
			}
		}
	}

	bizClients := make(map[string]zrpc.Client)
	for m, ctx := range registers {
		for k, _ := range idMap {
			if strings.HasPrefix(ctx.Method, k) {
				bizClients[m] = clients[k]
				break
			}
		}
	}

	return &BFFProxyClient{
		BFFClients: bizClients,
	}
}

func (c *BFFProxyClient) GetRpcClientByRequest(t interface{}) (zrpc.Client, error) {
	rt := reflect.TypeOf(t)
	if rt.Kind() == reflect.Ptr {
		rt = rt.Elem()
	}

	if c2, ok := c.BFFClients[rt.Name()]; ok {
		return c2, nil
	} else {
		// logx.Errorf("not found method: %s", rt.Name())
		// logx.Errorf("%s blocked, License key from https://teamgram.net required to unlock enterprise features.", rt.Name())
	}

	// TODO(@benqi):
	// err := mtproto.ErrMethodNotImpl
	return nil, fmt.Errorf("not found method: %s", rt.Name())
}

func (c *BFFProxyClient) Invoke(rpcMetaData *metadata.RpcMetadata, object mtproto.TLObject) (mtproto.TLObject, error) {
	return c.InvokeContext(context.Background(), rpcMetaData, object)
}

// InvokeContext 通用grpc转发器
func (c *BFFProxyClient) InvokeContext(ctx context.Context, rpcMetaData *metadata.RpcMetadata, object mtproto.TLObject) (mtproto.TLObject, error) {
	logger := logx.WithContext(ctx)

	conn, err := c.GetRpcClientByRequest(object)
	if err != nil {
		if r, err2 := c.TryReturnFakeRpcResult(ctx, object); err2 != nil {
			return nil, mtproto.NewRpcError(err2)
		} else {
			return r, nil
		}
	}

	object = rewriteLegacyAndroidRequest(rpcMetaData, object)

	t := mtproto.FindRPCContextTuple(object)
	if t == nil {
		err = fmt.Errorf("invoke error: %T not registered", object)
		logger.Errorf("FindRPCContextTuple error: %v", err)
		return nil, mtproto.NewRpcError(mtproto.ErrEnterpriseIsBlocked)
	}

	// logx.Infof("Invoke - method: {%s}", t.Method)
	r := t.NewReplyFunc()
	// logx.Infof("Invoke - NewReplyFunc: {%#v}, t: {%v}", r, reflect.TypeOf(r))

	var (
		header, trailer metadata.MD
	)

	// Cancel on return: otherwise every call keeps its timer (and context)
	// alive until the timeout fires.
	ctxWithTimeout, cancel := context.WithTimeout(context.Background(), invokeTimeout(object))
	defer cancel()

	ctx2, _ := metadata.RpcMetadataToOutgoing(ctxWithTimeout, rpcMetaData)
	rt := time.Now()

	logger.Debugf("rpc Invoke: {method: %s, metadata: %s, reply: %T}",
		t.Method,
		rpcMetaData,
		r)

	err = conn.Conn().Invoke(ctx2, t.Method, object, r, grpc.Header(&header), grpc.Trailer(&trailer))

	logger.Debugf("rpc Invoke: {method: %s, metadata: %s, result: {%s}, error: {%s}}, cost = %v",
		t.Method,
		rpcMetaData,
		reflect.TypeOf(r),
		err,
		time.Since(rt))

	// TODO(@benqi): process header from serverF
	// grpc.Header(&header)
	// log.Debugf("Invoke - error: {%v}", err)

	if err != nil {
		logger.Errorf("RPC Invoke error: {method: %s, metadata: %s, error: %s}", t.Method, rpcMetaData, err)
		return nil, mtproto.NewRpcError(err)

		//case *mysql.MySQLError:
		//if rpcErr, ok := err.(*mtproto.TLRpcError); ok {
		//	return nil, rpcErr
		//} else {
		//	return nil, mtproto.NewRpcError(int32(mtproto.TLRpcErrorCodes_INTERNAL), "INTERNAL_SERVER_ERROR")
		//}
		//
		//// TODO(@benqi): 哪些情况需要断开客户端连接
		//if s, ok := status.FromError(err); ok {
		//	//switch s.Code() {
		//	//// TODO(@benqi): Rpc error, trailer has rpc_error metadata
		//	//case codes.Unknown:
		//	//	return nil, grpc_util.RpcErrorFromMD(trailer)
		//	//}
		//	return nil, mtproto.FromGRPCStatus(s)
		//} else {
		//	return nil, mtproto.NewRpcError(int32(mtproto.TLRpcErrorCodes_INTERNAL), "INTERNAL_SERVER_ERROR")
		//}
	} else {
		if reply, ok := r.(mtproto.TLObject); !ok {
			logger.Errorf("invalid reply type, maybe server side bug, %T", r)
			return nil, mtproto.NewRpcError(mtproto.ErrInternalServerError)
		} else {
			return reply, nil
		}
	}
}

// translateTimeout is the deadline of a translation: bff waits for the
// engine up to its SyncWait or SyncWaitSingle, at most
// translate.MaxSyncWait, and then answers FLOOD_WAIT_X, which the clients
// wait out; a deadline before that would answer 500, which they repeat
// without end (ADR 0064). It is the BFF Timeout of session.yaml.
const translateTimeout = 150 * time.Second

// outsideTimeout is the deadline of the requests that wait for something
// outside the server, which the session runs aside (runsAside): bff waits
// for a bot's answer 10 s (bots dao.AnswerWait), a widget's 15 s
// (WidgetAnswerWait), the search of a built-in inline bot 7 s, and fills a
// web file in at most 30 s (pkg/webfile fillTimeout); each then answers
// what the clients expect (BOT_RESPONSE_TIMEOUT, an empty page), which a
// deadline before it would turn into a 500.
const outsideTimeout = 40 * time.Second

// musicTimeout is the deadline of the methods of the Music section that
// may wait for the music engine (task 134, ADR 0077): bff waits for the
// music service 20 s (MusicClient.Timeout of bff.yaml), which waits for one
// call of the engine at most 15 s (Engine.Timeout of music.yaml) and then
// answers MUSIC_UNAVAILABLE; a deadline before that would answer 500,
// which the clients repeat. The session runs them aside (runsAside).
const musicTimeout = 25 * time.Second

// invokeTimeout is how long a request waits for bff.
func invokeTimeout(object mtproto.TLObject) time.Duration {
	// Fixed @LionPuChiPuChi, 2018-12-19
	// hack
	switch object.(type) {
	case *mtproto.TLMessagesSendMedia,
		*mtproto.TLMessagesSendMultiMedia,
		*mtproto.TLMessagesUploadMedia,
		*mtproto.TLMessagesEditMessage:
		return 60 * time.Second
	case *mtproto.TLMessagesGetStickerSet,
		*mtproto.TLMessagesInstallStickerSet:
		// A set by name may be fetched from Telegram first (task 030,
		// pkg/catalog/demand).
		return 60 * time.Second
	case *mtproto.TLMessagesTranslateText,
		*mtproto.TLMessagesComposeMessageWithAI:
		return translateTimeout
	case *mtproto.TLMessagesGetBotCallbackAnswer,
		*mtproto.TLMessagesGetInlineBotResults,
		*mtproto.TLMessagesGetBotWidgetQueryAnswer,
		*mtproto.TLUploadGetWebFile:
		return outsideTimeout
	case *mtproto.TLPlumaMusicGetAlbum,
		*mtproto.TLPlumaMusicGetArtist,
		*mtproto.TLPlumaMusicGetTrackFile,
		*mtproto.TLPlumaMusicGetTrackClip,
		*mtproto.TLPlumaMusicSearch,
		*mtproto.TLPlumaMusicGetRadio,
		*mtproto.TLPlumaMusicGetLyrics:
		return musicTimeout
	}
	return 5 * time.Second
}

// rewriteLegacyAndroidRequest gives Android's requests of old constructors
// the constructor of the method Android actually means: it sends them with
// the reply type of the newer one, and a reply of the old type it cannot
// parse is dropped without a word. Old and new constructors of each method
// are served by the same bff service, so the connection chosen for the old
// one stays right.
func rewriteLegacyAndroidRequest(md *metadata.RpcMetadata, object mtproto.TLObject) mtproto.TLObject {
	if md == nil || md.Client != "android" {
		return object
	}
	// hack: layer > 177, android's createChat method use old messages.createChat#34A818
	if md.Layer >= 177 {
		switch r := object.(type) {
		case *mtproto.TLMessagesAddChatUserF24753E3:
			return &mtproto.TLMessagesAddChatUserCBC6D107{
				Constructor: mtproto.CRC32_messages_addChatUserCBC6D107,
				ChatId:      r.ChatId,
				UserId:      r.UserId,
				FwdLimit:    r.FwdLimit,
			}
		case *mtproto.TLMessagesCreateChat34A818:
			return &mtproto.TLMessagesCreateChat92CEDDD4{
				Constructor: mtproto.CRC32_messages_createChat92CEDDD4,
				Users:       r.Users,
				Title:       r.Title,
				TtlPeriod:   r.TtlPeriod,
			}
		case *mtproto.TLChannelsInviteToChannel199F3A6C:
			return &mtproto.TLChannelsInviteToChannelC9E33D54{
				Constructor: mtproto.CRC32_channels_inviteToChannelC9E33D54,
				Channel:     r.Channel,
				Users:       r.Users,
			}
		}
	}
	// Android of layer 228 sends messages.importChatInvite#6c50051c and
	// channels.joinChannel#24b524c5 but reads the reply as
	// messages.ChatInviteJoinResult (TLRPC.java:53439-53452, :56623-56630 at
	// aac1efcb); an Updates reply fails to parse and ConnectionsManager drops
	// it (:416-423), so the join happens but JoinGroupAlert never opens the
	// chat (:338-376).
	if md.Layer >= 228 {
		switch r := object.(type) {
		case *mtproto.TLMessagesImportChatInvite6C50051C:
			return &mtproto.TLMessagesImportChatInviteDE91436E{
				Constructor: mtproto.CRC32_messages_importChatInviteDE91436E,
				Hash:        r.Hash,
			}
		case *mtproto.TLChannelsJoinChannel24B524C5:
			return &mtproto.TLChannelsJoinChannel7F6A1E22{
				Constructor: mtproto.CRC32_channels_joinChannel7F6A1E22,
				Channel:     r.Channel,
			}
		}
	}
	return object
}
