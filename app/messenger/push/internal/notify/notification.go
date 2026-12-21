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

// Package notify turns the updates of a user into push notifications and
// encodes them as the official clients read them (task 009): loc_key and
// loc_args for Android and web (DrKLO/Telegram PushListenerController), a
// text the server renders for iOS (Telegram-iOS NotificationService). The
// keys and their arguments follow https://core.telegram.org/api/push-updates.
package notify

import (
	"encoding/base64"
	"strings"
	"unicode/utf8"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/langpack"
	"github.com/teamgram/teamgram-server/pkg/musicmedia"
)

// Kind is what a notification is about.
type Kind int

const (
	KindMessage       Kind = iota + 1 // a new message, album or forwarded messages
	KindAction                        // a service message of a basic group
	KindPinned                        // a message was pinned
	KindReadHistory                   // read on another device: remove the notifications
	KindMuted                         // a message in a muted chat: refresh, nothing shown
	KindSessionRevoke                 // the authorization was terminated: log out
	KindEncrypted                     // a message of a secret chat: PeerId is the chat, the text is unknown
	KindCall                          // an incoming call: wake the device, it fetches or carries the call
	// KindConferenceInvite: an invitation to a conference rings (task 117):
	// its message is new in the private chat with the inviter.
	KindConferenceInvite
	// KindConferenceMissed: an invitation to a conference was not answered
	// (its message edited to missed): Android stops the ringing and shows
	// a missed call.
	KindConferenceMissed
)

// IsCall tells whether n rings or ends a ringing: it goes whatever the
// settings of the chat, and to an iPhone by PushKit when it has a VoIP
// token.
func (n *Notification) IsCall() bool {
	return n.Kind == KindCall || n.Kind == KindConferenceInvite
}

// Content is what a message carries, as the loc_key suffix names it.
type Content string

const (
	ContentText    Content = "TEXT"
	ContentNoText  Content = "NOTEXT"
	ContentPhoto   Content = "PHOTO"
	ContentVideo   Content = "VIDEO"
	ContentRound   Content = "ROUND"
	ContentDoc     Content = "DOC"
	ContentAudio   Content = "AUDIO" // a voice message
	ContentGif     Content = "GIF"
	ContentGeo     Content = "GEO"
	ContentGeoLive Content = "GEOLIVE"
	ContentSticker Content = "STICKER"
	ContentContact Content = "CONTACT"
	ContentPoll    Content = "POLL"
	ContentQuiz    Content = "QUIZ"

	// The Music section (task 139). None is a loc_key: Android logs a key it
	// does not know and shows nothing (PushListenerController.java:1434-1439),
	// so a track goes to it as a text, which every build shows, in the
	// language of the device (musicText).
	ContentTrack    Content = "PLUMA_TRACK"
	ContentAlbum    Content = "PLUMA_ALBUM"
	ContentPlaylist Content = "PLUMA_PLAYLIST"
)

// Action of a basic group, the loc_key after "CHAT_".
type Action string

const (
	ActionCreated      Action = "CREATED"
	ActionAddYou       Action = "ADD_YOU"
	ActionAddMember    Action = "ADD_MEMBER"
	ActionDeleteYou    Action = "DELETE_YOU"
	ActionDeleteMember Action = "DELETE_MEMBER"
	ActionLeft         Action = "LEFT"
	ActionReturned     Action = "RETURNED"
	ActionJoined       Action = "JOINED"
	ActionTitleEdited  Action = "TITLE_EDITED"
	ActionPhotoEdited  Action = "PHOTO_EDITED"
)

// MaxTextLength bounds a text in a push (runes): the providers take 4 KB.
const MaxTextLength = 512

