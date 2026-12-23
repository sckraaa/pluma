// Copyright 2024 Teamgram Authors
//  All rights reserved.
//
// Author: Benqi (wubenqi@gmail.com)
//

package sess

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/teamgram/marmota/pkg/queue2"
	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"
	"github.com/teamgram/teamgram-server/app/interface/session/internal/dao"
	"github.com/teamgram/teamgram-server/app/service/authsession/authsession"
	userpb "github.com/teamgram/teamgram-server/app/service/biz/user/user"
	"github.com/teamgram/teamgram-server/app/service/status/status"
	"github.com/teamgram/teamgram-server/pkg/cdn"
	"github.com/teamgram/teamgram-server/pkg/layercompat"

	"github.com/zeromicro/go-zero/core/contextx"
	"github.com/zeromicro/go-zero/core/jsonx"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/syncx"
	"github.com/zeromicro/go-zero/core/threading"
	"golang.org/x/time/rate"
	grpcmetadata "google.golang.org/grpc/metadata"
)

var (
	// ErrDataChannelFull sessionDataChan 缓冲满时返回此错误，让调用方感知背压
	ErrDataChannelFull = errors.New("session data channel is full")
)

type SessionList struct {
	authId        int64
	authType      int
	state         int
	cacheSalt     *mtproto.TLFutureSalt
	cacheLastSalt *mtproto.TLFutureSalt
	sessions      map[int64]*session
	cb            *MainAuthWrapper
}

func newSessionList(kType int, cb *MainAuthWrapper) *SessionList {
	authId := int64(0)
	if kType == mtproto.AuthKeyTypePerm {
		authId = cb.authKeyId
	}
	return &SessionList{
		authId:        authId,
		authType:      kType,
		state:         0,
		cacheSalt:     nil,
		cacheLastSalt: nil,
		sessions:      make(map[int64]*session),
		cb:            cb,
	}
}

func (s *SessionList) Reset(authId int64) (lastAuthId int64) {
	lastAuthId = s.authId

	s.authId = authId
	s.state = 0
	s.cacheSalt = nil
	s.cacheLastSalt = nil
	s.sessions = make(map[int64]*session)

	return
}

func (s *SessionList) destroySession(sessionId int64) bool {
	// TODO(@benqi):
	if sess, ok := s.sessions[sessionId]; ok {
		if sess.httpQueue != nil {
			sess.httpQueue.Clear()
		}
		// s.updates.onGenericSessionClose(sess)
		delete(s.sessions, sessionId)
	} else {
		//
	}
	return true
}

func (s *SessionList) changeAuthState(state int) {
	s.state = state
}

type MainAuthWrapper struct {
	authKeyId  int64
	state      int
	AuthUserId int64 // 不为0，则signIn
	// rpcLimiter is the token bucket of the key's RPCs (task 008).
	rpcLimiter           *rate.Limiter
	client               *authsession.ClientSession
	pushSessionId        int64
	mainAuth             *SessionList
	tempAuth             *SessionList
	mediaTempAuth        *SessionList
	mainUpdatesSession   *session
	androidPushSession   *session
	closeChan            chan struct{}
	sessionDataChan      chan interface{} // receive from client
	rpcDataChan          chan interface{}
	rpcQueue             *queue2.SyncQueue
	fileQueue            *queue2.SyncQueue // the parts of files (movesFile)
	asideRuns            sync.WaitGroup    // what runs aside rpcQueue: the requests of runsAside, fileQueue
	finish               sync.WaitGroup
	running              *syncx.AtomicBool
	onlineExpired        int64
	clientType           int
	nextNotifyId         int64
	nextPushId           int64
	cb                   *MainAuthWrapperManager
	tmpRpcApiMessageList []*rpcApiMessage

	// clientUnsaved: the last write of client to authsession failed.
	clientUnsaved bool

	// keyCaps of the params they were parsed from.
	keyCapsParams string
	keyCapsValue  layercompat.Caps
	keyCapsKnown  bool

	// unboundTempKey: this wrapper serves a temporary key that
	// auth.bindTempAuthKey has not bound yet; authKeyId is that temporary
	// key. It has no user and no permanent key, persists nothing about the
	// client, and only the methods allowed for unbound keys are executed
	// (checkRpcWithUnboundTempKey). Once the binding is verified, the gateway
	// routes the key's traffic to the permanent key's wrapper.
	unboundTempKey bool

	// botMu guards botUserId and isBot: whether botUserId, the last user the
	// key was bound to, is a bot (userIsBot).
	botMu     sync.Mutex
	botUserId int64
	isBot     bool
}

func NewMainAuthWrapper(mainAuthKeyId int64, authUserId int64, state int, client *authsession.ClientSession, androidPushId int64, cb *MainAuthWrapperManager) *MainAuthWrapper {
	mainAuth := newMainAuthWrapper(mainAuthKeyId, authUserId, state, client, androidPushId, cb)
	mainAuth.Start()
	return mainAuth
}

// NewUnboundTempAuthWrapper returns the wrapper for a temporary key that is not
// bound to a permanent key yet (see MainAuthWrapper.unboundTempKey).
func NewUnboundTempAuthWrapper(tempAuthKeyId int64, cb *MainAuthWrapperManager) *MainAuthWrapper {
	mainAuth := newMainAuthWrapper(tempAuthKeyId, 0, mtproto.AuthStateNew, nil, 0, cb)
	mainAuth.unboundTempKey = true
	mainAuth.Start()
	return mainAuth
}

func newMainAuthWrapper(mainAuthKeyId int64, authUserId int64, state int, client *authsession.ClientSession, androidPushId int64, cb *MainAuthWrapperManager) *MainAuthWrapper {
	mainAuth := &MainAuthWrapper{
		authKeyId:            mainAuthKeyId,
		state:                state,
		AuthUserId:           authUserId,
		client:               client,
		pushSessionId:        androidPushId,
		mainAuth:             nil,
		tempAuth:             nil,
		mediaTempAuth:        nil,
		mainUpdatesSession:   nil,
		androidPushSession:   nil,
		clientType:           clientUnknown,
		nextPushId:           0,
		nextNotifyId:         math.MaxInt32,
		closeChan:            make(chan struct{}),
		sessionDataChan:      make(chan interface{}, 4096),
		rpcDataChan:          make(chan interface{}, 4096),
		rpcQueue:             queue2.NewSyncQueue(),
		fileQueue:            queue2.NewSyncQueue(),
		finish:               sync.WaitGroup{},
		running:              syncx.NewAtomicBool(),
		cb:                   cb,
		tmpRpcApiMessageList: make([]*rpcApiMessage, 0),
		rpcLimiter:           cb.newRpcLimiter(),
	}
	mainAuth.tempAuth = newSessionList(mtproto.AuthKeyTypeTemp, mainAuth)
	mainAuth.mediaTempAuth = newSessionList(mtproto.AuthKeyTypeMediaTemp, mainAuth)
	mainAuth.mainAuth = newSessionList(mtproto.AuthKeyTypePerm, mainAuth)

	return mainAuth
}

