/*
 * Created from 'scheme.tl' by 'mtprotoc'
 *
 * Copyright (c) 2021-present,  Teamgram Studio (https://teamgram.io).
 *  All rights reserved.
 *
 * Author: teamgramio (teamgram.io@gmail.com)
 */

package dao

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/teamgram/marmota/pkg/stores/sqlc"
	"github.com/teamgram/marmota/pkg/stores/sqlx"
	"github.com/teamgram/proto/mtproto"
	sync_client "github.com/teamgram/teamgram-server/app/messenger/sync/client"
	"github.com/teamgram/teamgram-server/app/service/biz/dialog/dialog"
	"github.com/teamgram/teamgram-server/app/service/biz/dialog/internal/config"
	"github.com/teamgram/teamgram-server/pkg/outbox"
	"github.com/teamgram/teamgram-server/pkg/userbox"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/cache"
)

type Dao struct {
	*Mysql
	sqlc.CachedConn
	// BoxDB is the pool of box transactions (pkg/userbox): the *sql.DB of
	// Mysql. A change of several dialog rows of a user goes through RunBox,
	// so it locks the user's box first, as msg does (ADR 0011, p. 3).
	BoxDB *sql.DB
	// Topics of the events.
	Topics config.Topics
}

func New(c config.Config) (dao *Dao) {
	db := sqlx.NewMySQL(&c.Mysql)
	boxDB, err := userbox.Open(c.Mysql.DSN)
	if err != nil {
		panic(err)
	}
	if err = registerTopics(c.Topics); err != nil {
		panic(err)
	}
	return &Dao{
		Mysql:      newMysqlDao(db),
		CachedConn: sqlc.NewConn(db, c.Cache, cache.WithExpiry(userbox.CacheExpiry)),
		BoxDB:      boxDB,
		Topics:     c.Topics,
	}
}

// registerTopics declares the topic of the service's events, the pushes of
// updates with seq (outbox.Register).
func registerTopics(t config.Topics) error {
	if t.Sync == "" {
		return fmt.Errorf("dialog: Topics.Sync is required")
	}
	return outbox.Register(outbox.Topics{Push: []string{t.Sync}})
}

// RunBox changes userId's dialog rows in one box transaction (userbox.Run).
// rowKeys are deleted from the cache before the transaction, and again with
// the keys fn added after commit. A failed deletion is logged and tried
// again in the background by the cache (go-zero DelCtx); an entry whose
// deletion was lost lives no longer than userbox.CacheExpiry. The readers of
// these keys take them leased (ADR 0021). The relays of the process are
// woken when the transaction wrote events (the pushes of updates with seq,
// ADR 0020).
func (d *Dao) RunBox(ctx context.Context, userId int64, rowKeys []string, fn func(b *userbox.Box) error) error {
	d.deleteCache(ctx, rowKeys)
	res, err := userbox.Run(ctx, d.BoxDB, userId, fn)
	if err != nil {
		return err
	}
	if res.Emitted > 0 {
		outbox.Notify()
	}
	d.deleteCache(ctx, append(rowKeys, res.CacheKeys...))
	return nil
}

// EmitSeqUpdate journals u with the next seq of b's account and pushes it to
// every device of the account (sync_client.EmitSeqUpdate, ADR 0020). users
// and chats are what u refers to, as the account sees them.
func (d *Dao) EmitSeqUpdate(b *userbox.Box, u *mtproto.Update, users []*mtproto.User, chats []*mtproto.Chat) error {
	return sync_client.EmitSeqUpdate(b, d.Topics.Sync, u, users, chats)
}

func (d *Dao) deleteCache(ctx context.Context, keys []string) {
	if len(keys) == 0 {
		return
	}
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dialog.CacheTimeout)
	defer cancel()
	if err := d.CachedConn.DelCache(cctx, keys...); err != nil {
		logx.WithContext(ctx).Errorf("dialog: delete %d cache keys: %v", len(keys), err)
	}
}
