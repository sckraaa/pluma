// Copyright 2022 Teamgram Authors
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
//
// Author: teamgramio (teamgram.io@gmail.com)
//

package svc

import (
	"context"

	"github.com/teamgram/marmota/pkg/stores/sqlx"
	"github.com/teamgram/teamgram-server/app/bff/authorization/internal/config"
	"github.com/teamgram/teamgram-server/app/bff/authorization/internal/dao"
	"github.com/teamgram/teamgram-server/app/bff/authorization/internal/logic"
	"github.com/teamgram/teamgram-server/app/bff/authorization/newlogin"
	"github.com/teamgram/teamgram-server/app/bff/authorization/plugin"
	"github.com/teamgram/teamgram-server/pkg/apiapp"
	"github.com/teamgram/teamgram-server/pkg/botkeys"
	"github.com/teamgram/teamgram-server/pkg/botstore"
	"github.com/teamgram/teamgram-server/pkg/logincode"
	"github.com/teamgram/teamgram-server/pkg/moderation"
	"github.com/teamgram/teamgram-server/pkg/pushdevices"
	"github.com/teamgram/teamgram-server/pkg/twofa"

	"github.com/zeromicro/go-zero/core/logx"
)

type ServiceContext struct {
	Config config.Config
	*dao.Dao
	*logic.AuthLogic
	Twofa  *twofa.Service
	Plugin plugin.AuthorizationPlugin
	// PushDevices: auth.logOut removes the devices of the authorization
	// (task 009); no secrets are read here.
	PushDevices pushdevices.Store
	// Bots finds the bot of a token (auth.importBotAuthorization, task 070).
	Bots *botstore.Store
	// BotKeys stores the keys of a bot's token at its login (task 106,
	// ADR 0068, p. 3); it stores nothing without BOT_SECRET_ENCRYPTION_KEY.
	BotKeys *botkeys.Store
	// NewLogin tells the other sessions about a login (task 019).
	NewLogin newlogin.Notifier
	// Moderation answers whether a phone is banned (task 025).
	Moderation PhoneBans
	// ApiApps are the applications that may log in (task 124).
	ApiApps *apiapp.List
}

// PhoneBans tells whether the account of a phone is banned (pkg/moderation).
type PhoneBans interface {
	PhoneBanned(ctx context.Context, phone string) (bool, error)
}

func NewServiceContext(c config.Config, plugin plugin.AuthorizationPlugin) *ServiceContext {
	d := dao.New(c)
	tf := twofa.MustNewService(c.Mysql, c.KV)
	logx.Must(tf.EnableMail(c.Mail, c.LoginCode.HmacKey))
	// A key that is set but malformed stops bff: the operator meant the
	// keys of bots to be stored.
	botSealer, err := c.BotSecrets.Sealer()
	logx.Must(err)
	// No list of apps stops bff: everyone may log in only by ApiApps.AnyApp.
	apps, err := apiapp.New(c.ApiApps)
	logx.Must(err)
	return &ServiceContext{
		Config:      c,
		Dao:         d,
		AuthLogic:   logic.NewAuthSignLogic(d, logincode.MustNewService(c.LoginCode, c.Mysql, c.KV)),
		Twofa:       tf,
		Plugin:      plugin,
		PushDevices: pushdevices.NewMySQLStore(sqlx.NewMySQL(&c.Mysql), nil),
		NewLogin: newlogin.Notifier{
			Authsession: d.AuthsessionClient,
			User:        d.UserClient,
			Msg:         d.MsgClient,
		},
		Moderation: moderation.New(sqlx.NewMySQL(&c.Mysql)),
		Bots:       botstore.New(sqlx.NewMySQL(&c.Mysql)),
		BotKeys:    botkeys.NewStore(sqlx.NewMySQL(&c.Mysql), botSealer),
		ApiApps:    apps,
	}
}