// permAuthKeyId is the permanent auth key the wrapper acts for; 0 while the
// wrapper serves an unbound temporary key.
func (m *MainAuthWrapper) permAuthKeyId() int64 {
	if m.unboundTempKey {
		return 0
	}
	return m.authKeyId
}

func (m *MainAuthWrapper) changeAuthState(ctx context.Context, state int, stateData interface{}) {
	m.state = state

	switch state {
	case mtproto.AuthStateUnknown:
		// m.delOnline(ctx)
		// m.AuthUserId = 0
		m.cb.DeleteByAuthKeyId(m.authKeyId)
		m.Stop()
	case mtproto.AuthStateLogout:
		// m.delOnline(ctx)
		// m.AuthUserId = 0
		m.cb.DeleteByAuthKeyId(m.authKeyId)
		m.Stop()
	case mtproto.AuthStateDeleted:
		// m.delOnline(ctx)
		// m.AuthUserId = 0
		m.cb.DeleteByAuthKeyId(m.authKeyId)
		m.Stop()
	case mtproto.AuthStateNeedPassword:
		// The login waits for the 2FA password: the key is not bound and has
		// no user until auth.checkPassword (pkg/twofa).
		m.AuthUserId = 0
	case mtproto.AuthStateNormal:
		newUserId := stateData.(int64)
		if m.AuthUserId != 0 && m.AuthUserId != newUserId {
			// 一条 authKey 生命周期内出现多个 userId，视为异常：打高危日志但保留旧值，避免 owner 悄然漂移。
			logx.WithContext(ctx).Errorf("changeAuthState - authKeyId %d switch user from %d to %d, keep original",
				m.authKeyId, m.AuthUserId, newUserId)
			return
		}
		m.AuthUserId = newUserId
	default:
		m.AuthUserId = 0
	}
}

func (m *MainAuthWrapper) applyAuthStateData(ctx context.Context, kData *authsession.AuthKeyStateData) {
	if kData == nil {
		return
	}

	// A client whose last write failed is newer than the stored one, which
	// would bring back the params it replaced (keyCaps).
	if client := kData.GetClient(); client != nil && !m.clientUnsaved {
		m.client = client
	}
	if pushId := kData.GetAndroidPushSessionId(); pushId != nil {
		m.pushSessionId = pushId.GetValue()
	}

	switch nextState := int(kData.GetKeyState()); nextState {
	case mtproto.AuthStateNormal, mtproto.AuthStateNeedPassword:
		m.changeAuthState(ctx, nextState, kData.GetUserId())
	case mtproto.AuthStateUnknown, mtproto.AuthStateLogout, mtproto.AuthStateDeleted:
		m.changeAuthState(ctx, nextState, int64(0))
	default:
		m.state = nextState
		m.AuthUserId = 0
	}
}

func (m *MainAuthWrapper) refreshAuthStateIfNeeded(ctx context.Context) {
	if m.authKeyId == 0 || m.unboundTempKey || !shouldRefreshAuthState(m.state) {
		return
	}

	kData, err := m.cb.Dao.AuthsessionClient.AuthsessionGetAuthStateData(ctx, &authsession.TLAuthsessionGetAuthStateData{
		AuthKeyId: m.authKeyId,
	})
	if err != nil {
		logx.WithContext(ctx).Errorf("refreshAuthStateIfNeeded(%d) error: %v", m.authKeyId, err)
		return
	}

	m.applyAuthStateData(ctx, kData)
}

func (m *MainAuthWrapper) resetAuth(kType int, authId int64) (lastAuthId int64) {
	switch kType {
	case mtproto.AuthKeyTypeTemp:
		lastAuthId = m.tempAuth.Reset(authId)
		m.androidPushSession = nil
		m.mainUpdatesSession = nil
	case mtproto.AuthKeyTypeMediaTemp:
		lastAuthId = m.mediaTempAuth.Reset(authId)
	default:
		lastAuthId = m.mainAuth.Reset(authId)
		m.androidPushSession = nil
		m.mainUpdatesSession = nil
	}

	// TODO: notify

	return
}

func (m *MainAuthWrapper) setOnline(ctx context.Context) {
	//setOnlineTTL(s.AuthUserId, s.authKeyId, getServerID(), s.Layer, 60)
	date := time.Now().Unix()
	if (m.onlineExpired == 0 || date > m.onlineExpired-kPingAddTimeout) && m.AuthUserId != 0 {
		logx.WithContext(ctx).Infof("DEBUG] setOnline - set online: (date: %d, userId:%d, onlineExpired: %d, authKeyId: %d)",
			date,
			m.AuthUserId,
			m.onlineExpired,
			m.authKeyId)

		// s.setOnlineTTL(s.AuthUserId, s.authKeyId, getServerID(), s.Layer, 60)
		_, _ = m.cb.Dao.StatusClient.StatusSetSessionOnline(
			ctx,
			&status.TLStatusSetSessionOnline{
				UserId: m.AuthUserId,
				Session: &status.SessionEntry{
					UserId:        m.AuthUserId,
					AuthKeyId:     m.authKeyId,
					Gateway:       m.cb.Dao.MyServerId,
					Expired:       date + 60,
					Layer:         m.Layer(),
					PermAuthKeyId: m.authKeyId,
					Client:        m.ClientName(),
				},
			})
		m.onlineExpired = date + 60
	} else {
		//logx.WithContext(ctx).Infof("DEBUG] setOnline - not set online: (date: %d, onlineExpired: %d, AuthUserId: %d)",
		//	date,
		//	s.onlineExpired,
		//	s.AuthUserId)
	}
}

func (m *MainAuthWrapper) trySetOffline(ctx context.Context) {
	if m.androidPushSession != nil && m.androidPushSession.sessionOnline() {
		return
	}
	if m.mainUpdatesSession != nil && m.mainUpdatesSession.sessionOnline() {
		return
	}

	if m.AuthUserId > 0 {
		logx.WithContext(ctx).Infof("authSessions]]>> offline: %s", m)
		m.cb.Dao.StatusClient.StatusSetSessionOffline(ctx, &status.TLStatusSetSessionOffline{
			UserId:    m.AuthUserId,
			AuthKeyId: m.authKeyId,
		})
	}
	m.onlineExpired = 0
}

func (m *MainAuthWrapper) delOnline(ctx context.Context) {
	if m.AuthUserId > 0 {
		logx.Infof("authSessions]]>> delOnline: %s", m)

		m.cb.Dao.StatusClient.StatusSetSessionOffline(ctx, &status.TLStatusSetSessionOffline{
			UserId:    m.AuthUserId,
			AuthKeyId: m.authKeyId,
		})
	}
	m.onlineExpired = 0
}