// Notification is one push to the devices of a user.
type Notification struct {
	Kind   Kind
	UserId int64 // the recipient
	// Chat: the dialog is a basic group PeerId; Channel: the channel or
	// supergroup PeerId (Broadcast: a channel's post, by the channel);
	// neither: the private chat with the user PeerId.
	Chat      bool
	Channel   bool
	Broadcast bool
	PeerId    int64
	TopicId   int32 // the topic of a forum, 0 for General and elsewhere
	MsgId     int32
	FromId    int64 // the author
	FromName  string
	ChatTitle string

	Content Content
	// Text is the message text, sticker emoji, contact name or poll
	// question; for KindPinned, of the pinned message.
	Text string
	// Caption is the text of a message of the Music section, whose Text is
	// the name of the track, the album or the playlist.
	Caption string
	// Album or Forwarded: Count messages in one notification.
	Album     bool
	Forwarded bool
	Count     int

	Action     Action
	MemberName string // ADD_MEMBER, DELETE_MEMBER

	// PinnedId is the pinned message, whose content the caller fills in
	// (NeedsPinned).
	PinnedId int32
	MaxId    int32 // READ_HISTORY
	RandomId int64 // KindEncrypted, a message: its random_id, 0 for a request or an acceptance
	// EncryptedKey is the loc_key of KindEncrypted.
	EncryptedKey string

	// An incoming call (KindCall): CallUpdates is the base64url TL Updates
	// of the call for the device to ring on.
	CallId         int64
	CallAccessHash int64
	CallUpdates    string
	// An invitation to a conference (KindConferenceInvite,
	// KindConferenceMissed): CallId is the conference, CallVideo the
	// video flag, CallOthers the names of the other participants it
	// names, CallOthersCount their number.
	CallVideo       bool
	CallOthers      []string
	CallOthersCount int

	Mention bool
	Silent  bool

	groupedId int64 // the album being merged
}

// Group tells whether the dialog is a group: a basic group or a
// supergroup, whose messages name their author and the group.
func (n *Notification) Group() bool { return n.Chat || n.Channel && !n.Broadcast }

// NeedsPinned tells whether the content of the pinned message is to be
// looked up.
func (n *Notification) NeedsPinned() bool { return n.Kind == KindPinned && n.PinnedId != 0 }

// SetPinned sets the content of the pinned message m.
func (n *Notification) SetPinned(m *mtproto.Message) {
	n.setContent(m)
}

// setContent sets what the message m carries.
func (n *Notification) setContent(m *mtproto.Message) {
	n.Content, n.Text = content(m)
	if n.Music() {
		n.Caption = truncate(m.GetMessage())
	}
}

// Music tells whether n shows an item of the Music section.
func (n *Notification) Music() bool {
	return n.Content == ContentTrack || n.Content == ContentAlbum || n.Content == ContentPlaylist
}

// WithoutMusic is n for a device whose client does not read the messages of
// the Music section: it shows messageMediaUnsupported in the chat, and its
// notification is the one of such a message.
func (n *Notification) WithoutMusic() *Notification {
	if !n.Music() {
		return n
	}
	out := *n
	out.Content, out.Text = plainContent(n.Caption)
	out.Caption = ""
	return &out
}

// inWords is n with an item of the Music section as a text in lang.
func (n *Notification) inWords(lang string) *Notification {
	if !n.Music() {
		return n
	}
	out := *n
	out.Content, out.Text = ContentText, truncate(musicText(n, lang))
	return &out
}

// musicText is the line of an item of the Music section in lang: its kind
// and name, then the caption, as the captions of photos follow their label.
func musicText(n *Notification, lang string) string {
	var line string
	switch n.Content {
	case ContentTrack:
		line = langpack.MusicPushTrack(n.Text, lang)
	case ContentAlbum:
		line = langpack.MusicPushAlbum(n.Text, lang)
	case ContentPlaylist:
		line = langpack.MusicPushPlaylist(n.Text, lang)
	}
	if n.Caption != "" {
		line += ", " + n.Caption
	}
	return line
}

// plainContent is a message that is its text alone.
func plainContent(text string) (Content, string) {
	if text == "" {
		return ContentNoText, ""
	}
	return ContentText, text
}

