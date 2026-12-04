// Copyright 2024 Teamgram Authors
//  All rights reserved.
//
// Author: Benqi (wubenqi@gmail.com)
//

package dao

import (
	"context"

	"github.com/teamgram/teamgram-server/app/service/biz/user/user"
	"github.com/teamgram/teamgram-server/pkg/phonenumber"

	"github.com/zeromicro/go-zero/core/logx"

	"github.com/teamgram/proto/mtproto"
)

func (d *Dao) UsernameResolveUsername(ctx context.Context, in *user.TLUserResolveUsername) (*mtproto.Peer, error) {
	return d.UserClient.UserResolveUsername(ctx, in)
}

func (d *Dao) GetWebpagePreview(ctx context.Context, url string) (*mtproto.WebPage, error) {
	return nil, mtproto.ErrMethodNotImpl
}

// UserPhoneRegion returns the region of the user's phone number, "" for a
// user without one or on an error.
func (d *Dao) UserPhoneRegion(ctx context.Context, userId int64) string {
	u, err := d.UserClient.UserGetImmutableUser(ctx, &user.TLUserGetImmutableUser{Id: userId})
	if err != nil {
		logx.WithContext(ctx).Errorf("msg: the phone region of user %d: %v", userId, err)
		return ""
	}
	return phonenumber.RegionOf(u.GetUser().GetPhone())
}
