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

package server

import (
	"flag"

	"github.com/teamgram/marmota/pkg/stores/sqlx"
	"github.com/teamgram/proto/mtproto"
	account_helper "github.com/teamgram/teamgram-server/app/bff/account"
	authorization_helper "github.com/teamgram/teamgram-server/app/bff/authorization"
	autodownload_helper "github.com/teamgram/teamgram-server/app/bff/autodownload"
	"github.com/teamgram/teamgram-server/app/bff/bff/internal/config"
	bots_helper "github.com/teamgram/teamgram-server/app/bff/bots"
	business_helper "github.com/teamgram/teamgram-server/app/bff/business"
	catalog_helper "github.com/teamgram/teamgram-server/app/bff/catalog"
	channels_helper "github.com/teamgram/teamgram-server/app/bff/channels"
	chatinvites_helper "github.com/teamgram/teamgram-server/app/bff/chatinvites"
	chats_helper "github.com/teamgram/teamgram-server/app/bff/chats"
	clientmodels_helper "github.com/teamgram/teamgram-server/app/bff/clientmodels"
	configuration_helper "github.com/teamgram/teamgram-server/app/bff/configuration"
	contacts_helper "github.com/teamgram/teamgram-server/app/bff/contacts"
	dialogs_helper "github.com/teamgram/teamgram-server/app/bff/dialogs"
	drafts_helper "github.com/teamgram/teamgram-server/app/bff/drafts"
	feed_helper "github.com/teamgram/teamgram-server/app/bff/feed"
	files_helper "github.com/teamgram/teamgram-server/app/bff/files"
	folders_helper "github.com/teamgram/teamgram-server/app/bff/folders"
	gifs_helper "github.com/teamgram/teamgram-server/app/bff/gifs"
	groupcalls_helper "github.com/teamgram/teamgram-server/app/bff/groupcalls"
	langpackhelper "github.com/teamgram/teamgram-server/app/bff/langpack"
	messages_helper "github.com/teamgram/teamgram-server/app/bff/messages"
	miscellaneous_helper "github.com/teamgram/teamgram-server/app/bff/miscellaneous"
	music_helper "github.com/teamgram/teamgram-server/app/bff/music"
	notification_helper "github.com/teamgram/teamgram-server/app/bff/notification"
	nsfw_helper "github.com/teamgram/teamgram-server/app/bff/nsfw"
	passkeyhelper "github.com/teamgram/teamgram-server/app/bff/passkey"
	passport_helper "github.com/teamgram/teamgram-server/app/bff/passport"
	premium_helper "github.com/teamgram/teamgram-server/app/bff/premium"
	privacysettingshelper "github.com/teamgram/teamgram-server/app/bff/privacysettings"
	qrcode_helper "github.com/teamgram/teamgram-server/app/bff/qrcode"
	reports_helper "github.com/teamgram/teamgram-server/app/bff/reports"
	savedmessagedialogshelper "github.com/teamgram/teamgram-server/app/bff/savedmessagedialogs"
	scheduledmessages_helper "github.com/teamgram/teamgram-server/app/bff/scheduledmessages"
	secretchats_helper "github.com/teamgram/teamgram-server/app/bff/secretchats"
	sponsoredmessages_helper "github.com/teamgram/teamgram-server/app/bff/sponsoredmessages"
	stargifts_helper "github.com/teamgram/teamgram-server/app/bff/stargifts"
	statistics_helper "github.com/teamgram/teamgram-server/app/bff/statistics"
	stories_helper "github.com/teamgram/teamgram-server/app/bff/stories"
	tos_helper "github.com/teamgram/teamgram-server/app/bff/tos"
	transcription_helper "github.com/teamgram/teamgram-server/app/bff/transcription"
	translation_helper "github.com/teamgram/teamgram-server/app/bff/translation"
	twofa_helper "github.com/teamgram/teamgram-server/app/bff/twofa"
	updates_helper "github.com/teamgram/teamgram-server/app/bff/updates"
	userchannelprofileshelper "github.com/teamgram/teamgram-server/app/bff/userchannelprofiles"
	usernames_helper "github.com/teamgram/teamgram-server/app/bff/usernames"
	users_helper "github.com/teamgram/teamgram-server/app/bff/users"
	voipcalls_helper "github.com/teamgram/teamgram-server/app/bff/voipcalls"
	webbrowserhelper "github.com/teamgram/teamgram-server/app/bff/webbrowser"
	webpage_helper "github.com/teamgram/teamgram-server/app/bff/webpage"
	sync_client "github.com/teamgram/teamgram-server/app/messenger/sync/client"
	"github.com/teamgram/teamgram-server/app/service/biz/dialog/dialog"
	"github.com/teamgram/teamgram-server/pkg/appearance"
	"github.com/teamgram/teamgram-server/pkg/conf"
	"github.com/teamgram/teamgram-server/pkg/logincode"
	"github.com/teamgram/teamgram-server/pkg/userbox"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
)