// EncryptedFromUpdates returns the notification that a secret chat update
// calls for, for one authorization, nil if none
// (core.telegram.org/api/push-updates: ENCRYPTED_MESSAGE, ENCRYPTION_REQUEST,
// ENCRYPTION_ACCEPT). A service message (ttl, key exchange, a resend) calls
// for none, as the clients show none (Android
// SecretChatHelper.decryptMessage). The silent flag does not reach the push:
// the update does not carry it.
func EncryptedFromUpdates(userId int64, ups *mtproto.Updates) *Notification {
	list, _, _ := unpack(ups)
	for _, u := range list {
		switch u.GetPredicateName() {
		case mtproto.Predicate_updateNewEncryptedMessage:
			m := u.GetMessage_ENCRYPTEDMESSAGE()
			if m.GetPredicateName() != mtproto.Predicate_encryptedMessage {
				continue
			}
			return &Notification{Kind: KindEncrypted, UserId: userId, PeerId: int64(m.GetChatId()), RandomId: m.GetRandomId(), EncryptedKey: "ENCRYPTED_MESSAGE"}
		case mtproto.Predicate_updateEncryption:
			switch u.GetChat().GetPredicateName() {
			case mtproto.Predicate_encryptedChatRequested:
				return &Notification{Kind: KindEncrypted, UserId: userId, PeerId: int64(u.GetChat().GetId()), EncryptedKey: "ENCRYPTION_REQUEST"}
			case mtproto.Predicate_encryptedChat:
				return &Notification{Kind: KindEncrypted, UserId: userId, PeerId: int64(u.GetChat().GetId()), EncryptedKey: "ENCRYPTION_ACCEPT"}
			}
		}
	}
	return nil
}

// FromUpdates returns the notifications that the updates of userId call
// for: incoming messages and service messages of other users, history read
// on another device. Messages of one album, and forwarded messages that
// came together, are one notification.
func FromUpdates(userId int64, ups *mtproto.Updates) []*Notification {
	list, users, chats := unpack(ups)
	names := map[int64]string{}
	for _, u := range users {
		names[u.GetId()] = userName(u)
	}
	titles := map[int64]string{}
	for _, c := range chats {
		titles[c.GetId()] = c.GetTitle()
	}

	var out []*Notification
	for _, u := range list {
		switch u.GetPredicateName() {
		case mtproto.Predicate_updateNewMessage, mtproto.Predicate_updateNewChannelMessage:
			n := fromMessage(userId, u.GetMessage_MESSAGE(), names, titles)
			if n == nil {
				continue
			}
			if last := lastOf(out); last != nil && merges(last, n, u.GetMessage_MESSAGE()) {
				last.Count++
				continue
			}
			out = append(out, n)
		case mtproto.Predicate_updateReadHistoryInbox:
			peer := u.GetPeer_PEER()
			n := &Notification{Kind: KindReadHistory, UserId: userId, MaxId: u.GetMaxId()}
			switch peer.GetPredicateName() {
			case mtproto.Predicate_peerUser:
				if peer.GetUserId() == userId {
					continue // Saved Messages: no push to clear
				}
				n.PeerId = peer.GetUserId()
			case mtproto.Predicate_peerChat:
				n.Chat, n.PeerId = true, peer.GetChatId()
			default:
				continue
			}
			out = append(out, n)
		case mtproto.Predicate_updateEditMessage:
			if n := conferenceMissed(userId, u.GetMessage_MESSAGE(), names); n != nil {
				out = append(out, n)
			}
		case mtproto.Predicate_updatePhoneCall:
			// Only a call that starts ringing is a push; the rest reaches the
			// live sessions.
			if call := u.GetPhoneCall(); call.GetPredicateName() == mtproto.Predicate_phoneCallRequested {
				out = append(out, callNotification(userId, u, call, users, names[call.GetAdminId()]))
			}
		case mtproto.Predicate_updateReadChannelInbox:
			// Read on another device: Android clears it by READ_HISTORY with
			// channel_id (PushListenerController.java:375-382 at aac1efcb).
			out = append(out, &Notification{Kind: KindReadHistory, UserId: userId, Channel: true, PeerId: u.GetChannelId(), MaxId: u.GetMaxId()})
		}
	}
	return out
}

// callUpdatesLayer is the layer the "updates" of a call push are encoded
// in. A push is made for a device whose layer is not known here; updates,
// updatePhoneCall, phoneCall* and user have the same constructors from 228
// to 233 (the schemas of tools/tllayergen), so every client served reads it.
const callUpdatesLayer = 228