func (m *MainAuthWrapper) getNextNotifyId() (id int64) {
	id = m.nextNotifyId
	m.nextNotifyId--
	return
}

func (m *MainAuthWrapper) getNextPushId() (id int64) {
	id = m.nextPushId
	m.nextPushId++
	return
}

func (m *MainAuthWrapper) getClient() *authsession.ClientSession {
	if m.client != nil {
		return m.client
	}

	return nil
}

func (m *MainAuthWrapper) onUpdateLayer(ctx context.Context, layer int32) {
	if layer == 0 || m.Layer() == layer {
		return
	}

	if m.client == nil {
		m.client = authsession.MakeTLClientSession(&authsession.ClientSession{
			AuthKeyId:      m.authKeyId,
			Ip:             "",
			Layer:          layer,
			ApiId:          0,
			DeviceModel:    "",
			SystemVersion:  "",
			AppVersion:     "",
			SystemLangCode: "",
			LangPack:       "",
			LangCode:       "",
			Proxy:          "",
			Params:         "",
		}).To_ClientSession()
	} else {
		m.client.Layer = layer
	}

	if m.unboundTempKey {
		// No permanent key to store it for; the client repeats
		// initConnection after the binding.
		return
	}

	_, _ = m.cb.Dao.AuthsessionClient.AuthsessionSetLayer(ctx, &authsession.TLAuthsessionSetLayer{
		AuthKeyId: m.authKeyId,
		Ip:        "",
		Layer:     layer,
	})
}

func (m *MainAuthWrapper) onUpdateInitConnection(ctx context.Context, clientIp string, initConnection *mtproto.TLInitConnection) {
	if initConnection == nil {
		return
	}

	if m.state < mtproto.AuthStateUnauthorized {
		m.state = mtproto.AuthStateUnauthorized
	}

	clientNeedUpdate := false

	proxy, _ := jsonx.MarshalToString(initConnection.Proxy)
	params, _ := jsonx.MarshalToString(initConnection.Params)

	if m.client == nil {
		m.client = authsession.MakeTLClientSession(&authsession.ClientSession{
			AuthKeyId:      m.authKeyId,
			Ip:             clientIp,
			Layer:          0,
			ApiId:          initConnection.ApiId,
			DeviceModel:    initConnection.DeviceModel,
			SystemVersion:  initConnection.SystemVersion,
			AppVersion:     initConnection.AppVersion,
			SystemLangCode: initConnection.SystemLangCode,
			LangPack:       initConnection.LangPack,
			LangCode:       initConnection.LangCode,
			Proxy:          proxy,
			Params:         params,
		}).To_ClientSession()

		clientNeedUpdate = true
	} else {
		if m.client.Ip != clientIp {
			m.client.Ip = clientIp
			clientNeedUpdate = true
		}
		if m.client.ApiId != initConnection.ApiId {
			m.client.ApiId = initConnection.ApiId
			clientNeedUpdate = true
		}
		if m.client.DeviceModel != initConnection.DeviceModel {
			m.client.DeviceModel = initConnection.DeviceModel
			clientNeedUpdate = true
		}
		if m.client.SystemVersion != initConnection.SystemVersion {
			m.client.SystemVersion = initConnection.SystemVersion
			clientNeedUpdate = true
		}
		if m.client.AppVersion != initConnection.AppVersion {
			m.client.AppVersion = initConnection.AppVersion
			clientNeedUpdate = true
		}
		if m.client.SystemLangCode != initConnection.SystemLangCode {
			m.client.SystemLangCode = initConnection.SystemLangCode
			clientNeedUpdate = true
		}
		if m.client.LangPack != initConnection.LangPack {
			m.client.LangPack = initConnection.LangPack
			clientNeedUpdate = true
		}
		if m.client.LangCode != initConnection.LangCode {
			m.client.LangCode = initConnection.LangCode
			clientNeedUpdate = true
		}
		if m.client.Proxy != proxy {
			m.client.Proxy = proxy
			// clientNeedUpdate = true
		}
		if m.client.Params != params {
			// bff decides the redirects of the HTTPS CDN by the pluma_cdn
			// of the stored params (task 107), so a change of it is stored;
			// the others (tz_offset, perf_cat) change with no need to.
			if cdn.PlumaCdnVersion(m.client.Params) != cdn.PlumaCdnVersion(params) {
				clientNeedUpdate = true
			}
			// The capabilities are stored too (ADR 0077 §6): a session
			// that sends no initConnection of its own is served by them,
			// here after a restart and in bff.
			if layercompat.CapsFromParams(m.client.Params) != layercompat.CapsFromParams(params) {
				clientNeedUpdate = true
			}
			m.client.Params = params
		}
	}

	if m.unboundTempKey {
		// No permanent key to store it for; the client repeats
		// initConnection after the binding (https://core.telegram.org/api/pfs).
		return
	}

	if clientNeedUpdate || m.clientUnsaved {
		_, err := m.cb.Dao.AuthsessionClient.AuthsessionSetInitConnection(ctx, &authsession.TLAuthsessionSetInitConnection{
			AuthKeyId:      m.authKeyId,
			Ip:             clientIp,
			ApiId:          m.ApiId(),
			DeviceModel:    m.DeviceModel(),
			SystemVersion:  m.SystemVersion(),
			AppVersion:     m.AppVersion(),
			SystemLangCode: m.SystemLangCode(),
			LangPack:       m.LangPack(),
			LangCode:       m.LangCode(),
			Proxy:          m.Proxy(),
			Params:         m.Params(),
		})
		// What was not stored is stored by the next initConnection, though
		// it brings nothing new: the stored capabilities are what bff and
		// this service after a restart serve the key by.
		m.clientUnsaved = err != nil
		if err != nil {
			logx.WithContext(ctx).Errorf("onUpdateInitConnection(%d) - the client is not stored: %v", m.authKeyId, err)
		}
	}

	m.refreshAuthStateIfNeeded(ctx)
}

func (m *MainAuthWrapper) onBindPushSessionId(ctx context.Context, sList *SessionList, sessionId int64) {
	if m.unboundTempKey {
		return
	}

	if m.pushSessionId == 0 {
		m.pushSessionId = sessionId

		// setAndroidPushSessionId
		_, _ = m.cb.Dao.AuthsessionClient.AuthsessionSetAndroidPushSessionId(
			ctx,
			&authsession.TLAuthsessionSetAndroidPushSessionId{
				UserId:    m.AuthUserId,
				AuthKeyId: m.authKeyId,
				SessionId: sessionId,
			})
	}

	sess := m.androidPushSession
	if sess == nil {
		sess, _ = sList.sessions[sessionId]
	}
	if sess == nil {
		sess = newSession(sessionId, sList)
	}

	sess.isAndroidPush = true
	sess.canSync = true
	m.androidPushSession = sess

	m.setOnline(ctx)
}

