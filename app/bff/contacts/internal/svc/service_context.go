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
	"time"

	"github.com/teamgram/teamgram-server/app/bff/contacts/internal/config"
	"github.com/teamgram/teamgram-server/app/bff/contacts/internal/dao"
	"github.com/teamgram/teamgram-server/app/bff/contacts/plugin"
	"github.com/teamgram/teamgram-server/pkg/listening"
)

// Listening is told that who sees what a user listens to changed
// (listening.Store).
type Listening interface {
	RuleChanged(ctx context.Context, userId int64, now time.Time) error
}

type ServiceContext struct {
	Config config.Config
	*dao.Dao
	Plugin plugin.ContactsPlugin
	// Stories is the blocklist of stories (task 084); nil where the
	// stories are not served.
	Stories plugin.StoriesBlocklist
	// Listening hides from each other what two users listen to once one
	// blocks the other (task 140).
	Listening Listening
}

func NewServiceContext(c config.Config, plugin plugin.ContactsPlugin) *ServiceContext {
	return &ServiceContext{
		Config:    c,
		Dao:       dao.New(c),
		Plugin:    plugin,
		Listening: listening.MustNewStore(c.KV),
	}
}