// callNotification makes the push of an incoming call. "updates" is the
// update for a device to ring on before it connects: base64url of the TL
// Updates, with the caller in users (core.telegram.org/api/push-updates;
// Telegram-iOS AccountStateManager.extractIncomingCallUpdate).
func callNotification(userId int64, u *mtproto.Update, call *mtproto.PhoneCall, users []*mtproto.User, name string) *Notification {
	n := &Notification{
		Kind:           KindCall,
		UserId:         userId,
		PeerId:         call.GetAdminId(),
		FromId:         call.GetAdminId(),
		FromName:       name,
		CallId:         call.GetId(),
		CallAccessHash: call.GetAccessHash(),
	}
	x := mtproto.NewEncodeBuf(512)
	ups := mtproto.MakeTLUpdates(&mtproto.Updates{Updates: []*mtproto.Update{u}, Users: users, Chats: []*mtproto.Chat{}}).To_Updates()
	if err := ups.Encode(x, callUpdatesLayer); err == nil {
		n.CallUpdates = base64.RawURLEncoding.EncodeToString(x.GetBuf())
	}
	return n
}

// conferenceInvite makes n, of an incoming service message
// messageActionConferenceCall, the push of an invitation that rings: one
// in a private chat without active, missed or a duration (tdesktop
// data_media_types.cpp:513-533); nil for any other.
func conferenceInvite(n *Notification, m *mtproto.Message, names map[int64]string) *Notification {
	a := m.GetAction()
	if n.Chat || n.Channel || a.GetActive() || a.GetMissed() || a.GetDuration() != nil {
		return nil
	}
	n.Kind = KindConferenceInvite
	n.CallId, n.CallVideo = a.GetCallId(), a.GetVideo()
	n.CallOthersCount = len(a.GetOtherParticipants())
	for _, p := range a.GetOtherParticipants() {
		if name := names[p.GetUserId()]; name != "" {
			n.CallOthers = append(n.CallOthers, name)
		}
	}
	return n
}

// conferenceMissed is the push of an invitation to a conference that was
// not answered: an edit of the incoming message to missed. nil for any
// other edit.
func conferenceMissed(userId int64, m *mtproto.Message, names map[int64]string) *Notification {
	if m.GetOut() || m.GetPredicateName() != mtproto.Predicate_messageService || m.GetPeerId().GetPredicateName() != mtproto.Predicate_peerUser {
		return nil
	}
	a := m.GetAction()
	if a.GetPredicateName() != mtproto.Predicate_messageActionConferenceCall || !a.GetMissed() {
		return nil
	}
	from := m.GetPeerId().GetUserId()
	if from == userId {
		return nil
	}
	return &Notification{
		Kind: KindConferenceMissed, UserId: userId, PeerId: from, FromId: from, FromName: names[from], MsgId: m.GetId(),
		CallId: a.GetCallId(), CallVideo: a.GetVideo(), CallOthersCount: len(a.GetOtherParticipants()),
	}
}

func lastOf(ns []*Notification) *Notification {
	if len(ns) == 0 {
		return nil
	}
	return ns[len(ns)-1]
}

// merges tells whether message m, notification n, belongs to last: the
// same album, or forwarded messages of the same author in the same dialog.
func merges(last, n *Notification, m *mtproto.Message) bool {
	if last.Kind != KindMessage || n.Kind != KindMessage || last.Chat != n.Chat || last.Channel != n.Channel || last.PeerId != n.PeerId || last.FromId != n.FromId {
		return false
	}
	switch {
	case last.Album && n.Album:
		return last.groupedId != 0 && last.groupedId == m.GetGroupedId().GetValue()
	case last.Forwarded && n.Forwarded:
		return true
	}
	return false
}

func unpack(ups *mtproto.Updates) ([]*mtproto.Update, []*mtproto.User, []*mtproto.Chat) {
	switch ups.GetPredicateName() {
	case mtproto.Predicate_updates, mtproto.Predicate_updatesCombined:
		return ups.GetUpdates(), ups.GetUsers(), ups.GetChats()
	case mtproto.Predicate_updateShort:
		return []*mtproto.Update{ups.GetUpdate()}, nil, nil
	}
	return nil, nil, nil
}