func (m *MainAuthWrapper) onSetMainUpdatesSession(ctx context.Context, sess *session) {
	if !sess.isGeneric {
		sess.isGeneric = true
	}
	if m.mainUpdatesSession == nil || m.mainUpdatesSession.sessionId != sess.sessionId {
		m.mainUpdatesSession = sess
	}
	m.setOnline(ctx)
}

// keyCaps are the capabilities of the key: those of the last initConnection
// any of its sessions sent, or the ones stored for it. A session that sent
// none of its own is served by them (session.clientCaps). The stored params
// are parsed once per value.
func (m *MainAuthWrapper) keyCaps() layercompat.Caps {
	params := m.getClient().GetParams()
	if !m.keyCapsKnown || m.keyCapsParams != params {
		m.keyCapsParams, m.keyCapsValue, m.keyCapsKnown = params, layercompat.CapsFromParams(params), true
	}
	return m.keyCapsValue
}

func (m *MainAuthWrapper) Layer() int32 {
	return m.getClient().GetLayer()
}

func (m *MainAuthWrapper) ApiId() int32 {
	return m.getClient().GetApiId()
}

func (m *MainAuthWrapper) DeviceModel() string {
	return m.getClient().GetDeviceModel()
}

func (m *MainAuthWrapper) SystemVersion() string {
	return m.getClient().GetSystemVersion()
}

func (m *MainAuthWrapper) AppVersion() string {
	return m.getClient().GetAppVersion()
}

func (m *MainAuthWrapper) SystemLangCode() string {
	return m.getClient().GetSystemLangCode()
}

func (m *MainAuthWrapper) LangPack() string {
	return m.getClient().GetLangPack()
}

func (m *MainAuthWrapper) LangCode() string {
	return m.getClient().GetLangCode()
}

func (m *MainAuthWrapper) ClientIp() string {
	return m.getClient().GetIp()
}

func (m *MainAuthWrapper) Proxy() string {
	return m.getClient().GetProxy()
}

func (m *MainAuthWrapper) Params() string {
	return m.getClient().GetParams()
}

func (m *MainAuthWrapper) ClientName() string {
	c := m.getClient().GetLangPack()

	if c == "android" {
		if strings.Index(m.getClient().GetAppVersion(), "TDLib") >= 0 {
			c = "react"
		}
	} else if c == "" {
		if strings.HasSuffix(m.getClient().GetAppVersion(), " A") {
			c = "weba"
		} else if strings.HasSuffix(m.getClient().GetAppVersion(), " Z") {
			c = "weba"
		}
	}

	return c
}

func (m *MainAuthWrapper) getSessionList(kType int) (sList *SessionList) {
	switch kType {
	case mtproto.AuthKeyTypeTemp:
		sList = m.tempAuth
	case mtproto.AuthKeyTypeMediaTemp:
		sList = m.mediaTempAuth
	default:
		sList = m.mainAuth
	}

	return
}

func (m *MainAuthWrapper) getSessionListById(authId int64) (sList *SessionList) {
	switch authId {
	case m.tempAuth.authId:
		sList = m.tempAuth
	case m.mediaTempAuth.authId:
		sList = m.mediaTempAuth
	case m.mainAuth.authId:
		sList = m.mainAuth
	}

	return
}

func (m *MainAuthWrapper) String() string {
	return fmt.Sprintf("{auth_key_id: %d, user_id: %d, layer: %d}", m.authKeyId, m.AuthUserId, m.Layer())
}

func (m *MainAuthWrapper) Start() {
	m.running.Set(true)
	m.finish.Add(2)
	m.asideRuns.Add(1)
	go m.rpcRunLoop()
	go func() {
		defer m.asideRuns.Done()
		m.runRequests(m.fileQueue)
	}()
	go m.runLoop()
}

func (m *MainAuthWrapper) Stop() {
	m.running.Set(false)
	// m.rpcQueue.Close()
}

func (m *MainAuthWrapper) runLoop() {
	defer func() {
		if (m.mainUpdatesSession != nil && m.mainUpdatesSession.sessionOnline()) ||
			(m.androidPushSession != nil && m.androidPushSession.sessionOnline()) {
			m.delOnline(context.Background())
		}
		m.finish.Done()
		m.rpcQueue.Close()
		m.fileQueue.Close()
		close(m.closeChan)
		// Do not close sessionDataChan here to avoid panics from senders writing to a closed channel.
		m.finish.Wait()
	}()

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for m.running.True() {
		select {
		case <-m.closeChan:
			// log.Info("runLoop -> To Close ", this.String())
			return

		case sessionMsg, _ := <-m.sessionDataChan:
			switch ctxData := sessionMsg.(type) {
			case *sessionDataCtx:
				threading.RunSafe(func() {
					m.onSessionData(ctxData.ctx, &ctxData.sessionData)
				})
			case *sessionHttpDataCtx:
				threading.RunSafe(func() {
					m.onSessionHttpData(ctxData.ctx, &ctxData.sessionHttpData)
				})
			case *syncRpcResultDataCtx:
				threading.RunSafe(func() {
					defer m.flushRpcRequests()
					m.onSyncRpcResultData(ctxData.ctx, &ctxData.syncRpcResultData)
				})
			case *syncDataCtx:
				threading.RunSafe(func() {
					m.onSyncData(ctxData.ctx, &ctxData.syncData)
				})
			case *syncSessionDataCtx:
				threading.RunSafe(func() {
					m.onSyncSessionData(ctxData.ctx, &ctxData.syncSessionData)
				})
			case *connDataCtx:
				threading.RunSafe(func() {
					if ctxData.isNew {
						m.onSessionNew(ctxData.ctx, &ctxData.connData)
					} else {
						m.onSessionClosed(ctxData.ctx, &ctxData.connData)
					}
				})
			default:
				// Nothing else is sent here; a stray value must not take the
				// session process down (task 008).
				logx.Errorf("runLoop - unexpected session data %T", ctxData)
			}
		case rpcMessages, _ := <-m.rpcDataChan:
			threading.RunSafe(func() {
				// Those that waited for this answer (invokeAfterMsg).
				defer m.flushRpcRequests()
				rpcResult, _ := rpcMessages.(*rpcApiMessage)
				_ = rpcResult
				if sess, ok := rpcResult.sessList.sessions[rpcResult.sessionId]; ok {
					// log.Debugf("onRpcResult result: %s", rpcResult)
					sess.onRpcResult(rpcResult.ctx, rpcResult)
				} else {
					logx.WithContext(rpcResult.ctx).Errorf("onRpcResult - not found rpcSession by sessionId: %d", rpcResult.sessionId)
				}
			})
		case <-ticker.C:
			threading.RunSafe(func() {
				defer m.flushRpcRequests()
				m.onTimer(context.Background())
			})
		}
	}

	logx.Infof("%s -> quit runLoop...", m)
}