var configFile = flag.String("f", "etc/bff.yaml", "the config file")

type Server struct {
	grpcSrv *zrpc.RpcServer
	calls   *voipcalls_helper.Sweeper // ends the abandoned calls (task 068)
	// groupCalls is the group calls with their collector and the intake of
	// the SFU nodes' events (task 093).
	groupCalls *groupcalls_helper.Module
	stories    *stories_helper.Sweeper // takes the stories out of the feeds (task 084)
	// transcription runs the queue of voice transcription (task 090).
	transcription *transcription_helper.Worker
	// translation runs the queue of the translation engine and the sweep
	// of its cache (task 101).
	translation *translation_helper.Background
	// files runs the pusher and the prober of the CDN (task 102).
	files *files_helper.Module
	// music is the Music section with the worker that tells what a user
	// listens to (task 140).
	music *music_helper.Module
}

func New() *Server {
	return new(Server)
}

func (s *Server) Initialize() error {
	var c config.Config
	conf.MustLoad(*configFile, &c)

	// The config carries secrets from the environment (passwords, keys): never log it whole.
	logx.Infof("loaded config %s", *configFile)

	// dialog methods of biz run box transactions (pkg/userbox): the client
	// deadline must outlive them.
	if err := userbox.CheckRPCTimeout("BizServiceClient.Timeout", c.BizServiceClient.Timeout, dialog.MaxBoxOpTime); err != nil {
		return err
	}
	music, err := c.Music()
	if err != nil {
		return err
	}
	// ctx := svc.NewServiceContext(c)
	// s.grpcSrv = grpc.New(ctx, c.RpcServerConf)

	// Pushes are rows of mq_outbox in bff's database: Kafka is not on the
	// path of a request.
	syncClient := sync_client.OutboxConf{DSN: c.Mysql.DSN, Topic: c.SyncClient.Topic}

	s.grpcSrv = zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		storiesConf := stories_helper.Config{
			RpcServerConf: c.RpcServerConf,
			Mysql:         c.Mysql,
			UserClient:    c.BizServiceClient,
			ChannelClient: c.BizServiceClient,
			MediaClient:   c.MediaClient,
			MsgClient:     c.MsgClient,
			SyncClient:    syncClient,
		}

		// The stories (task 084, ADR 0054): the methods, what the other
		// modules need of them (userFull, the stories a message shares or
		// replies to) and the worker, over one set of connections.
		storiesModule := stories_helper.New(storiesConf)
		userStories := storiesModule.UserStories

		// voipcalls_helper: phone.* of one-to-one calls (task 068).
		callsConf := voipcalls_helper.Config{
			RpcServerConf: c.RpcServerConf,
			Mysql:         c.Mysql,
			Calls:         c.Calls,
			UserClient:    c.BizServiceClient,
			MsgClient:     c.MsgClient,
			StatusClient:  c.StatusClient,
			SyncClient:    syncClient,
		}
		mtproto.RegisterRPCVoipCallsServer(grpcServer, voipcalls_helper.New(callsConf))
		s.calls = voipcalls_helper.StartSweeper(callsConf)

		// groupcalls_helper: phone.* of the group calls of chats and
		// channels (task 093, ADR 0059) and the chain of their end-to-end
		// encryption, RPCConferenceCalls (task 094, ADR 0060); the media
		// are the SFU's.
		s.groupCalls = groupcalls_helper.New(groupcalls_helper.Config{
			RpcServerConf: c.RpcServerConf,
			Mysql:         c.Mysql,
			GroupCalls:    c.GroupCalls,
			UserClient:    c.BizServiceClient,
			ChatClient:    c.BizServiceClient,
			ChannelClient: c.BizServiceClient,
			MsgClient:     c.MsgClient,
			SyncClient:    syncClient,
			MessageClient: c.BizServiceClient,
			// GroupCalls.Routes by the country of the address.
			AuthsessionClient: c.AuthSessionClient,
		})
		mtproto.RegisterRPCGroupCallsServer(grpcServer, s.groupCalls)
		mtproto.RegisterRPCConferenceCallsServer(grpcServer, s.groupCalls)

		// bots_helper: the methods of bot accounts (task 070, ADR 0043).
		bots := bots_helper.New(bots_helper.Config{
			RpcServerConf: c.RpcServerConf,
			Mysql:         c.Mysql,
			KV:            c.KV,
			SyncClient:    syncClient,
			UserClient:    c.BizServiceClient,
			MessageClient: c.BizServiceClient,
			ChatClient:    c.BizServiceClient,
			ChannelClient: c.BizServiceClient,
			DialogClient:  c.BizServiceClient,
			MediaClient:   c.MediaClient,
			MsgClient:     c.MsgClient,
			DfsClient:     c.DfsClient,
			WebFileKey:    c.WebFile.HMACKey,
			InlineBots:    c.InlineBots,
			WebFetch:      c.WebFetch,
			WebApp:        c.WebApp,
			BotSecrets:    c.BotSecrets,
			Avatars:       c.Avatars,

			// pluma: task 106. The session and the region of a login on a site.
			AuthsessionClient: c.AuthSessionClient,
		})
		mtproto.RegisterRPCBotsServer(grpcServer, bots)
		mtproto.RegisterRPCBotMenuButtonServer(grpcServer, bots)
		// pluma: task 098. The attachment menu and the dice game.
		mtproto.RegisterRPCBotMenuServer(grpcServer, bots)
		mtproto.RegisterRPCGamesServer(grpcServer, bots)
		mtproto.RegisterRPCInlineBotServer(grpcServer, bots)
		mtproto.RegisterRPCDeepLinksServer(grpcServer, bots)
		// pluma: task 106. Logins on sites through bots and the sites logged
		// in on.
		mtproto.RegisterRPCSeamlessServer(grpcServer, bots)
		// pluma: task 106. The mini apps of bots.
		mtproto.RegisterRPCMiniBotAppsServer(grpcServer, bots)
		mtproto.RegisterRPCMainMiniBotAppsServer(grpcServer, bots)
		// pluma: task 106. The messages bots prepare for their mini apps.
		mtproto.RegisterRPCPreparedInlineMessagesServer(grpcServer, bots)
		// pluma: task 106. The widgets of bot messages.
		mtproto.RegisterRPCBotWidgetsServer(grpcServer, bots)

		// reports_helper: the moderation queue (task 025, ADR 0040).
		mtproto.RegisterRPCReportsServer(
			grpcServer,
			reports_helper.New(reports_helper.Config{
				RpcServerConf: c.RpcServerConf,
				Mysql:         c.Mysql,
				UserClient:    c.BizServiceClient,
				MessageClient: c.BizServiceClient,
				ChannelClient: c.BizServiceClient,
				ChatClient:    c.BizServiceClient,
				MediaClient:   c.MediaClient,
			}))

		// secretchats_helper: secret chats (task 069).
		mtproto.RegisterRPCSecretChatsServer(
			grpcServer,
			secretchats_helper.New(secretchats_helper.Config{
				RpcServerConf: c.RpcServerConf,
				Mysql:         c.Mysql,
				UserClient:    c.BizServiceClient,
				DfsClient:     c.DfsClient,
				SyncClient:    syncClient,
			}))

		// tos_helper
		mtproto.RegisterRPCTosServer(
			grpcServer,
			tos_helper.New(tos_helper.Config{
				RpcServerConf: c.RpcServerConf,
			}))

		// configuration_helper: also the promo data, the suggestions of the
		// account.
		configuration := configuration_helper.New(configuration_helper.Config{
			RpcServerConf:       c.RpcServerConf,
			Mysql:               c.Mysql,
			UserClient:          c.BizServiceClient,
			AuthsessionClient:   c.AuthSessionClient,
			MediaClient:         c.MediaClient,
			ReleasesURL:         c.ReleasesURL,
			ReleasesRoutes:      c.ReleasesRoutes,
			ReleasesFilesURL:    c.ReleasesFilesURL,
			ReleasesFilesRoutes: c.ReleasesFilesRoutes,
			IOSUpdate:           c.IOSUpdate,
			Translate:           c.Translate,
			GifSearch:           c.InlineBots.GifSearch(),
			Maps:                c.Maps,
			Edge:                c.Edge,
			Probe:               c.Probe,
			MusicRadioCredit:    c.MusicRadioCredit,
			Music:               music,
		})
		mtproto.RegisterRPCConfigurationServer(grpcServer, configuration)
		mtproto.RegisterRPCPromoDataServer(grpcServer, configuration)

		// langpackhelper: the language packs of the clients (task 021).
		mtproto.RegisterRPCLangpackServer(
			grpcServer,
			langpackhelper.New(langpackhelper.Config{
				RpcServerConf: c.RpcServerConf,
				Mysql:         c.Mysql,
			}))

		// qrcode_helper
		mtproto.RegisterRPCQrCodeServer(
			grpcServer,
			qrcode_helper.New(
				qrcode_helper.Config{
					RpcServerConf:     c.RpcServerConf,
					KV:                c.KV,
					Mysql:             c.Mysql,
					UserClient:        c.BizServiceClient,
					AuthSessionClient: c.AuthSessionClient,
					SyncClient:        syncClient,
					MsgClient:         c.MsgClient,
					ApiApps:           c.ApiApps,
				}))

		// miscellaneous_helper
		mtproto.RegisterRPCMiscellaneousServer(
			grpcServer,
			miscellaneous_helper.New(miscellaneous_helper.Config{
				RpcServerConf: c.RpcServerConf,
			}))

		// authorization_helper
		mtproto.RegisterRPCAuthorizationServer(
			grpcServer,
			authorization_helper.New(
				authorization_helper.Config{
					RpcServerConf:     c.RpcServerConf,
					KV:                c.KV,
					Mysql:             c.Mysql,
					LoginCode:         c.LoginCode,
					ApiApps:           c.ApiApps,
					Mail:              c.Mail,
					UserClient:        c.BizServiceClient,
					AuthsessionClient: c.AuthSessionClient,
					ChatClient:        c.BizServiceClient,
					StatusClient:      c.StatusClient,
					SyncClient:        syncClient,
					MsgClient:         c.MsgClient,
					BotSecrets:        c.BotSecrets,
				},
				nil))

		// premium_helper
		mtproto.RegisterRPCPremiumServer(
			grpcServer,
			premium_helper.New(premium_helper.Config{
				RpcServerConf: c.RpcServerConf,
			}))

		// scheduledmessages_helper (task 061)
		mtproto.RegisterRPCScheduledMessagesServer(
			grpcServer,
			scheduledmessages_helper.New(scheduledmessages_helper.Config{
				RpcServerConf: c.RpcServerConf,
				MsgClient:     c.MsgClient,
			}))

		// chatinvites_helper
		mtproto.RegisterRPCChatInvitesServer(
			grpcServer,
			chatinvites_helper.New(chatinvites_helper.Config{
				RpcServerConf: c.RpcServerConf,
				UserClient:    c.BizServiceClient,
				ChatClient:    c.BizServiceClient,
				MsgClient:     c.MsgClient,
				SyncClient:    syncClient,
				ChannelClient: c.BizServiceClient,
			}))

		// chats_helper
		mtproto.RegisterRPCChatsServer(
			grpcServer,
			chats_helper.New(chats_helper.Config{
				RpcServerConf:     c.RpcServerConf,
				KV:                c.KV,
				Mysql:             c.Mysql,
				UserClient:        c.BizServiceClient,
				ChatClient:        c.BizServiceClient,
				MsgClient:         c.MsgClient,
				DialogClient:      c.BizServiceClient,
				SyncClient:        syncClient,
				MediaClient:       c.MediaClient,
				AuthsessionClient: c.AuthSessionClient,
				IdgenClient:       c.IdgenClient,
				MessageClient:     c.BizServiceClient,
				ChannelClient:     c.BizServiceClient,
			}))

		// files_helper
		// The HTTPS CDN of large files (task 107) decides the redirects
		// of upload.getFile by the initConnection params of the client, and
		// runs its origin, the preparation of the files and the checks of
		// the deliveries beside the methods; Destroy stops them.
		s.files = files_helper.New(files_helper.Config{
			RpcServerConf:     c.RpcServerConf,
			Mysql:             c.Mysql,
			DfsClient:         c.DfsClient,
			UserClient:        c.BizServiceClient,
			MediaClient:       c.MediaClient,
			AuthsessionClient: c.AuthSessionClient,
			WebFile:           c.WebFile,
			WebFetch:          c.WebFetch,
			KV:                c.KV,
			Maps:              c.Maps,
			Cdn:               c.Cdn,
			MusicFileKey:      c.MusicFileKey,
		}, catalog_helper.SetThumbFiles(c.Mysql, c.MediaClient), nil) // the thumbnails of the sets users make (task 084)
		mtproto.RegisterRPCFilesServer(grpcServer, s.files)

		// passport_helper
		mtproto.RegisterRPCPassportServer(
			grpcServer,
			passport_helper.New(passport_helper.Config{
				RpcServerConf:     c.RpcServerConf,
				AuthsessionClient: c.AuthSessionClient,
				UserClient:        c.BizServiceClient,
			}))

		// updates_helper
		mtproto.RegisterRPCUpdatesServer(
			grpcServer,
			updates_helper.New(updates_helper.Config{
				RpcServerConf:     c.RpcServerConf,
				Mysql:             c.Mysql,
				UpdatesClient:     c.BizServiceClient,
				UserClient:        c.BizServiceClient,
				ChatClient:        c.BizServiceClient,
				ChannelClient:     c.BizServiceClient,
				DialogClient:      c.BizServiceClient,
				AuthsessionClient: c.AuthSessionClient,
			}))

		// contacts_helper
		contacts := contacts_helper.New(
			contacts_helper.Config{
				RpcServerConf: c.RpcServerConf,
				UserClient:    c.BizServiceClient,
				ChatClient:    c.BizServiceClient,
				SyncClient:    syncClient,
				ChannelClient: c.BizServiceClient,
				Mysql:         c.Mysql,
				KV:            c.KV,
			},
			nil,
			// The blocklist of stories (task 084).
			userStories)
		mtproto.RegisterRPCContactsServer(grpcServer, contacts)
		// The temporary links to a profile (task 084).
		mtproto.RegisterRPCProfileLinksServer(grpcServer, contacts)

		// dialogs_helper
		mtproto.RegisterRPCDialogsServer(
			grpcServer,
			dialogs_helper.New(dialogs_helper.Config{
				RpcServerConf: c.RpcServerConf,
				UpdatesClient: c.BizServiceClient,
				UserClient:    c.BizServiceClient,
				ChatClient:    c.BizServiceClient,
				DialogClient:  c.BizServiceClient,
				SyncClient:    syncClient,
				MessageClient: c.BizServiceClient,
				ChannelClient: c.BizServiceClient,
				MsgClient:     c.MsgClient,
				Mysql:         c.Mysql,
			}, nil))

		// folders_helper: the folders of chats and their tags.
		folders := folders_helper.New(folders_helper.Config{
			RpcServerConf: c.RpcServerConf,
			DialogClient:  c.BizServiceClient,
			UserClient:    c.BizServiceClient,
			ChatClient:    c.BizServiceClient,
			SyncClient:    syncClient,
			MsgClient:     c.MsgClient,
			ChannelClient: c.BizServiceClient,
		})
		mtproto.RegisterRPCFoldersServer(grpcServer, folders)
		mtproto.RegisterRPCFolderTagsServer(grpcServer, folders)

		// webpage_helper: the cards of links (task 023).
		mtproto.RegisterRPCWebPageServer(
			grpcServer,
			webpage_helper.New(webpage_helper.Config{
				RpcServerConf: c.RpcServerConf,
				Mysql:         c.Mysql,
				DfsClient:     c.DfsClient,
				MediaClient:   c.MediaClient,
			}))

		// catalog_helper: the catalog imported from Telegram (task 024):
		// reactions, stickers, emoji, colors, themes, wallpapers.
		catalog := catalog_helper.New(catalog_helper.Config{
			RpcServerConf: c.RpcServerConf,
			Mysql:         c.Mysql,
			MediaClient:   c.MediaClient,
			DfsClient:     c.DfsClient,
			TelegramBot:   c.TelegramBot,
			SyncTopic:     c.SyncClient.Topic,
			MsgClient:     c.MsgClient,
			MessageClient: c.BizServiceClient,
			UserClient:    c.BizServiceClient,
			ChatClient:    c.BizServiceClient,
			ChannelClient: c.BizServiceClient,
			DialogClient:  c.BizServiceClient,
		})
		mtproto.RegisterRPCReactionsServer(grpcServer, catalog)
		mtproto.RegisterRPCStickersServer(grpcServer, catalog)
		mtproto.RegisterRPCCustomEmojisServer(grpcServer, catalog)
		mtproto.RegisterRPCEmojiServer(grpcServer, catalog)
		mtproto.RegisterRPCEmojiCategoriesServer(grpcServer, catalog)
		mtproto.RegisterRPCEmojiStatusServer(grpcServer, catalog)
		mtproto.RegisterRPCAccentColorsServer(grpcServer, catalog)
		mtproto.RegisterRPCRingtoneServer(grpcServer, catalog)
		mtproto.RegisterRPCThemesServer(grpcServer, catalog)
		mtproto.RegisterRPCWallpapersServer(grpcServer, catalog)
		mtproto.RegisterRPCTimezonesServer(grpcServer, catalog)
		mtproto.RegisterRPCMessageEffectsServer(grpcServer, catalog)
		mtproto.RegisterRPCSavedMessageTagsServer(grpcServer, catalog)

		// channels_helper: channels and supergroups (ADR 0034); the methods
		// not served yet answer ERR_ENTERPRISE_IS_BLOCKED.
		// The same module serves the boosts of channels (RPCBoosts).
		channels := channels_helper.New(channels_helper.Config{
			RpcServerConf: c.RpcServerConf,
			KV:            c.KV,
			Mysql:         c.Mysql,
			MediaClient:   c.MediaClient,
			ChannelClient: c.BizServiceClient,
			UserClient:    c.BizServiceClient,
			ChatClient:    c.BizServiceClient,
			MsgClient:     c.MsgClient,

			AuthsessionClient: c.AuthSessionClient,
			// can_view_stats and stats_dc of the full channel (task 103):
			// 0 while the statistics are off.
			StatsDc: c.Stats.StatsDc(),
		})
		mtproto.RegisterRPCChannelsServer(grpcServer, channels)
		mtproto.RegisterRPCBoostsServer(grpcServer, channels)
		// channels.getLeftChannels, of the takeout API (task 041).
		mtproto.RegisterRPCTakeoutServer(grpcServer, channels)
		// channels.getChannelRecommendations, similar channels (task 081).
		mtproto.RegisterRPCChannelRecommendationsServer(grpcServer, channels)
		// The threads of replies: comments of channel posts (task 048).
		mtproto.RegisterRPCMessageThreadsServer(grpcServer, channels)
		// The forums and topics of supergroups (task 060).
		mtproto.RegisterRPCForumsServer(grpcServer, channels)
		// The antispam of supergroups (task 082). The autotranslation of
		// channels is served here too, but its gRPC service is the
		// translation's (translation_helper below).
		mtproto.RegisterRPCAntiSpamServer(grpcServer, channels)
		// The direct messages of a channel are switched by a method of the
		// paid messages (task 084); the payments themselves are not served.
		mtproto.RegisterRPCPaidMessageServer(grpcServer, channels)

		// stories_helper: the stories of users and channels, and the worker
		// that takes them out of the feeds.
		mtproto.RegisterRPCStoriesServer(grpcServer, storiesModule.Service)
		s.stories = storiesModule.StartSweeper()

		// gifs_helper: the saved GIFs.
		mtproto.RegisterRPCGifsServer(
			grpcServer,
			gifs_helper.New(gifs_helper.Config{
				RpcServerConf: c.RpcServerConf,
				UserClient:    c.BizServiceClient,
				MediaClient:   c.MediaClient,
			}))

		// stargifts_helper: the star gifts (none without payments).
		mtproto.RegisterRPCGiftsServer(
			grpcServer,
			stargifts_helper.New(stargifts_helper.Config{
				RpcServerConf: c.RpcServerConf,
				UserClient:    c.BizServiceClient,
			}))

		// drafts_helper
		mtproto.RegisterRPCDraftsServer(
			grpcServer,
			drafts_helper.New(drafts_helper.Config{
				RpcServerConf: c.RpcServerConf,
				DialogClient:  c.BizServiceClient,
				UserClient:    c.BizServiceClient,
				SyncClient:    syncClient,
				ChatClient:    c.BizServiceClient,
				ChannelClient: c.BizServiceClient,
				Mysql:         c.Mysql,
			}, nil))

		// autodownload_helper
		mtproto.RegisterRPCAutoDownloadServer(
			grpcServer,
			autodownload_helper.New(autodownload_helper.Config{
				RpcServerConf: c.RpcServerConf,
				Mysql:         c.Mysql,
			}))

		// messages_helper
		messagesService := messages_helper.New(messages_helper.Config{
			RpcServerConf: c.RpcServerConf,
			UserClient:    c.BizServiceClient,
			ChatClient:    c.BizServiceClient,
			MsgClient:     c.MsgClient,
			DialogClient:  c.BizServiceClient,
			IdgenClient:   c.IdgenClient,
			MessageClient: c.BizServiceClient,
			MediaClient:   c.MediaClient,
			UpdatesClient: c.BizServiceClient,
			SyncClient:    syncClient,
			Mysql:         c.Mysql,
			DfsClient:     c.DfsClient,
			ChannelClient: c.BizServiceClient,
			// Only the HMAC key of the login codes (task 098).
			LoginCode: logincode.Config{HmacKey: c.LoginCode.HmacKey},
			KV:        c.KV,
			// What messages carry of the Music section (task 139).
			MusicClient:       c.MusicClient,
			Music:             music,
			AuthsessionClient: c.AuthSessionClient,
		}, nil, userStories)
		mtproto.RegisterRPCMessagesServer(grpcServer, messagesService)
		// pluma: task 062
		mtproto.RegisterRPCPollsServer(grpcServer, messagesService)
		mtproto.RegisterRPCTodoListsServer(grpcServer, messagesService)

		// notification_helper; it answers messages.reportMessagesDelivery of
		// the pushes too (task 009), and the reaction notification settings
		// (task 020).
		notificationService := notification_helper.New(notification_helper.Config{
			RpcServerConf:           c.RpcServerConf,
			UserClient:              c.BizServiceClient,
			ChatClient:              c.BizServiceClient,
			ChannelClient:           c.BizServiceClient,
			SyncClient:              syncClient,
			Mysql:                   c.Mysql,
			PushSecretEncryptionKey: c.PushSecretEncryptionKey,
		})
		mtproto.RegisterRPCNotificationServer(grpcServer, notificationService)
		mtproto.RegisterRPCGatewayVerificationMessagesServer(grpcServer, notificationService)
		mtproto.RegisterRPCReactionNotificationServer(grpcServer, notificationService)

		// users_helper
		mtproto.RegisterRPCUsersServer(
			grpcServer,
			users_helper.New(
				users_helper.Config{
					RpcServerConf: c.RpcServerConf,
					Mysql:         c.Mysql,
					UserClient:    c.BizServiceClient,
					ChatClient:    c.BizServiceClient,
					DialogClient:  c.BizServiceClient,
					MediaClient:   c.MediaClient,
					MsgClient:     c.MsgClient,
				},
				// The stories of userFull (task 084).
				userStories,
				nil,
				appearance.NewStore(sqlx.NewMySQL(&c.Mysql), nil, "")))

		// nsfw_helper
		mtproto.RegisterRPCNsfwServer(
			grpcServer,
			nsfw_helper.New(nsfw_helper.Config{
				RpcServerConf: c.RpcServerConf,
				UserClient:    c.BizServiceClient,
			}))

		// sponsoredmessages_helper
		mtproto.RegisterRPCSponsoredMessagesServer(
			grpcServer,
			sponsoredmessages_helper.New(sponsoredmessages_helper.Config{
				RpcServerConf: c.RpcServerConf,
			}))

		// account_helper
		mtproto.RegisterRPCAccountServer(
			grpcServer,
			account_helper.New(
				account_helper.Config{
					RpcServerConf:     c.RpcServerConf,
					KV:                c.KV,
					Mysql:             c.Mysql,
					LoginCode:         c.LoginCode,
					UserClient:        c.BizServiceClient,
					AuthsessionClient: c.AuthSessionClient,
					ChatClient:        c.BizServiceClient,
					SyncClient:        syncClient,
				},
				nil))

		// twofa_helper: the 2FA password and its settings (task 008), with
		// the recovery email (task 091).
		mtproto.RegisterRPCTwoFaServer(
			grpcServer,
			twofa_helper.New(twofa_helper.Config{
				RpcServerConf:     c.RpcServerConf,
				KV:                c.KV,
				Mysql:             c.Mysql,
				Mail:              c.Mail,
				CodeHmacKey:       c.LoginCode.HmacKey,
				UserClient:        c.BizServiceClient,
				AuthsessionClient: c.AuthSessionClient,
				MsgClient:         c.MsgClient,
			}))

		// usernames_helper
		usernames := usernames_helper.New(usernames_helper.Config{
			RpcServerConf: c.RpcServerConf,
			UserClient:    c.BizServiceClient,
			ChatClient:    c.BizServiceClient,
			SyncClient:    syncClient,
			ChannelClient: c.BizServiceClient,
		}, nil)
		mtproto.RegisterRPCUsernamesServer(grpcServer, usernames)
		// The usernames beside the editable one (task 078).
		mtproto.RegisterRPCFragmentServer(grpcServer, usernames)

		// privacysettingshelper
		mtproto.RegisterRPCPrivacySettingsServer(
			grpcServer,
			privacysettingshelper.New(privacysettingshelper.Config{
				RpcServerConf:     c.RpcServerConf,
				UserClient:        c.BizServiceClient,
				AuthsessionClient: c.AuthSessionClient,
				ChatClient:        c.BizServiceClient,
				DialogClient:      c.BizServiceClient,
				SyncClient:        syncClient,
				KV:                c.KV,
			}))

		// savedmessagedialogshelper
		mtproto.RegisterRPCSavedMessageDialogsServer(
			grpcServer,
			savedmessagedialogshelper.New(savedmessagedialogshelper.Config{
				RpcServerConf: c.RpcServerConf,
				UpdatesClient: c.BizServiceClient,
				UserClient:    c.BizServiceClient,
				ChatClient:    c.BizServiceClient,
				DialogClient:  c.BizServiceClient,
				SyncClient:    syncClient,
				MessageClient: c.BizServiceClient,
				MsgClient:     c.MsgClient,
				ChannelClient: c.BizServiceClient,
			}))

		// userchannelprofileshelper
		mtproto.RegisterRPCUserChannelProfilesServer(
			grpcServer,
			userchannelprofileshelper.New(userchannelprofileshelper.Config{
				RpcServerConf: c.RpcServerConf,
				MediaClient:   c.MediaClient,
				UserClient:    c.BizServiceClient,
				MsgClient:     c.MsgClient,
				SyncClient:    syncClient,
				KV:            c.KV,
				ChannelClient: c.BizServiceClient,
				Mysql:         c.Mysql,
			}))

		mtproto.RegisterRPCPasskeyServer(
			grpcServer,
			passkeyhelper.New(passkeyhelper.Config{
				RpcServerConf: c.RpcServerConf,
			}))

		// business_helper: Telegram Business for every account (task 105,
		// ADR 0067); the methods not served yet answer
		// ERR_ENTERPRISE_IS_BLOCKED.
		business := business_helper.New(business_helper.Config{
			RpcServerConf: c.RpcServerConf,
			Mysql:         c.Mysql,
			UserClient:    c.BizServiceClient,
			MediaClient:   c.MediaClient,
			SyncClient:    syncClient,
			MsgClient:     c.MsgClient,
			InboxTopic:    c.InboxTopic,
		})
		mtproto.RegisterRPCBusinessOpeningHoursServer(grpcServer, business)
		mtproto.RegisterRPCBusinessLocationServer(grpcServer, business)
		mtproto.RegisterRPCBusinessGreetingServer(grpcServer, business)
		mtproto.RegisterRPCBusinessIntroServer(grpcServer, business)
		mtproto.RegisterRPCBusinessChatLinksServer(grpcServer, business)
		mtproto.RegisterRPCBusinessQuickReplyServer(grpcServer, business)
		mtproto.RegisterRPCBusinessConnectedBotsServer(grpcServer, business)

		// webbrowserhelper: the in-app browser settings (task 098).
		mtproto.RegisterRPCWebBrowserServer(
			grpcServer,
			webbrowserhelper.New(webbrowserhelper.Config{
				RpcServerConf: c.RpcServerConf,
				Mysql:         c.Mysql,
				SyncClient:    syncClient,
			}))

		// transcription_helper: the text of voice messages and round
		// videos (task 090, ADR 0056).
		transcription, worker := transcription_helper.New(transcription_helper.Config{
			RpcServerConf: c.RpcServerConf,
			Mysql:         c.Mysql,
			Transcribe:    c.Transcribe,
			MessageClient: c.BizServiceClient,
			ChannelClient: c.BizServiceClient,
			DfsClient:     c.DfsClient,
			SyncTopic:     c.SyncClient.Topic,
		})
		mtproto.RegisterRPCTranscriptionServer(grpcServer, transcription)
		s.transcription = worker

		// translation_helper: the translation of messages with a model of
		// our own (task 101, ADR 0064), and channels.toggleAutotranslation
		// of the channels area, which shares its gRPC service. The form
		// "translate" of messages.composeMessageWithAI is served; the AI
		// editor (aicompose.*) answers ERR_ENTERPRISE_IS_BLOCKED.
		translation, translationBackground := translation_helper.New(translation_helper.Config{
			RpcServerConf: c.RpcServerConf,
			Mysql:         c.Mysql,
			KV:            c.KV,
			Translate:     c.Translate,
			MessageClient: c.BizServiceClient,
			ChannelClient: c.BizServiceClient,
			DialogClient:  c.BizServiceClient,
			UserClient:    c.BizServiceClient,
		}, channels)
		mtproto.RegisterRPCTranslationServer(grpcServer, translation)
		mtproto.RegisterRPCAiComposeToneServer(grpcServer, translation)
		s.translation = translationBackground

		// feed_helper: the News feed, which is off (task 121).
		mtproto.RegisterRPCFeedServer(grpcServer, feed_helper.New())

		// music_helper: the Music section (task 134, ADR 0077 §6); the
		// catalog is the music service's, the methods not served yet
		// answer ERR_ENTERPRISE_IS_BLOCKED.
		s.music = music_helper.New(music_helper.Config{
			RpcServerConf: c.RpcServerConf,
			MusicClient:   c.MusicClient,
			FileKey:       c.MusicFileKey,
			KV:            c.KV,
			Mysql:         c.Mysql,
			UserClient:    c.BizServiceClient,
			SyncClient:    syncClient,
			Section:       music,
		})
		mtproto.RegisterRPCPlumaMusicServer(grpcServer, s.music)

		// clientmodels_helper: the models the clients run themselves
		// (task 121).
		mtproto.RegisterRPCClientModelsServer(
			grpcServer,
			clientmodels_helper.New(clientmodels_helper.Config{
				Mysql:       c.Mysql,
				KV:          c.KV,
				MediaClient: c.MediaClient,
			}))

		// statistics_helper: the statistics of channels and groups, their
		// posts, stories and polls (task 103, ADR 0066); off without the
		// key of the zoom tokens (Stats.TokenKey).
		mtproto.RegisterRPCStatisticsServer(
			grpcServer,
			statistics_helper.New(statistics_helper.Config{
				RpcServerConf: c.RpcServerConf,
				Mysql:         c.Mysql,
				ChannelClient: c.BizServiceClient,
				UserClient:    c.BizServiceClient,
				Stats:         c.Stats,
			}))
	})

	// logx.Must(err)

	go func() {
		s.grpcSrv.Start()
	}()
	return nil
}

func (s *Server) RunLoop() {
}

func (s *Server) Destroy() {
	if s.calls != nil {
		s.calls.Stop()
	}
	if s.groupCalls != nil {
		s.groupCalls.Stop()
	}
	if s.stories != nil {
		s.stories.Stop()
	}
	if s.transcription != nil {
		s.transcription.Stop()
	}
	if s.translation != nil {
		s.translation.Stop()
	}
	if s.files != nil {
		s.files.Stop()
	}
	if s.music != nil {
		s.music.Stop()
	}
	s.grpcSrv.Stop()
}
