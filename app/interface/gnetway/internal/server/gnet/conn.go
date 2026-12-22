// Copyright 2022 Teamgram Authors
//  All rights reserved.
//
// Author: Benqi (wubenqi@gmail.com)
//

package gnet

import (
	httpcodec "github.com/teamgram/teamgram-server/app/interface/gnetway/internal/server/gnet/http"
	"github.com/teamgram/teamgram-server/app/interface/gnetway/internal/server/gnet/ws"
	"github.com/teamgram/teamgram-server/pkg/mtserver/codec"
	"github.com/teamgram/teamgram-server/pkg/mtserver/handshake"

	"github.com/zeromicro/go-zero/core/logx"
)

// HandshakeStateCtx is the state of a key exchange in progress
// (pkg/mtserver/handshake).
type HandshakeStateCtx = handshake.HandshakeStateCtx

type connContext struct {
	codec     codec.Codec
	authKey   *authKeyUtil
	sessionId int64
	// handshakes answers the key exchange messages of this connection; the
	// state lives in the gateway's connHandshakes (handshakeIO).
	handshakes *handshakeIO
	clientIp   string
	// limitSubject is the address the connection counts against
	// (ipLimits.openConn), once its real address is known.
	limitSubject string
	tcp          bool
	websocket    bool
	http         bool
	wsCodec      *ws.WsCodec
	httpCodec    *httpcodec.HttpCodec
	logx.Logger
	newSession bool
	nextSeqNo  int32
	closeDate  int64
	ppv1       bool
	// authenticated: a message on this connection decrypted with a known
	// auth key. Until then the connection gets no more time than it was
	// given when it opened, whatever it sends.
	authenticated bool
	// keyQuery: the auth key of this connection is being read from
	// authsession (queryAuthKey).
	keyQuery *pendingKeyQuery
	// sends are the messages of this connection on their way to session, in
	// the order they came.
	sends *sendQueue

	// edge: the connection came to the Edge entry (task 109): its address
	// is in the upgrade request (edgeUpgrade) and it is pinged.
	edge bool
	// nextPing is when the Edge entry pings the connection next (unix
	// seconds, in Server.pingWheel); 0 until the upgrade.
	nextPing int64

	// entry and via label the metrics of the connection (metrics.go):
	// the listener kind, and for the Edge entry the edge it came through.
	entry string
	via   string
	// entryCounted: the connection is counted in gnetway_entry_conns.
	entryCounted bool
	// bytesIn are the bytes the gateway took from the socket, bytesOut the
	// MTProto transport bytes it wrote (without WebSocket or HTTP framing).
	bytesIn  int64
	bytesOut int64
	// probes is the number of path probes the connection asked
	// (maxConnProbes).
	probes int
	// closeReason is why the gateway closes the connection, when it knows
	// better than "server" (closeReason* in metrics.go).
	closeReason string
}

func newConnContext() *connContext {
	return &connContext{
		codec:    nil,
		clientIp: "",
		sends:    new(sendQueue),
	}
}

func (ctx *connContext) generateMessageSeqNo(increment bool) int32 {
	value := ctx.nextSeqNo
	if increment {
		ctx.nextSeqNo++
		return value*2 + 1
	} else {
		return value * 2
	}
}

func (ctx *connContext) setClientIp(ip string) {
	ctx.clientIp = ip
}

func (ctx *connContext) getAuthKey() *authKeyUtil {
	return ctx.authKey
}

func (ctx *connContext) putAuthKey(k *authKeyUtil) {
	ctx.authKey = k
}