func (m *MainAuthWrapper) rpcRunLoop() {
	defer func() {
		m.asideRuns.Wait()
		m.finish.Done()
		close(m.rpcDataChan)
	}()
	m.runRequests(m.rpcQueue)
	logx.Infof("%s -> quit rpcRunLoop...", m)
}

// runRequests runs the requests of queue one after another, until it is
// closed.
func (m *MainAuthWrapper) runRequests(queue *queue2.SyncQueue) {
	for {
		apiRequest := queue.Pop()
		if apiRequest == nil {
			return
		} else {
			threading.RunSafe(func() {
				for _, request := range pinnedDialogsFirst(apiRequest.([]*rpcApiMessage)) {
					md, err := m.rpcMetadata(request)
					if err != nil {
						// Not knowing whether the key is a bot's, the
						// request is not run as either: the client
						// repeats it.
						logx.WithContext(request.ctx).Errorf("rpcRunLoop - auth key %d: %v", m.authKeyId, err)
						request.rpcResult = &mtproto.TLRpcResult{
							ReqMsgId: request.reqMsgId,
							Result:   mtproto.NewRpcError(mtproto.ErrInternalServerError),
						}
						m.rpcDataChan <- request
						continue
					}
					if runsAside(request.reqMsg) {
						m.startAside(request, md)
						continue
					}
					doRpcRequest(request.ctx, m.cb.Dao, md, request)
					m.rpcDataChan <- request
				}
			})
		}
	}
}

// rpcMetadata is the metadata request goes to the services with: the key,
// its user and client, and whether that user is a bot (userIsBot).
func (m *MainAuthWrapper) rpcMetadata(request *rpcApiMessage) (*metadata.RpcMetadata, error) {
	userId := m.AuthUserId
	isBot, err := m.userIsBot(request.ctx, userId)
	if err != nil {
		return nil, err
	}
	return &metadata.RpcMetadata{
		ServerId:      m.cb.Dao.MyServerId,
		ClientAddr:    request.clientIp,
		AuthId:        request.sessList.authId,
		SessionId:     request.sessionId,
		ReceiveTime:   time.Now().Unix(),
		UserId:        userId,
		IsBot:         isBot,
		ClientMsgId:   request.reqMsgId,
		Layer:         m.Layer(),
		Client:        m.ClientName(),
		Langpack:      m.LangPack(),
		PermAuthKeyId: m.permAuthKeyId(),
		LangCode:      m.LangCode(),
		Takeout:       request.takeout,

		SystemLangCode:       m.SystemLangCode(),
		BusinessConnectionId: request.businessConnectionId,
	}, nil
}

// userIsBot tells whether userId, the user the key is bound to (0: none),
// is a bot. bff answers a bot BOT_METHOD_INVALID for the methods only users
// may call and runs the branches of bots by it (RpcMetadata.IsBot). A user
// never turns into a bot or back, so biz is asked once for each user the
// key is bound to, at its first request after a login or after a restart
// of the session, and the answer is kept; a key that logs out and in as
// another user is asked about that user. A failed read is not kept and is
// the request's error: a bot must not pass for a user, nor a user for a
// bot. USER_ID_INVALID is such a failure too: biz answers it for any
// failed load of the user (Dao.GetImmutableUser), and users are never
// removed, so a bound key's user always exists.
func (m *MainAuthWrapper) userIsBot(ctx context.Context, userId int64) (bool, error) {
	if userId == 0 {
		return false, nil
	}
	m.botMu.Lock()
	if m.botUserId == userId {
		isBot := m.isBot
		m.botMu.Unlock()
		return isBot, nil
	}
	m.botMu.Unlock()

	u, err := m.cb.Dao.UserClient.UserGetImmutableUser(ctx, &userpb.TLUserGetImmutableUser{Id: userId})
	if err != nil {
		return false, fmt.Errorf("whether user %d is a bot: %w", userId, err)
	}
	isBot := u.IsBot()

	m.botMu.Lock()
	m.botUserId, m.isBot = userId, isBot
	m.botMu.Unlock()
	return isBot, nil
}

// runsAside tells the requests that may take seconds for a reason outside
// the server and so must not hold up the requests of the key behind them:
// those waiting for a bot's answer (task 070, app/bff/bots; a widget's
// request, task 106), upload.getWebFile, which may fetch the file from
// another host first (ADR 0062, p. 5), and the album, the artist, the search,
// the file and the lyrics of a track and the radio of the Music section,
// which the music engine may be asked for first (tasks 134-136, 138).
func runsAside(req mtproto.TLObject) bool {
	switch req.(type) {
	case *mtproto.TLMessagesGetBotCallbackAnswer, *mtproto.TLMessagesGetInlineBotResults, *mtproto.TLUploadGetWebFile,
		*mtproto.TLMessagesGetBotWidgetQueryAnswer,
		*mtproto.TLPlumaMusicGetAlbum, *mtproto.TLPlumaMusicGetArtist, *mtproto.TLPlumaMusicGetTrackFile, *mtproto.TLPlumaMusicGetTrackClip, *mtproto.TLPlumaMusicSearch,
		*mtproto.TLPlumaMusicGetRadio, *mtproto.TLPlumaMusicGetLyrics, *mtproto.TLPlumaMusicStartTransfer:
		return true
	}
	return false
}

// pinnedDialogsFirst moves each messages.getPinnedDialogs of a batch (the
// requests of one message or container) ahead of the messages.getDialogs
// right before it, so the pinned list is answered first.
//
// Telegram Desktop asks for both at once, getDialogs first
// (ApiWrap::requestMoreDialogs, apiwrap.cpp), and adds each chat it gets
// to the end of its list before it applies the dialog's pin
// (Data::Session::applyDialog, data_session.cpp). While the user moves the
// mouse over the list, the list is frozen and only moves rows once it is
// unfrozen two seconds later (Dialogs::List::adjustByDate,
// dialogs_list.cpp; InnerWidget::mouseMoveEvent, kFreezeTimeout,
// dialogs_inner_widget.cpp): a pinned chat that comes after the page of
// other chats is drawn pinned at the bottom of the list until then. A
// server may answer parallel requests in any order
// (core.telegram.org/api/invoking), so answering the pinned list first stays
// within the protocol and puts the chat on top from the start.
//
// Only adjacent getDialogs are passed: both are reads, so their answers do
// not depend on their order, and no request that changes the list is
// overtaken. The clients do not wrap getPinnedDialogs in invokeAfterMsg
// (that wrapper is unpacked before the batch and is not seen here).
func pinnedDialogsFirst(requests []*rpcApiMessage) []*rpcApiMessage {
	for i := 1; i < len(requests); i++ {
		pinned, ok := requests[i].reqMsg.(*mtproto.TLMessagesGetPinnedDialogs)
		if !ok {
			continue
		}
		j := i
		for j > 0 {
			page, ok := requests[j-1].reqMsg.(*mtproto.TLMessagesGetDialogs)
			if !ok || page.GetFolderId().GetValue() != pinned.GetFolderId() {
				break
			}
			requests[j-1], requests[j] = requests[j], requests[j-1]
			j--
		}
	}
	return requests
}