// fromMessage returns the notification of an incoming message, nil for an
// outgoing one, one in Saved Messages (the owner's own, not marked out) or
// one the recipient need not be told about.
func fromMessage(userId int64, m *mtproto.Message, names, titles map[int64]string) *Notification {
	if m == nil || m.GetOut() {
		return nil
	}
	if p := m.GetPeerId(); p.GetPredicateName() == mtproto.Predicate_peerUser && p.GetUserId() == userId {
		return nil
	}
	n := &Notification{
		Kind:    KindMessage,
		UserId:  userId,
		MsgId:   m.GetId(),
		Mention: m.GetMentioned(),
		Silent:  m.GetSilent(),
		TopicId: topicOf(m),
	}
	switch peer := m.GetPeerId(); peer.GetPredicateName() {
	case mtproto.Predicate_peerUser:
		n.PeerId = peer.GetUserId()
		n.FromId = n.PeerId
	case mtproto.Predicate_peerChat:
		n.Chat, n.PeerId = true, peer.GetChatId()
		n.ChatTitle = titles[n.PeerId]
	case mtproto.Predicate_peerChannel:
		// A channel's post is by the channel, without an author (task
		// 055); a supergroup's message has one.
		n.Channel, n.PeerId = true, peer.GetChannelId()
		n.ChatTitle = titles[n.PeerId]
		n.Broadcast = m.GetPost()
	default:
		return nil
	}
	if from := m.GetFromId(); from.GetPredicateName() == mtproto.Predicate_peerUser {
		n.FromId = from.GetUserId()
	}
	switch {
	case n.Broadcast:
		if n.FromId == userId {
			return nil
		}
		n.FromName = n.ChatTitle
	case n.FromId == 0 || n.FromId == userId:
		return nil
	default:
		n.FromName = names[n.FromId]
	}

	if m.GetPredicateName() == mtproto.Predicate_messageService {
		if m.GetAction().GetPredicateName() == mtproto.Predicate_messageActionConferenceCall {
			return conferenceInvite(n, m, names)
		}
		n = withAction(n, userId, m.GetAction(), names)
		if n != nil && n.Kind == KindPinned && !n.Channel {
			// A channel's pinned message is in the channel's box, which
			// the lookup of the user's box does not read: it is shown as
			// "pinned a message".
			n.PinnedId = m.GetReplyTo().GetReplyToMsgId()
		}
		return n
	}
	n.setContent(m)
	switch {
	case m.GetGroupedId() != nil && m.GetGroupedId().GetValue() != 0:
		n.Album, n.Count, n.groupedId = true, 1, m.GetGroupedId().GetValue()
	case m.GetFwdFrom() != nil:
		n.Forwarded, n.Count = true, 1
	}
	return n
}

// withAction makes n the notification of a service message, nil for an
// action that has none.
func withAction(n *Notification, userId int64, a *mtproto.MessageAction, names map[int64]string) *Notification {
	n.Kind = KindAction
	switch a.GetPredicateName() {
	case mtproto.Predicate_messageActionChatCreate:
		n.Action = ActionCreated
	case mtproto.Predicate_messageActionChatAddUser:
		users := a.GetUsers()
		switch {
		case len(users) == 1 && users[0] == n.FromId:
			n.Action = ActionReturned
		case containsId(users, userId):
			n.Action = ActionAddYou
		case len(users) > 0:
			n.Action, n.MemberName = ActionAddMember, names[users[0]]
		default:
			return nil
		}
	case mtproto.Predicate_messageActionChatDeleteUser:
		switch a.GetUserId() {
		case n.FromId:
			n.Action = ActionLeft
		case userId:
			n.Action = ActionDeleteYou
		default:
			n.Action, n.MemberName = ActionDeleteMember, names[a.GetUserId()]
		}
	case mtproto.Predicate_messageActionChatJoinedByLink, mtproto.Predicate_messageActionChatJoinedByRequest:
		n.Action = ActionJoined
	case mtproto.Predicate_messageActionChatEditTitle:
		n.Action = ActionTitleEdited
		if t := a.GetTitle_STRING(); t != "" {
			n.ChatTitle = t
		}
	case mtproto.Predicate_messageActionChatEditPhoto:
		n.Action = ActionPhotoEdited
	case mtproto.Predicate_messageActionPinMessage:
		if n.Broadcast {
			return nil // a channel's pin tells no one
		}
		n.Kind, n.Action = KindPinned, ""
		n.Content = ContentNoText
		return n
	default:
		return nil
	}
	if !n.Group() {
		return nil // group actions only
	}
	return n
}