// startAside runs a request on its own goroutine. It answers through
// rpcDataChan, unless the wrapper has stopped by then.
func (m *MainAuthWrapper) startAside(request *rpcApiMessage, md *metadata.RpcMetadata) {
	m.asideRuns.Add(1)
	threading.GoSafe(func() {
		defer m.asideRuns.Done()
		doRpcRequest(request.ctx, m.cb.Dao, md, request)
		select {
		case m.rpcDataChan <- request:
		case <-m.closeChan:
		}
	})
}

// movesFile tells the requests that carry a part of a file. They run one
// after another in a queue of their own: there are many at once, each reads
// or writes up to a megabyte, and the messages sent during a transfer do not
// wait behind them (task 163).
func movesFile(req mtproto.TLObject) bool {
	switch req.(type) {
	case *mtproto.TLUploadSaveFilePart, *mtproto.TLUploadSaveBigFilePart, *mtproto.TLUploadGetFile,
		*mtproto.TLUploadGetFileHashes, *mtproto.TLUploadGetCdnFile, *mtproto.TLUploadGetCdnFileHashes,
		*mtproto.TLUploadReuploadCdnFile:
		return true
	}
	return false
}

// flushRpcRequests hands the requests the sessions have accepted
// (session.onRpcRequestIn) to the queues that run them.
func (m *MainAuthWrapper) flushRpcRequests() {
	var requests, files []*rpcApiMessage
	for _, r := range m.tmpRpcApiMessageList {
		if movesFile(r.reqMsg) {
			files = append(files, r)
		} else {
			requests = append(requests, r)
		}
	}
	m.tmpRpcApiMessageList = nil
	if len(requests) > 0 {
		m.rpcQueue.Push(requests)
	}
	if len(files) > 0 {
		m.fileQueue.Push(files)
	}
}

func (m *MainAuthWrapper) onTimer(ctx context.Context) {
	for _, sess := range m.mainAuth.sessions {
		sess.onTimer(ctx)
	}
	for _, sess := range m.tempAuth.sessions {
		sess.onTimer(ctx)
	}
	for _, sess := range m.mediaTempAuth.sessions {
		sess.onTimer(ctx)
	}

	if (m.mainUpdatesSession != nil && m.mainUpdatesSession.sessionOnline()) ||
		(m.androidPushSession != nil && m.androidPushSession.sessionOnline()) {
		m.setOnline(ctx)
	}

	for _, sess := range m.mainAuth.sessions {
		if !sess.sessionClosed() {
			return
		}
	}
	for _, sess := range m.tempAuth.sessions {
		if !sess.sessionClosed() {
			return
		}
	}
	for _, sess := range m.mediaTempAuth.sessions {
		if !sess.sessionClosed() {
			return
		}
	}

	m.cb.DeleteByAuthKeyId(m.authKeyId)
	m.Stop()
}

func (m *MainAuthWrapper) SessionClientNew(ctx context.Context, kType int, kId int64, gatewayId string, sessionId int64) error {
	cData := &connDataCtx{
		ctx: contextx.ValueOnlyFrom(ctx),
		connData: connData{
			authType:  kType,
			authId:    kId,
			isNew:     true,
			gatewayId: gatewayId,
			sessionId: sessionId,
		},
	}

	select {
	case m.sessionDataChan <- cData:
		return nil
	default:
		logx.WithContext(ctx).Errorf("sessionDataChan full, dropping SessionClientNew (authKeyId:%d, sessionId:%d)", kId, sessionId)
		return ErrDataChannelFull
	}
}

func (m *MainAuthWrapper) SessionDataArrived(ctx context.Context, kType int, kId int64, gatewayId, clientIp string, sessionId, salt int64, buf []byte) error {
	sData := &sessionDataCtx{
		ctx: contextx.ValueOnlyFrom(ctx),
		sessionData: sessionData{
			authType:  kType,
			authId:    kId,
			gatewayId: gatewayId,
			clientIp:  clientIp,
			sessionId: sessionId,
			salt:      salt,
			buf:       buf,
		},
	}

	select {
	case m.sessionDataChan <- sData:
		return nil
	default:
		logx.WithContext(ctx).Errorf("sessionDataChan full, dropping SessionDataArrived (authKeyId:%d, sessionId:%d)", kId, sessionId)
		return ErrDataChannelFull
	}
}

func (m *MainAuthWrapper) SessionHttpDataArrived(ctx context.Context, kType int, kId int64, gatewayId, clientIp string, sessionId, salt int64, buf []byte, resChan chan interface{}) error {
	sData := &sessionHttpDataCtx{
		ctx: contextx.ValueOnlyFrom(ctx),
		sessionHttpData: sessionHttpData{
			authType:   kType,
			authId:     kId,
			gatewayId:  gatewayId,
			clientIp:   clientIp,
			sessionId:  sessionId,
			salt:       salt,
			buf:        buf,
			resChannel: resChan,
		},
	}

	select {
	case m.sessionDataChan <- sData:
		return nil
	default:
		logx.WithContext(ctx).Errorf("sessionDataChan full, dropping SessionHttpDataArrived (authKeyId:%d, sessionId:%d)", kId, sessionId)
		return ErrDataChannelFull
	}
}

func (m *MainAuthWrapper) SessionClientClosed(ctx context.Context, kType int, kId int64, gatewayId string, sessionId int64) error {
	cData := &connDataCtx{
		ctx: contextx.ValueOnlyFrom(ctx),
		connData: connData{
			authType:  kType,
			authId:    kId,
			isNew:     false,
			gatewayId: gatewayId,
			sessionId: sessionId,
		},
	}

	select {
	case m.sessionDataChan <- cData:
		return nil
	default:
		logx.WithContext(ctx).Errorf("sessionDataChan full, dropping SessionClientClosed (authKeyId:%d, sessionId:%d)", kId, sessionId)
		return ErrDataChannelFull
	}
}

func (m *MainAuthWrapper) SyncRpcResultDataArrived(ctx context.Context, kId int64, sessionId, clientMsgId int64, data []byte) error {
	rData := &syncRpcResultDataCtx{
		ctx: contextx.ValueOnlyFrom(ctx),
		syncRpcResultData: syncRpcResultData{
			authType:    mtproto.AuthKeyTypeUnknown,
			authId:      kId,
			sessionId:   sessionId,
			clientMsgId: clientMsgId,
			data:        data,
		},
	}

	select {
	case m.sessionDataChan <- rData:
		return nil
	default:
		logx.WithContext(ctx).Errorf("sessionDataChan full, dropping SyncRpcResultDataArrived (authKeyId:%d, sessionId:%d)", kId, sessionId)
		return ErrDataChannelFull
	}
}

func (m *MainAuthWrapper) SyncSessionDataArrived(ctx context.Context, kId int64, sessionId int64, updates *mtproto.Updates) error {
	sData := &syncSessionDataCtx{
		ctx: contextx.ValueOnlyFrom(ctx),
		syncSessionData: syncSessionData{
			authType:  mtproto.AuthKeyTypeUnknown,
			authId:    kId,
			sessionId: sessionId,
			data:      &messageData{obj: updates},
		},
	}

	select {
	case m.sessionDataChan <- sData:
		return nil
	default:
		logx.WithContext(ctx).Errorf("sessionDataChan full, dropping SyncSessionDataArrived (authKeyId:%d, sessionId:%d)", kId, sessionId)
		return ErrDataChannelFull
	}
}

func (m *MainAuthWrapper) SyncDataArrived(ctx context.Context, needAndroidPush bool, updates *mtproto.Updates) error {
	sData := &syncDataCtx{
		ctx: contextx.ValueOnlyFrom(ctx),
		syncData: syncData{
			needAndroidPush: needAndroidPush,
			data:            &messageData{obj: updates},
		},
	}

	select {
	case m.sessionDataChan <- sData:
		return nil
	default:
		logx.WithContext(ctx).Errorf("sessionDataChan full, dropping SyncDataArrived (authKeyId:%d)", m.authKeyId)
		return ErrDataChannelFull
	}
}

func (m *MainAuthWrapper) onSessionNew(ctx context.Context, connMsg *connData) {
	sList := m.getSessionList(connMsg.authType)

	if sList.authId == 0 {
		m.resetAuth(connMsg.authType, connMsg.authId)
	} else if sList.authId != connMsg.authId {
		m.resetAuth(connMsg.authType, connMsg.authId)
	}

	sess, ok := sList.sessions[connMsg.sessionId]
	if !ok {
		logx.WithContext(ctx).Infof("onSessionNew - newSession(%d), conn: %s", m.authKeyId, connMsg)
		sess = newSession(connMsg.sessionId, sList)
		sList.sessions[connMsg.sessionId] = sess
	} else {
		sess.sessionState = kSessionStateNew
		logx.WithContext(ctx).Infof("onSessionNew - session(%d) found, conn: %s", m.authKeyId, connMsg)
	}

	sess.onSessionConnNew(ctx, connMsg.gatewayId)
}

func (m *MainAuthWrapper) onSessionData(ctx context.Context, sessionMsg *sessionData) {
	sList := m.getSessionList(sessionMsg.authType)

	if sList.authId == 0 {
		m.resetAuth(sessionMsg.authType, sessionMsg.authId)
	} else if sList.authId != sessionMsg.authId {
		m.resetAuth(sessionMsg.authType, sessionMsg.authId)
	}

	message2 := new(mtproto.TLMessage2)
	dBuf := mtproto.GetDecodeBuf(sessionMsg.buf)
	err := message2.Decode(dBuf)
	mtproto.PutDecodeBuf(dBuf)
	if err != nil {
		// TODO(@benqi): close frontend conn??
		logx.WithContext(ctx).Errorf("onSessionData - error: {%s}, data: {sessions: %s, gate_id: %d}", err, m, sessionMsg.gatewayId)
		return
	}

	// TODO(@benqi): load onNew
	if sList.cacheSalt == nil {
		sList.cacheSalt, sList.cacheLastSalt, _ = m.cb.Dao.GetOrFetchNewSalt(ctx, sList.authId)
	} else {
		if int32(time.Now().Unix()) >= sList.cacheSalt.GetValidUntil() {
			sList.cacheSalt, sList.cacheLastSalt, _ = m.cb.Dao.GetOrFetchNewSalt(ctx, sList.authId)
		}
	}

	if sList.cacheSalt == nil {
		logx.WithContext(ctx).Infof("onSessionData - getOrFetchNewSalt nil error, data: {sessions: %s, conn_id: %s}", m, sessionMsg.gatewayId)
		return
	}

	sess, ok := sList.sessions[sessionMsg.sessionId]
	if !ok {
		sess = newSession(sessionMsg.sessionId, sList)
		sList.sessions[sessionMsg.sessionId] = sess
	}

	sess.onSessionConnNew(ctx, sessionMsg.gatewayId)
	sess.onSessionMessageData(ctx, sessionMsg.gatewayId, sessionMsg.clientIp, sessionMsg.salt, message2)
}

func (m *MainAuthWrapper) onSessionHttpData(ctx context.Context, sessionMsg *sessionHttpData) {
	sList := m.getSessionList(sessionMsg.authType)

	if sList.authId == 0 {
		m.resetAuth(sessionMsg.authType, sessionMsg.authId)
	} else if sList.authId != sessionMsg.authId {
		m.resetAuth(sessionMsg.authType, sessionMsg.authId)
	}

	message2 := new(mtproto.TLMessage2)
	dBuf := mtproto.GetDecodeBuf(sessionMsg.buf)
	err := message2.Decode(dBuf)
	mtproto.PutDecodeBuf(dBuf)
	if err != nil {
		// TODO(@benqi): close frontend conn??
		logx.WithContext(ctx).Errorf("onSessionHttpData - error: {%s}, data: {sessions: %s, gate_id: %s}", err, m, sessionMsg.gatewayId)
		return
	}

	// Load or refresh salt.
	if sList.cacheSalt == nil {
		sList.cacheSalt, sList.cacheLastSalt, _ = m.cb.Dao.GetOrFetchNewSalt(ctx, sList.authId)
	} else if int32(time.Now().Unix()) >= sList.cacheSalt.GetValidUntil() {
		sList.cacheSalt, sList.cacheLastSalt, _ = m.cb.Dao.GetOrFetchNewSalt(ctx, sList.authId)
	}

	if sList.cacheSalt == nil {
		logx.WithContext(ctx).Infof("onSessionHttpData - getOrFetchNewSalt nil error, data: {sessions: %s, conn_id: %s}", m, sessionMsg.gatewayId)
		return
	}

	sess, ok := sList.sessions[sessionMsg.sessionId]
	if !ok {
		sess = newSession(sessionMsg.sessionId, sList)
		sList.sessions[sessionMsg.sessionId] = sess
	}

	sess.isHttp = true
	sess.httpQueue.Push(sessionMsg.resChannel)
	sess.onSessionConnNew(ctx, sessionMsg.gatewayId)
	sess.onSessionMessageData(ctx, sessionMsg.gatewayId, sessionMsg.clientIp, sessionMsg.salt, message2)
}