// content returns what message m carries and its text.
func content(m *mtproto.Message) (Content, string) {
	text := truncate(m.GetMessage())
	media := m.GetMedia()
	switch media.GetPredicateName() {
	case "", mtproto.Predicate_messageMediaEmpty, mtproto.Predicate_messageMediaWebPage, mtproto.Predicate_messageMediaUnsupported:
		return plainContent(text)
	case mtproto.Predicate_messageMediaPlumaTrack:
		return ContentTrack, truncate(musicmedia.Name(media))
	case mtproto.Predicate_messageMediaPlumaAlbum:
		return ContentAlbum, truncate(musicmedia.Name(media))
	case mtproto.Predicate_messageMediaPlumaPlaylist:
		return ContentPlaylist, truncate(musicmedia.Name(media))
	case mtproto.Predicate_messageMediaPhoto:
		return ContentPhoto, text
	case mtproto.Predicate_messageMediaDocument:
		if c := documentContent(media); c != ContentSticker {
			return c, text
		}
		return ContentSticker, stickerEmoji(m)
	case mtproto.Predicate_messageMediaGeo, mtproto.Predicate_messageMediaVenue:
		return ContentGeo, ""
	case mtproto.Predicate_messageMediaGeoLive:
		return ContentGeoLive, ""
	case mtproto.Predicate_messageMediaContact:
		return ContentContact, truncate(strings.TrimSpace(media.GetFirstName() + " " + media.GetLastName()))
	case mtproto.Predicate_messageMediaPoll:
		q := truncate(media.GetPoll().GetQuestion_TEXTWITHENTITIES().GetText())
		if media.GetPoll().GetQuiz() {
			return ContentQuiz, q
		}
		return ContentPoll, q
	case mtproto.Predicate_messageMediaDice:
		return ContentText, media.GetEmoticon()
	}
	return plainContent(text)
}

func documentContent(media *mtproto.MessageMedia) Content {
	switch {
	case media.GetRound():
		return ContentRound
	case media.GetVoice():
		return ContentAudio
	}
	c := ContentDoc
	for _, a := range media.GetDocument().GetAttributes() {
		switch a.GetPredicateName() {
		case mtproto.Predicate_documentAttributeSticker:
			return ContentSticker
		case mtproto.Predicate_documentAttributeAnimated:
			c = ContentGif
		case mtproto.Predicate_documentAttributeVideo:
			if a.GetRoundMessage() {
				return ContentRound
			}
			if c != ContentGif {
				c = ContentVideo
			}
		case mtproto.Predicate_documentAttributeAudio:
			if a.GetVoice() {
				return ContentAudio
			}
		}
	}
	return c
}

// stickerEmoji is the emoji of a sticker message, the argument of
// MESSAGE_STICKER.
func stickerEmoji(m *mtproto.Message) string {
	for _, a := range m.GetMedia().GetDocument().GetAttributes() {
		if a.GetPredicateName() == mtproto.Predicate_documentAttributeSticker {
			return a.GetAlt()
		}
	}
	return ""
}

func userName(u *mtproto.User) string {
	name := strings.TrimSpace(u.GetFirstName().GetValue() + " " + u.GetLastName().GetValue())
	if name == "" {
		name = u.GetUsername().GetValue()
	}
	return name
}

func containsId(ids []int64, id int64) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

func truncate(s string) string {
	if utf8.RuneCountInString(s) <= MaxTextLength {
		return s
	}
	r := []rune(s)
	return string(r[:MaxTextLength-1]) + "…"
}

// topicOf is the topic of a message of a forum, 0 for General and outside a
// forum (core.telegram.org/api/forum; as Android MessageObject.getTopicId).
func topicOf(m *mtproto.Message) int32 {
	r := m.GetReplyTo()
	if !r.GetForumTopic() {
		return 0
	}
	if top := r.GetReplyToTopId().GetValue(); top != 0 {
		return top
	}
	return r.GetReplyToMsgId_INT32()
}