func (m *MainAuthWrapper) onSessionClosed(ctx context.Context, connMsg *connData) {
	sList := m.getSessionList(connMsg.authType)

	if sess, ok := sList.sessions[connMsg.sessionId]; !ok {
		logx.WithContext(ctx).Errorf("onSessionClosed - session conn closed -  conn: %s", connMsg)
	} else {
		logx.WithContext(ctx).Infof("onSessionClosed - conn: %s, sess: %s", connMsg, sess)
		sess.onSessionConnClose(ctx, connMsg.gatewayId)
	}
}

func (m *MainAuthWrapper) onSyncRpcResultData(ctx context.Context, syncMsg *syncRpcResultData) {
	logx.WithContext(ctx).Infof("onSyncRpcResultData - receive data: {sess: %s}, data: {auth_id: %d, session_id: %d, client_msg_id: %d}",
		m,
		syncMsg.authId,
		syncMsg.sessionId,
		syncMsg.clientMsgId)

	var (
		sess *session
	)
	sess, _ = m.mainAuth.sessions[syncMsg.sessionId]
	if sess == nil {
		sess, _ = m.tempAuth.sessions[syncMsg.sessionId]
	}
	if sess == nil {
		sess, _ = m.mediaTempAuth.sessions[syncMsg.sessionId]
	}

	if sess != nil {
		sess.onSyncRpcResultData(ctx, syncMsg.clientMsgId, syncMsg.data)
	} else {
		logx.WithContext(ctx).Errorf("onSyncRpcResultData - not found session by sessionId: %d", syncMsg.sessionId)
	}
}

func (m *MainAuthWrapper) onSyncSessionData(ctx context.Context, syncMsg *syncSessionData) {
	logx.WithContext(ctx).Infof("onSyncSessionData - receive data: {sess: %s}",
		m)

	sList := m.getSessionListById(syncMsg.authId)
	if sList == nil {
		logx.WithContext(ctx).Errorf("onSyncRpcResultData - not found sessionList by authId: %d", syncMsg.authId)
		return
	}

	sess, _ := sList.sessions[syncMsg.sessionId]
	if sess != nil {
		sess.onSyncSessionData(ctx, syncMsg.data.obj)
	}
}

func (m *MainAuthWrapper) onSyncData(ctx context.Context, syncMsg *syncData) {
	logx.WithContext(ctx).Info("authSessions - ", reflect.TypeOf(syncMsg.data.obj))

	if upds, ok := syncMsg.data.obj.(*mtproto.Updates); ok {
		if upds.PredicateName == mtproto.Predicate_updateAccountResetAuthorization {
			logx.WithContext(ctx).Info("recv updateAccountResetAuthorization - ", reflect.TypeOf(syncMsg.data.obj))
			if m.AuthUserId != upds.GetUserId() {
				logx.WithContext(ctx).Errorf("updateAccountResetAuthorization for user %d, not %d", upds.GetUserId(), m.AuthUserId)
			}
			// m.cb.Dao.PutCacheUserId(context.Background(), m.authKeyId, 0)
			// m.cb.DeleteByAuthKeyId(m.authKeyId)
			m.changeAuthState(ctx, mtproto.AuthStateDeleted, 0)
			// m.AuthUserId = 0
			return
		}
	}

	if m.mainUpdatesSession != nil {
		m.mainUpdatesSession.onSyncData(ctx, syncMsg.data.obj)
	}

	if syncMsg.needAndroidPush && m.androidPushSession != nil {
		m.androidPushSession.onSyncData(ctx, nil)
	}
}

func doRpcRequest(ctx context.Context, dao *dao.Dao, md *metadata.RpcMetadata, request *rpcApiMessage) {
	var (
		err       error
		rpcResult mtproto.TLObject
	)

	// TODO(@benqi): change state.
	switch request.reqMsg.(type) {
	case *mtproto.TLAuthBindTempAuthKey:
		r := request.reqMsg.(*mtproto.TLAuthBindTempAuthKey)
		// authsession checks the binding message against the connection the
		// request arrived on, which md describes: AuthId is the key the
		// request was encrypted with, SessionId and ClientMsgId are its
		// session and msg_id.
		rpcResult, err = dao.AuthsessionClient.AuthsessionBindTempAuthKey(
			withRpcMetadata(ctx, md),
			&authsession.TLAuthsessionBindTempAuthKey{
				PermAuthKeyId:    r.PermAuthKeyId,
				Nonce:            r.Nonce,
				ExpiresAt:        r.ExpiresAt,
				EncryptedMessage: r.EncryptedMessage,
			})
	default:
		rpcResult, err = dao.InvokeContext(ctx, md, request.reqMsg)
	}

	reply := &mtproto.TLRpcResult{
		ReqMsgId: request.reqMsgId,
		Result:   nil,
	}

	if err != nil {
		logx.WithContext(ctx).Error(err.Error())
		reply.Result = mtproto.NewRpcError(err)
	} else {
		logx.WithContext(ctx).Infof("invokeRpcRequest - rpc_result: {%s}", reflect.TypeOf(rpcResult))
		reply.Result = rpcResult
	}

	request.rpcResult = reply
}

// withRpcMetadata returns ctx carrying md the way service clients expect it:
// they forward the incoming rpc metadata of ctx to the outgoing call.
func withRpcMetadata(ctx context.Context, md *metadata.RpcMetadata) context.Context {
	outCtx, err := metadata.RpcMetadataToOutgoing(ctx, md)
	if err != nil {
		logx.WithContext(ctx).Errorf("withRpcMetadata - error: %v", err)
		return ctx
	}
	outMD, _ := grpcmetadata.FromOutgoingContext(outCtx)
	return grpcmetadata.NewIncomingContext(ctx, outMD)
}

// rpcFloodWait takes one request of the key from its token bucket at now and
// returns 0, or, when the key is over its limit, the seconds the client must
// wait (FLOOD_WAIT_X); the request is then not counted.
func (m *MainAuthWrapper) rpcFloodWait(now time.Time) int32 {
	if m.rpcLimiter == nil {
		return 0
	}
	r := m.rpcLimiter.ReserveN(now, 1)
	if !r.OK() {
		return 1
	}
	delay := r.DelayFrom(now)
	if delay <= 0 {
		return 0
	}
	r.CancelAt(now)
	return int32(math.Ceil(delay.Seconds()))
}
