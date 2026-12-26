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

package dao

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/messenger/msg/inbox/inbox"
	"github.com/teamgram/teamgram-server/app/messenger/sync/sync"
	"github.com/teamgram/teamgram-server/app/service/biz/dialog/dialog"
	"github.com/teamgram/teamgram-server/pkg/channelbox"
	"github.com/teamgram/teamgram-server/pkg/channelperm"
	"github.com/teamgram/teamgram-server/pkg/channelstats"
	"github.com/teamgram/teamgram-server/pkg/discussion"
	"github.com/teamgram/teamgram-server/pkg/ghost"
	"github.com/teamgram/teamgram-server/pkg/mentionall"
	"github.com/teamgram/teamgram-server/pkg/monoforum"
	"github.com/teamgram/teamgram-server/pkg/polls"
	"github.com/teamgram/teamgram-server/pkg/sendas"
	"github.com/teamgram/teamgram-server/pkg/userbox"

	"github.com/zeromicro/go-zero/core/jsonx"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// Messages of channels and supergroups (task 039, ADR 0034): one copy in
// channel_messages, one row of the channel's journal each, in the sender's
// box transaction with the channel locked after the sender.

// ChannelSent is a message sent to a channel.
type ChannelSent struct {
	RandomId int64
	Message  *mtproto.Message // as stored: out not set
	Pts      int32
}

type senderRow struct {
	Broadcast           bool   `db:"broadcast"`
	Gigagroup           bool   `db:"gigagroup"`
	Deleted             bool   `db:"deleted"`
	Blocked             bool   `db:"blocked"`
	DefaultBannedRights int32  `db:"default_banned_rights"`
	Role                int32  `db:"role"`
	State               int32  `db:"state"`
	AdminRights         int32  `db:"admin_rights"`
	BannedRights        int32  `db:"banned_rights"`
	UntilDate           int32  `db:"until_date"`
	Signatures          bool   `db:"signatures"`
	SignatureProfiles   bool   `db:"signature_profiles"`
	SlowmodeSeconds     int32  `db:"slowmode_seconds"`
	LastSendDate        int64  `db:"last_send_date"`
	Rank                string `db:"rank"`
	Forum               bool   `db:"forum"`
	Antispam            bool   `db:"antispam"`
	Joined              int64  `db:"joined"`
	Monoforum           bool   `db:"monoforum"`
	LinkedMonoforumId   int64  `db:"linked_monoforum_id"`
	ParticipantsCount   int32  `db:"participants_count"`
}

// sender is b's owner as a participant of a channel, for channelperm.
type sender struct {
	ch channelperm.Channel
	p  channelperm.Participant
	// guest: not in the discussion group, writing to it as a member of
	// its channel (task 048); a member with the group's default rights,
	// without the group in its dialogs.
	guest bool
	// rank: the sender's member tag (task 078).
	rank string
	// signatures: the channel signs its posts with their authors (task 044).
	signatures bool
	// signatureProfiles: the signature links to the author (task 045).
	signatureProfiles bool
	// slowmodeSeconds and lastSend: the slow mode of the group and the
	// owner's last message under it (task 045).
	slowmodeSeconds int32
	lastSend        int64
	// forum: its messages are in topics (task 060).
	forum bool
	// sendAsPeers: whom the owner may write as (task 079), read when a
	// message asks for one.
	sendAsPeers []*mtproto.Peer
	// antispam: the group's antispam is on (task 082); joined: when the
	// owner joined it.
	antispam bool
	joined   int64
	// monoforum: the channel holds the direct messages of the broadcast
	// channel broadcastId (task 084, ADR 0055). sublistAdmin: the owner
	// manages them and writes as the channel to any sublist; anyone else
	// writes to its own. directOff: they are switched off, nobody writes.
	monoforum    bool
	sublistAdmin bool
	directOff    bool
	broadcastId  int64
	// members: the channel's participants_count, which bounds "@all"
	// (task 119).
	members int32
}

// anonymous tells whether the owner is an admin of the supergroup with the
// anonymous right, whose first peer is the group (pkg/sendas.Choices).
func (s *sender) anonymous() bool {
	return !s.guest && s.p.State == channelperm.StateIn &&
		(s.p.Role == channelperm.RoleAdmin || s.p.Role == channelperm.RoleCreator) &&
		s.p.AdminRights&mtproto.ADMIN_ANONYMOUS != 0
}

func (s *sender) can(a channelperm.Action, now int64) error {
	return channelperm.Can(s.ch, s.p, a, int32(now))
}

// sendAs is the channel b's owner writes a message to the supergroup
// channelId as, from the from_id the send asked for (send_as): 0 for the
// owner itself, or the group (always, for an anonymous admin) or one of the
// owner's channels, which it may write as now (pkg/sendas; SEND_AS_PEER_INVALID otherwise). The peers are
// read once a send, with the channel locked.
func (s *sender) sendAs(b *userbox.Box, channelId int64, as *mtproto.Peer) (int64, error) {
	if as.GetPredicateName() != mtproto.Predicate_peerChannel {
		// An anonymous admin writes as the group, which is also what
		// tdesktop falls back to for one (SendAsPeers::ResolveChosen,
		// send_as_peers.cpp:131-133): it is never shown as itself.
		if s.anonymous() {
			return channelId, nil
		}
		return 0, nil
	}
	if s.sendAsPeers == nil {
		peers, err := sendas.Peers(b.Tx(), b.UserId(), channelId)
		if err != nil {
			return 0, err
		}
		s.sendAsPeers = peers
	}
	if !sendas.Allowed(s.sendAsPeers, as) {
		return 0, mtproto.ErrSendAsPeerInvalid
	}
	return as.GetChannelId(), nil
}

// channelSender reads b's owner as a participant of the channel. It is
// called with the channel locked (channelbox.Open), so that a change of
// rights either comes before the check or waits for the send. Out of the
// channel is CHANNEL_PRIVATE.
func channelSender(b *userbox.Box, channelId int64) (*sender, error) {
	var rows []senderRow
	if err := b.Tx().QueryRowsPartial(&rows,
		"SELECT c.broadcast, c.gigagroup, c.deleted, c.blocked, c.default_banned_rights, c.signatures, c.signature_profiles, c.slowmode_seconds, c.forum, c.antispam, c.monoforum, c.linked_monoforum_id, c.participants_count,"+
			" COALESCE(p.role, 0) AS role, COALESCE(p.state, ?) AS state,"+
			" COALESCE(p.admin_rights, 0) AS admin_rights, COALESCE(p.banned_rights, 0) AS banned_rights, COALESCE(p.until_date, 0) AS until_date, COALESCE(p.`date`, 0) AS joined,"+
			" COALESCE(p.last_send_date, 0) AS last_send_date, COALESCE(p.`rank`, '') AS `rank`"+
			" FROM channels c LEFT JOIN channel_participants p ON p.channel_id = c.id AND p.user_id = ? WHERE c.id = ?",
		channelperm.StateLeft, b.UserId(), channelId); err != nil {
		return nil, err
	}
	if len(rows) == 0 || rows[0].Deleted {
		return nil, mtproto.ErrChannelInvalid
	}
	r := rows[0]
	if r.Monoforum {
		return monoforumSender(b, channelId, r)
	}
	if r.State != channelperm.StateIn {
		if r.State == channelperm.StateKicked {
			return nil, mtproto.ErrChannelPrivate
		}
		guest, err := discussionGuest(b, channelId)
		if err != nil {
			return nil, err
		}
		if !guest {
			return nil, mtproto.ErrChannelPrivate
		}
		return &sender{
			ch:      channelperm.Channel{Broadcast: r.Broadcast, Gigagroup: r.Gigagroup, Default: r.DefaultBannedRights, Blocked: r.Blocked},
			p:       channelperm.Participant{Role: channelperm.RoleMember, State: channelperm.StateIn},
			guest:   true,
			members: r.ParticipantsCount,

			slowmodeSeconds: r.SlowmodeSeconds,
			lastSend:        r.LastSendDate,
			antispam:        r.Antispam,
		}, nil
	}
	return &sender{
		rank:              r.Rank,
		signatures:        r.Signatures,
		signatureProfiles: r.SignatureProfiles,
		slowmodeSeconds:   r.SlowmodeSeconds,
		lastSend:          r.LastSendDate,
		forum:             r.Forum,
		antispam:          r.Antispam,
		joined:            r.Joined,
		members:           r.ParticipantsCount,
		ch:                channelperm.Channel{Broadcast: r.Broadcast, Gigagroup: r.Gigagroup, Default: r.DefaultBannedRights, Blocked: r.Blocked},
		p: channelperm.Participant{Role: r.Role, State: r.State, AdminRights: r.AdminRights,
			BannedRights: r.BannedRights, UntilDate: r.UntilDate},
	}, nil
}

// monoforumSender is b's owner in the monoforum channelId, whose row is r:
// nobody is a participant of it, and what the owner is follows from the
// broadcast channel (pkg/monoforum). An admin of the direct messages is an
// admin here with its rights of the channel; anyone else who sees the
// channel is a member with nothing forbidden. CHANNEL_PRIVATE without
// access.
func monoforumSender(b *userbox.Box, channelId int64, r senderRow) (*sender, error) {
	side, err := monoforum.SideOf(b.Tx(), channelId)
	if err != nil {
		return nil, err
	}
	m, err := monoforum.MemberOf(b.Tx(), r.LinkedMonoforumId, b.UserId(), b.Date())
	if err != nil {
		return nil, err
	}
	if !m.Access {
		return nil, mtproto.ErrChannelPrivate
	}
	s := &sender{
		ch:          channelperm.Channel{Blocked: r.Blocked},
		p:           channelperm.Participant{Role: channelperm.RoleMember, State: channelperm.StateIn},
		monoforum:   true,
		directOff:   !side.Enabled,
		broadcastId: r.LinkedMonoforumId,
	}
	if m.Admin {
		s.sublistAdmin = true
		s.p.Role, s.p.AdminRights = channelperm.RoleAdmin, m.AdminRights
	}
	return s, nil
}

// inSight checks that b's owner sees message id of the channel it acts on:
// in a monoforum a subscriber sees its own sublist alone (task 084).
// MESSAGE_ID_INVALID otherwise, as for a message that does not exist.
func (s *sender) inSight(b *userbox.Box, channelId int64, id int32) error {
	if !s.monoforum || s.sublistAdmin {
		return nil
	}
	var peers []int64
	if err := b.Tx().QueryRowsPartial(&peers, "SELECT saved_peer_id FROM channel_messages WHERE channel_id = ? AND id = ?", channelId, id); err != nil {
		return err
	}
	if len(peers) == 0 || peers[0] != b.UserId() {
		return mtproto.ErrMessageIdInvalid
	}
	return nil
}

// errReplyToMonoforumPeerInvalid: the sublist an admin writes to does not
// exist (core.telegram.org/method/messages.sendMessage, 400).
var errReplyToMonoforumPeerInvalid = status.Error(mtproto.ErrBadRequest, "REPLY_TO_MONOFORUM_PEER_INVALID")

// errSuggestedPostPeerInvalid: "You cannot send suggested posts to
// non-monoforum peers" (core.telegram.org/method/messages.sendMessage, 400).
var errSuggestedPostPeerInvalid = status.Error(mtproto.ErrBadRequest, "SUGGESTED_POST_PEER_INVALID")

// errChannelMonoforumUnsupported: "Monoforums do not support this feature"
// (core.telegram.org/method/messages.sendMessage, 400).
var errChannelMonoforumUnsupported = status.Error(mtproto.ErrBadRequest, "CHANNEL_MONOFORUM_UNSUPPORTED")

// routeToSublist puts m, which b's owner sends to the monoforum channelId,
// in its sublist and writes it as the two sides read it
// (core.telegram.org/api/monoforum):
//   - a subscriber writes to its own sublist, as itself;
//   - an admin of the direct messages writes to the sublist it names
//     (reply_to.monoforum_peer_id, carried in saved_peer_id by bff), or to
//     that of the message it replies to, as the channel: send_as is the
//     channel whatever was asked. REPLY_TO_MONOFORUM_PEER_INVALID for a
//     sublist that does not exist: the channel answers those who wrote to
//     it, it starts no chats.
//
// A reply stays only to a message of the same sublist, and starts no
// thread. Polls and checklists are not sent here (the clients offer none:
// Android ChatObject.java:2217-2220, tdesktop data_peer.cpp:691-700), and a
// suggested post is not served. It returns the sublist.
func routeToSublist(b *userbox.Box, channelId int64, s *sender, m *mtproto.Message) (int64, error) {
	if s.directOff {
		return 0, mtproto.ErrChatWriteForbidden
	}
	if m.GetMedia().GetPoll() != nil || m.GetMedia().GetPredicateName() == mtproto.Predicate_messageMediaToDo {
		return 0, errChannelMonoforumUnsupported
	}
	if m.GetSuggestedPost() != nil {
		return 0, mtproto.ErrEnterpriseIsBlocked
	}
	var repliedPeer int64
	replied := m.GetReplyTo().GetReplyToMsgId()
	if replied != 0 {
		var rows []int64
		if err := b.Tx().QueryRowsPartial(&rows,
			"SELECT saved_peer_id FROM channel_messages WHERE channel_id = ? AND id = ? AND deleted = 0", channelId, replied); err != nil {
			return 0, err
		}
		if len(rows) > 0 {
			repliedPeer = rows[0]
		}
	}
	peer := b.UserId()
	if s.sublistAdmin {
		if peer = m.GetSavedPeerId().GetUserId(); peer == 0 {
			peer = repliedPeer
		}
		if peer == 0 {
			return 0, errReplyToMonoforumPeerInvalid
		}
		if _, ok, err := monoforum.Sublist(b.Tx(), channelId, peer); err != nil {
			return 0, err
		} else if !ok {
			return 0, errReplyToMonoforumPeerInvalid
		}
		m.FromId = mtproto.MakePeerChannel(s.broadcastId)
	} else {
		m.FromId = mtproto.MakePeerUser(b.UserId())
	}
	m.SavedPeerId = mtproto.MakePeerUser(peer)
	m.PostAuthor, m.FromRank = nil, nil
	switch {
	case m.GetReplyTo() == nil:
	case replied != 0 && repliedPeer == peer:
		m.ReplyTo.ReplyToTopId = nil
		m.ReplyTo.ForumTopic = false
	case replyStandsAlone(m.GetReplyTo()):
		m.ReplyTo.ReplyToTopId = nil
	default:
		m.ReplyTo = nil
	}
	return peer, nil
}

// showToSublistSides brings the monoforum into the dialogs of those who
// read the sublist peer and have no dialog with it: the admins of the
// direct messages, whom its first message reaches, and a subscriber who
// removed the chat and is answered. Each writes its dialog in its own box
// (inbox.channelInvitedToInbox).
func (d *Dao) showToSublistSides(b *userbox.Box, channelId int64, s *sender, peer int64) error {
	ids, err := monoforum.Recipients(b.Tx(), s.broadcastId, []int64{peer}, b.Date())
	if err != nil {
		return err
	}
	ids = slices.DeleteFunc(ids, func(id int64) bool { return id == b.UserId() })
	if len(ids) == 0 {
		return nil
	}
	args := []any{mtproto.PEER_CHANNEL, channelId}
	for _, id := range ids {
		args = append(args, id)
	}
	var have []int64
	if err = b.Tx().QueryRowsPartial(&have,
		"SELECT user_id FROM dialogs WHERE peer_type = ? AND peer_id = ? AND deleted = 0 AND user_id IN (?"+strings.Repeat(", ?", len(ids)-1)+")",
		args...); err != nil {
		return err
	}
	for _, id := range ids {
		if slices.Contains(have, id) {
			continue
		}
		if err = d.EmitInbox(b, &inbox.TLInboxChannelInvitedToInbox{UserId: id, FromId: b.UserId(), ChannelId: channelId}); err != nil {
			return err
		}
	}
	return nil
}

// discussionGuest tells whether b's owner, not in the supergroup channelId,
// may write to it: it is the discussion group of a broadcast channel the
// owner is in, and it does not ask commenters to join (join_to_send,
// core.telegram.org/method/channels.toggleJoinToSend).
func discussionGuest(b *userbox.Box, channelId int64) (bool, error) {
	var ok []int64
	err := b.Tx().QueryRowsPartial(&ok,
		"SELECT b.id FROM channels g JOIN channels b ON b.id = g.linked_chat_id AND b.broadcast = 1 AND b.deleted = 0 AND b.linked_chat_id = g.id"+
			" JOIN channel_participants p ON p.channel_id = b.id AND p.user_id = ? AND p.state = 0"+
			" WHERE g.id = ? AND g.megagroup = 1 AND g.join_to_send = 0",
		b.UserId(), channelId)
	return len(ok) > 0, err
}

// openChannel locks the channel in b's transaction and reads its sender.
func openChannel(b *userbox.Box, channelId int64) (*channelbox.Channel, *sender, error) {
	ch, err := channelbox.Open(b, channelId)
	if err != nil {
		if errors.Is(err, channelbox.ErrNoChannel) {
			return nil, nil, mtproto.ErrChannelInvalid
		}
		return nil, nil, err
	}
	s, err := channelSender(b, channelId)
	if err != nil {
		return nil, nil, err
	}
	return ch, s, nil
}

// GhostMayJoin tells whether userId is a ghost (ADR 0048) without a row in
// the channel that it may read without being in it (ghost.Readable: a
// public one, or the discussion of a channel it may read): its message,
// reaction or vote there makes it a hidden member first (msg core
// ghostJoins). It reads outside a box transaction.
func (d *Dao) GhostMayJoin(ctx context.Context, userId, channelId int64) (bool, error) {
	q := ghost.OnDB(ctx, d.Mysql.DB)
	hidden, err := ghost.IsGhost(q, userId)
	if err != nil || !hidden {
		return false, err
	}
	var in []int64
	if err = q.QueryRowsPartial(&in, "SELECT user_id FROM channel_participants WHERE channel_id = ? AND user_id = ? AND state = ?",
		channelId, userId, channelperm.StateIn); err != nil || len(in) > 0 {
		return false, err
	}
	return ghost.Readable(q, channelId, userId, time.Now().Unix())
}

// mentionedGhostsJoin makes the ghosts among mentioned, the users the
// messages b's owner sent to the channel mention or reply to, hidden
// members of the channel, locked (ADR 0048, p. 2a): their mention rows are
// written in this transaction, and once it commits the push of the
// messages finds them among the members, mentioned. Each gets its dialog by
// inbox.channelJoinedHiddenToInbox, read up to readMax, the last message
// before these, so the mention is unread. A ghost banned from the channel
// stays out.
func (d *Dao) mentionedGhostsJoin(b *userbox.Box, channelId int64, mentioned []int64, readMax int32) error {
	ghosts, err := ghost.Ghosts(b.Tx(), mentioned)
	if err != nil {
		return err
	}
	for _, id := range ghosts {
		out, err := ghost.JoinChannel(b.Tx(), channelId, id, b.Date())
		if err != nil {
			return err
		}
		if out != ghost.Joined {
			continue
		}
		if err = d.EmitInbox(b, &inbox.TLInboxChannelJoinedHiddenToInbox{UserId: id, FromId: b.UserId(), ChannelId: channelId, ReadMaxId: readMax}); err != nil {
			return err
		}
	}
	return nil
}

// checkSend checks that s may send m, each kind of it with its own error
// (chatBannedRights), and drops its link preview when s may not embed
// links: the official clients make none then, and a preview the server
// made is not one the member chose.
func checkSend(s *sender, m *mtproto.Message, now int64) error {
	for _, a := range channelperm.MessageActions(m) {
		if err := s.can(a, now); err != nil {
			return err
		}
	}
	if m.GetMedia().GetPredicateName() == mtproto.Predicate_messageMediaWebPage && s.can(channelperm.EmbedLinks, now) != nil {
		m.Media = nil
	}
	// A broadcast channel takes no poll with public voters, sent or
	// forwarded (BROADCAST_PUBLIC_VOTERS_FORBIDDEN, method/messages.sendMedia):
	// its subscribers are anonymous.
	if s.ch.Broadcast && m.GetMedia().GetPoll().GetPublicVoters() {
		return mtproto.ErrBroadcastPublicVotersForbidden
	}
	return nil
}

// checkSlowmode answers whether s may send outgoing now under the slow mode
// of the group: one message, or one album (a forwarded one too: tdesktop
// history_item_helpers.cpp:158-173; the rest is
// SLOWMODE_MULTI_MSGS_DISABLED, core.telegram.org/method/messages.forwardMessages),
// every so many seconds (SLOWMODE_WAIT_X). It runs with the channel locked,
// and the send records its time in the same transaction: of two sends at
// once, the second finds the first's.
func checkSlowmode(s *sender, outgoing []Outgoing, now int64) error {
	if !channelperm.SlowmodeApplies(s.slowmodeSeconds, s.p.Role) {
		return nil
	}
	if !oneSend(outgoing) {
		return mtproto.ErrSlowmodeMultiMsgsDisabled
	}
	if wait := channelperm.SlowmodeWait(s.slowmodeSeconds, s.lastSend, now); wait > 0 {
		return mtproto.NewErrSlowModeWaitX(wait)
	}
	return nil
}

// oneSend reports whether outgoing is one message or one album.
func oneSend(outgoing []Outgoing) bool {
	if len(outgoing) <= 1 {
		return true
	}
	album := outgoing[0].Message.GetGroupedId().GetValue()
	if album == 0 {
		return false
	}
	for _, o := range outgoing[1:] {
		if o.Message.GetGroupedId().GetValue() != album {
			return false
		}
	}
	return true
}

// recordSlowmode remembers b's owner's send under the slow mode. A guest of a
// discussion group has no row of its own: it gets one as out of the group,
// which is what no row reads as, and joining keeps the date.
func recordSlowmode(b *userbox.Box, channelId int64) error {
	_, err := b.Tx().Exec("INSERT INTO channel_participants (channel_id, user_id, state, last_send_date) VALUES (?, ?, ?, ?)"+
		" ON DUPLICATE KEY UPDATE last_send_date = VALUES(last_send_date)",
		channelId, b.UserId(), channelperm.StateLeft, b.Date())
	return err
}

type channelSentRow struct {
	Id          int32  `db:"id"`
	RandomId    int64  `db:"random_id"`
	Pts         int32  `db:"pts"`
	MessageData string `db:"message_data"`
}

// ChannelSentBefore returns the messages b's owner already sent to the
// channel with randomIds, all of them, or nil when it sent none of them:
// a repeated send gets the first answer, a partial repeat is
// RANDOM_ID_DUPLICATE (ADR 0034, p. 11; the unique key of out_random_id
// keeps it beyond any cache).
func (d *Dao) ChannelSentBefore(b *userbox.Box, channelId int64, randomIds []int64) ([]ChannelSent, error) {
	if len(randomIds) == 0 {
		return nil, nil
	}
	args := []any{channelId, b.UserId()}
	for _, id := range randomIds {
		args = append(args, id)
	}
	var rows []channelSentRow
	if err := b.Tx().QueryRowsPartial(&rows,
		"SELECT id, random_id, pts, message_data FROM channel_messages WHERE channel_id = ? AND sender_user_id = ? AND out_random_id IN (?"+strings.Repeat(", ?", len(randomIds)-1)+") ORDER BY id",
		args...); err != nil {
		return nil, err
	}
	switch {
	case len(rows) == 0:
		return nil, nil
	case len(rows) != len(randomIds):
		return nil, mtproto.ErrRandomIdDuplicate
	}
	out := make([]ChannelSent, 0, len(rows))
	for _, r := range rows {
		var m mtproto.Message
		if err := jsonx.UnmarshalFromString(r.MessageData, &m); err != nil {
			return nil, err
		}
		out = append(out, ChannelSent{RandomId: r.RandomId, Message: &m, Pts: r.Pts})
	}
	return out, nil
}

// SendChannel writes the messages of b's owner to the channel: each gets the
// channel's next id and pts, as a post in a channel (no author) or from the
// owner in a supergroup. mentioned are the users the messages mention or
// reply to, other than the owner, who get rows of channel_message_mentions;
// mentionAll are the messages whose "@all" mentions every member
// (mentionAllRows, task 119). queued: the messages come off a schedule
// queue, and one whose sender may no longer mention everyone goes out
// without it. The owner's dialog moves to the last message, read.
func (d *Dao) SendChannel(b *userbox.Box, channelId int64, outgoing []Outgoing, author string, queued bool) (sent []ChannelSent, mentioned []int64, mentionAll []int32, disc *Discussion, err error) {
	// The discussion group of a broadcast channel is locked with it, in
	// ascending order: its link is read first, and checked once locked.
	linked, err := linkedGroup(b, channelId)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if linked != 0 && linked < channelId {
		if _, err = channelbox.Open(b, linked); err != nil {
			return nil, nil, nil, nil, err
		}
	}
	ch, s, err := openChannel(b, channelId)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	var group *channelbox.Channel
	if s.ch.Broadcast && linked != 0 {
		now, err := linkedGroup(b, channelId)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		if now == linked {
			if group, err = channelbox.Open(b, linked); err != nil {
				return nil, nil, nil, nil, err
			}
			disc = &Discussion{GroupId: linked}
		}
	}
	if err = checkSlowmode(s, outgoing, b.Date()); err != nil {
		return nil, nil, nil, nil, err
	}
	var lastTopic int32
	var sublists []int64
	copyAlbums := map[int64]int64{}
	for _, o := range outgoing {
		var sendAs int64
		m := proto.Clone(o.Message).(*mtproto.Message)
		// from_scheduled is the sender's alone, pushed by flagFromScheduled;
		// the one copy of the message does not hold it.
		m.FromScheduled = false
		if !s.monoforum {
			// Only a message of a monoforum is in a sublist, and a post is
			// suggested only through one.
			m.SavedPeerId = nil
			if m.GetSuggestedPost() != nil {
				return nil, nil, nil, nil, errSuggestedPostPeerInvalid
			}
		}
		if err = checkSend(s, m, b.Date()); err != nil {
			return nil, nil, nil, nil, err
		}
		m.Id = ch.NextMessageId()
		m.Out = false
		// Unread contents are each viewer's (channelcontents), never of the
		// one copy: a forward brings the flag of its source.
		m.MediaUnread = false
		m.PeerId = mtproto.MakePeerChannel(channelId)
		m.Date = int32(b.Date())
		if polls.IsNew(m.Media) {
			// A channel has one copy of the message; its poll id comes
			// from the one snowflake the send issued.
			if m, err = d.storeNewPoll(b, m, mtproto.PEER_CHANNEL, channelId, m.Id, 0, o.DialogMessageId); err != nil {
				return nil, nil, nil, nil, err
			}
		}
		if err = ch.ApplyTTL(m); err != nil {
			return nil, nil, nil, nil, err
		}
		if s.ch.Broadcast {
			m.Post = true
			m.FromId = nil
			// A signed post names its author (channels.toggleSignatures).
			// With signature_profiles it also comes from the author, whose
			// profile the clients then open, showing the sender in place of
			// the signature (tdesktop history_view_bottom_info.cpp:677-685,
			// Android ChatMessageCell.java:18375-18377).
			m.PostAuthor = nil
			if s.signatures && author != "" {
				m.PostAuthor = wrapperspb.String(author)
			}
			if s.signatures && s.signatureProfiles {
				m.FromId = mtproto.MakePeerUser(b.UserId())
			}
		} else if s.monoforum {
			// Who it is from follows from the sublist (routeToSublist):
			// a send_as is ignored (core.telegram.org/api/monoforum).
			m.FromId = nil
		} else {
			if sendAs, err = s.sendAs(b, channelId, o.Message.GetFromId()); err != nil {
				return nil, nil, nil, nil, err
			}
			m.FromRank = nil
			switch {
			case sendAs == channelId:
				// The group itself, for an anonymous admin, signed with
				// the admin's title (Android ChatMessageCell.java:15993).
				m.FromId = mtproto.MakePeerChannel(sendAs)
				m.PostAuthor = nil
				if s.rank != "" {
					m.PostAuthor = wrapperspb.String(s.rank)
				}
			case sendAs != 0:
				// One of the member's channels (task 079).
				m.FromId = mtproto.MakePeerChannel(sendAs)
				m.PostAuthor = nil
			default:
				m.FromId = mtproto.MakePeerUser(b.UserId())
				// The sender's member tag goes with the message, as
				// post_author does (Android ChatMessageCell.java:15999).
				if s.rank != "" {
					m.FromRank = wrapperspb.String(s.rank)
				}
			}
		}
		if s.ch.Broadcast {
			// A post starts with its author's view (task 046): the clients
			// show 1 on a post they have just sent (Android
			// SendMessagesHelper.java:2424, tdesktop history_item.cpp:698,
			// iOS EnqueueMessage.swift:1012, Web K appMessagesManager.ts:
			// 4093). Both are one flag of message.
			m.Views, m.Forwards = wrapperspb.Int32(1), wrapperspb.Int32(0)
		}
		// Mentions: the users of the text's mentions, the author of the
		// message replied to.
		var who []int64
		for _, e := range m.GetEntities() {
			if id := e.GetUserId_INT64(); id != 0 {
				who = append(who, id)
			}
		}
		// A reply is in the thread of the message replied to: the thread
		// that message is in, or the one it starts (task 048).
		var top, topicId int32
		var sublist int64
		if s.monoforum {
			// A message of a monoforum is in a sublist (task 084): no
			// thread, and nobody is mentioned, as the sublist is read by
			// its subscriber and the channel's admins alone.
			if sublist, err = routeToSublist(b, channelId, s, m); err != nil {
				return nil, nil, nil, nil, err
			}
			if s.sublistAdmin {
				sendAs = s.broadcastId
			}
			who = nil
		} else if s.forum {
			var replied int64
			if topicId, replied, err = routeToTopic(b, channelId, s, m, b.Date()); err != nil {
				return nil, nil, nil, nil, err
			}
			if replied != 0 {
				who = append(who, replied)
			}
		} else if r := m.GetReplyTo().GetReplyToMsgId(); r == 0 {
			// A top_msg_id means nothing here: nothing is a topic.
			if m.GetReplyTo().GetReplyToTopId() != nil {
				if replyStandsAlone(m.GetReplyTo()) {
					m.ReplyTo.ReplyToTopId = nil
				} else {
					m.ReplyTo = nil
				}
			}
		} else {
			var replied []struct {
				SenderUserId int64 `db:"sender_user_id"`
				ReplyTopId   int32 `db:"reply_top_id"`
				Deleted      bool  `db:"deleted"`
			}
			if err = b.Tx().QueryRowsPartial(&replied,
				"SELECT sender_user_id, reply_top_id, deleted FROM channel_messages WHERE channel_id = ? AND id = ?", channelId, r); err != nil {
				return nil, nil, nil, nil, err
			}
			alive := len(replied) > 0 && !replied[0].Deleted
			inThread := alive
			if len(replied) > 0 && !alive && !s.ch.Broadcast {
				// A thread outlives its deleted message: tdesktop keeps it
				// open by its root's id and replies to that id
				// (ChatWidget::replyTo, history_view_chat_section.cpp).
				if inThread, err = threadStays(b, channelId, r, replied[0].ReplyTopId); err != nil {
					return nil, nil, nil, nil, err
				}
			}
			switch {
			case !inThread:
				m.ReplyTo = nil
			case !s.ch.Broadcast:
				if alive {
					who = append(who, replied[0].SenderUserId)
				}
				top = r
				m.ReplyTo.ReplyToTopId = nil
				if replied[0].ReplyTopId != 0 {
					top = replied[0].ReplyTopId
					m.ReplyTo.ReplyToTopId = wrapperspb.Int32(top)
				} else if alive {
					// Any message of a post's album is commented in the one
					// thread of the album.
					album, err := discussion.AlbumCopies(b.Tx(), channelId, r)
					if err != nil {
						return nil, nil, nil, nil, err
					}
					if album[0] != r {
						top = album[0]
						m.ReplyTo.ReplyToTopId = wrapperspb.Int32(top)
					}
				}
			}
		}
		if group != nil {
			// A post with comments says so itself, as every view of it
			// (the push, the difference, the dialogs) carries it: the
			// clients show the comments button by it (Android
			// MessageObject.isComments, messageOwner.replies.comments).
			// The history fills in the counts when read.
			m.Replies = mtproto.MakeTLMessageReplies(&mtproto.MessageReplies{
				Comments:  true,
				ChannelId: mtproto.MakeFlagsInt64(group.Id()),
				// The pts of the post itself, which AddPtsUpdate below
				// gives it ("PTS of the message that started this
				// thread", constructor/messageReplies).
				RepliesPts:     ch.Pts() + 1,
				RecentRepliers: []*mtproto.Peer{},
			}).To_MessageReplies()
		}
		var everyone bool
		if everyone, err = mentionsEveryone(b, channelId, s, m, top, queued); err != nil {
			return nil, nil, nil, nil, err
		}
		ch.AddPtsUpdate(mtproto.MakeTLUpdateNewChannelMessage(&mtproto.Update{Message_MESSAGE: m}).To_Update(), 1)
		data, err := jsonx.MarshalToString(m)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		if _, err = b.Tx().Exec("INSERT INTO channel_messages (channel_id, id, sender_user_id, send_as_id, random_id, pts, message_filter_type, message_data, message, reply_top_id, topic_id, saved_peer_id, date2) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			channelId, m.Id, b.UserId(), sendAs, o.RandomId, ch.Pts(), mtproto.GetMediaType(m), data, m.GetMessage(), top, channelbox.TopicColumn(topicId), sublist, b.Date()); err != nil {
			return nil, nil, nil, nil, err
		}
		if !s.monoforum {
			if err = recordPublicForward(b, channelId, m); err != nil {
				return nil, nil, nil, nil, err
			}
		}
		if s.monoforum {
			if err = monoforum.Moved(b.Tx(), channelId, sublist, m.Id, false, s.sublistAdmin, b.Date()); err != nil {
				return nil, nil, nil, nil, err
			}
			if !slices.Contains(sublists, sublist) {
				sublists = append(sublists, sublist)
			}
		}
		for _, id := range who {
			if id == b.UserId() {
				continue
			}
			if _, err = b.Tx().Exec("INSERT IGNORE INTO channel_message_mentions (channel_id, user_id, message_id) VALUES (?, ?, ?)", channelId, id, m.Id); err != nil {
				return nil, nil, nil, nil, err
			}
			if !slices.Contains(mentioned, id) {
				mentioned = append(mentioned, id)
			}
		}
		if everyone {
			if err = mentionAllRows(b, channelId, m.Id); err != nil {
				return nil, nil, nil, nil, err
			}
			mentionAll = append(mentionAll, m.Id)
		}
		sent = append(sent, ChannelSent{RandomId: o.RandomId, Message: m, Pts: ch.Pts()})
		lastTopic = topicId
		if group != nil {
			c, err := postCopy(b, group, channelId, m, copyAlbums)
			if err != nil {
				return nil, nil, nil, nil, err
			}
			disc.Copies = append(disc.Copies, c)
		}
	}
	if channelperm.SlowmodeApplies(s.slowmodeSeconds, s.p.Role) {
		if err = recordSlowmode(b, channelId); err != nil {
			return nil, nil, nil, nil, err
		}
	}
	switch {
	case s.forum:
		err = channelbox.ForumMoved(b, channelId, lastTopic, sent[len(sent)-1].Message.Id)
		b.InvalidateCache(dialog.GetDialogCacheKeyByPeer(b.UserId(), mtproto.PEER_CHANNEL, channelId))
	case s.guest:
		// The group's top message moves; the guest has no dialog with it.
		_, err = b.Tx().Exec("UPDATE channels SET top_message = ? WHERE id = ?", sent[len(sent)-1].Message.Id, channelId)
	default:
		err = movedTo(b, channelId, sent[len(sent)-1].Message.Id)
	}
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if err = d.mentionedGhostsJoin(b, channelId, mentioned, sent[0].Message.Id-1); err != nil {
		return nil, nil, nil, nil, err
	}
	for _, peer := range sublists {
		if err = d.showToSublistSides(b, channelId, s, peer); err != nil {
			return nil, nil, nil, nil, err
		}
	}
	if !s.ch.Broadcast && !s.monoforum {
		if err = d.antispamCheck(b, channelId, s, sent); err != nil {
			return nil, nil, nil, nil, err
		}
		// A member who writes to the supergroup is one of its viewers of
		// the day (task 103); a guest of a discussion group is no member.
		if !s.guest {
			if err = channelstats.Reader(b.Tx(), channelId, b.UserId(), b.Date()); err != nil {
				return nil, nil, nil, nil, err
			}
		}
	}
	if disc != nil && len(disc.Copies) > 0 {
		if _, err = b.Tx().Exec("UPDATE channels SET top_message = ? WHERE id = ?", disc.Copies[len(disc.Copies)-1].Message.Id, disc.GroupId); err != nil {
			return nil, nil, nil, nil, err
		}
	}
	return sent, mentioned, mentionAll, disc, nil
}

// mentionsEveryone tells whether the "@all" of m, which b's owner (s) sends
// to the channel in the thread top (0: none), mentions every member (task
// 119, ADR 0076). It counts in a group alone: not in a broadcast channel, a
// monoforum, nor the comments of a post (a thread whose top is the copy of a
// post in its discussion group, task 048); and not in a forward. The sender
// needs the right (channelperm.MentionAll), and the group at most
// mentionall.MaxMembers members, else CHAT_SEND_MENTION_ALL_FORBIDDEN; a
// message off a schedule queue goes out without the mention instead.
func mentionsEveryone(b *userbox.Box, channelId int64, s *sender, m *mtproto.Message, top int32, queued bool) (bool, error) {
	if s.ch.Broadcast || s.monoforum || !mentionall.In(m) {
		return false, nil
	}
	if comments, err := inComments(b, channelId, m, top); err != nil || comments {
		return false, err
	}
	err := s.can(channelperm.MentionAll, b.Date())
	if err == nil && s.members > mentionall.MaxMembers {
		err = channelperm.ErrChatSendMentionAllForbidden
	}
	switch {
	case err == nil:
		return true, nil
	case queued:
		return false, nil
	}
	return false, err
}

// inComments tells whether m, in the thread top (0: none) of the channel, is
// a comment of a post: it replies to the copy of a post in the discussion
// group, or is in the thread of one. In a forum the thread is the topic, and
// the copy is replied to directly.
func inComments(b *userbox.Box, channelId int64, m *mtproto.Message, top int32) (bool, error) {
	var ids []any
	for _, id := range []int32{top, m.GetReplyTo().GetReplyToMsgId(), m.GetReplyTo().GetReplyToTopId().GetValue()} {
		if id != 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return false, nil
	}
	var posts []int32
	err := b.Tx().QueryRowsPartial(&posts,
		"SELECT post_id FROM channel_discussion_posts WHERE group_id = ? AND group_message_id IN (?"+strings.Repeat(", ?", len(ids)-1)+") LIMIT 1",
		append([]any{channelId}, ids...)...)
	return len(posts) > 0, err
}

// mentionAllRows writes the rows of channel_message_mentions of message id's
// "@all": one for each member in the group now but b's owner, the hidden
// ones (the support ghost, ADR 0048) and the bots, which a mention would
// hand every message of the group in privacy mode. A member mentioned by
// name already has the row. The pushes of the message decide alike
// (channel.MentionedByAll).
func mentionAllRows(b *userbox.Box, channelId int64, id int32) error {
	_, err := b.Tx().Exec("INSERT IGNORE INTO channel_message_mentions (channel_id, user_id, message_id)"+
		" SELECT p.channel_id, p.user_id, ? FROM channel_participants p"+
		" WHERE p.channel_id = ? AND p.state = ? AND p.user_id <> ? AND p.hidden = 0"+
		" AND NOT EXISTS (SELECT 1 FROM users u WHERE u.id = p.user_id AND u.is_bot = 1)",
		id, channelId, channelperm.StateIn, b.UserId())
	return err
}

// threadStays tells whether the deleted message id of a supergroup, itself
// a reply in the thread top (0: it was in none), leaves a thread to reply
// in.
func threadStays(b *userbox.Box, channelId int64, id, top int32) (bool, error) {
	if top != 0 {
		return true, nil
	}
	var replies []int32
	if err := b.Tx().QueryRowsPartial(&replies,
		"SELECT id FROM channel_messages WHERE channel_id = ? AND reply_top_id = ? AND deleted = 0 LIMIT 1", channelId, id); err != nil {
		return false, err
	}
	return len(replies) > 0, nil
}

// routeToTopic puts m in its topic of the forum and writes its reply_to as
// the clients read it (Android MessageObject.getTopicId, tdesktop
// HistoryItem::topicRootId): in a topic other than General forum_topic is
// set, and reply_to_msg_id is the topic's id or, for a reply within the
// topic, the message replied to with reply_to_top_id the topic; in General
// neither. The topic comes from the message replied to; if that is gone,
// from top_msg_id (core.telegram.org/api/forum); else General. A reply to a
// message of another topic names the forum as reply_to_peer_id (tdesktop
// data_histories.cpp:75-77, Android SendMessagesHelper.java:4947-4953): it
// stays in the topic of top_msg_id. It returns the topic and the author of
// the message replied to (0 for none).
// TOPIC_ID_INVALID for a topic that never was, TOPIC_DELETED for a deleted
// one, TOPIC_CLOSED for a closed one unless its author or one who manages
// topics writes (tdesktop data_peer_values.cpp:207).
func routeToTopic(b *userbox.Box, channelId int64, s *sender, m *mtproto.Message, now int64) (int32, int64, error) {
	h := m.GetReplyTo()
	r, top := h.GetReplyToMsgId(), h.GetReplyToTopId().GetValue()
	external := h.GetReplyToPeerId().GetChannelId() == channelId
	topicId := int32(channelbox.GeneralTopicId)
	if top != 0 {
		topicId = top
	}
	var author int64
	if r != 0 {
		var replied []struct {
			SenderUserId int64 `db:"sender_user_id"`
			TopicId      int32 `db:"topic_id"`
		}
		if err := b.Tx().QueryRowsPartial(&replied,
			"SELECT sender_user_id, topic_id FROM channel_messages WHERE channel_id = ? AND id = ? AND deleted = 0", channelId, r); err != nil {
			return 0, 0, err
		}
		if len(replied) == 0 {
			r = 0
		} else {
			if !external {
				topicId = max(replied[0].TopicId, channelbox.GeneralTopicId)
			}
			if r != topicId {
				author = replied[0].SenderUserId
			} else {
				r = 0
			}
		}
	}
	if r == 0 && external {
		h.ReplyToPeerId = nil
	}
	var rows []struct {
		Creator int64 `db:"creator_user_id"`
		Closed  bool  `db:"closed"`
		Deleted bool  `db:"deleted"`
	}
	if err := b.Tx().QueryRowsPartial(&rows, "SELECT creator_user_id, closed, deleted FROM channel_forum_topics WHERE channel_id = ? AND topic_id = ?", channelId, topicId); err != nil {
		return 0, 0, err
	}
	switch {
	case len(rows) == 0:
		return 0, 0, mtproto.ErrTopicIdInvalid
	case rows[0].Deleted:
		return 0, 0, mtproto.ErrTopicDeleted
	case rows[0].Closed && rows[0].Creator != b.UserId() && !topicManager(s, now):
		return 0, 0, mtproto.ErrTopicClosed
	}
	if topicId == channelbox.GeneralTopicId {
		if h != nil {
			h.ForumTopic = false
			h.ReplyToTopId = nil
		}
		if r == 0 && !replyStandsAlone(h) {
			m.ReplyTo = nil
		}
		return topicId, author, nil
	}
	if h == nil {
		h = mtproto.MakeTLMessageReplyHeader(&mtproto.MessageReplyHeader{}).To_MessageReplyHeader()
		m.ReplyTo = h
	}
	h.ForumTopic = true
	h.ReplyToTopId = nil
	id := topicId
	if r != 0 {
		id = r
		h.ReplyToTopId = wrapperspb.Int32(topicId)
	}
	h.ReplyToMsgId, h.ReplyToMsgId_INT32, h.ReplyToMsgId_FLAGINT32 = id, id, mtproto.MakeFlagsInt32(id)
	return topicId, author, nil
}

// replyStandsAlone tells whether a reply header without a message of this
// chat says what it replies to: a story, or a message of another chat, whose
// origin is reply_from (bff otherChatReply).
func replyStandsAlone(h *mtproto.MessageReplyHeader) bool {
	return h.GetPredicateName() == mtproto.Predicate_messageReplyStoryHeader || h.GetReplyFrom() != nil
}

// topicManager tells whether s manages the topics: the creator, an admin
// with manage_topics (Android ChatObject.canManageTopics).
func topicManager(s *sender, now int64) bool {
	return s.p.Role == channelperm.RoleCreator ||
		s.p.Role == channelperm.RoleAdmin && s.can(channelperm.ManageTopics, now) == nil
}

// Discussion is what a post wrote into the discussion group of its channel:
// the copy of each message (task 048).
type Discussion struct {
	GroupId int64
	Copies  []ChannelSent
}

// linkedGroup is the discussion group of a broadcast channel, 0 for none.
func linkedGroup(b *userbox.Box, channelId int64) (int64, error) {
	var linked []int64
	if err := b.Tx().QueryRowsPartial(&linked,
		"SELECT linked_chat_id FROM channels WHERE id = ? AND broadcast = 1 AND deleted = 0", channelId); err != nil {
		return 0, err
	}
	if len(linked) == 0 {
		return 0, nil
	}
	return linked[0], nil
}

// recordPublicForward records the message m just written to the channel or
// supergroup channelId when it is a forward of a post of a broadcast
// channel, or shares a story of a channel, for the list of the public
// forwards of the post or the story (task 103, stats.getMessagePublicForwards
// and stats.getStoryPublicForwards). Whether the channel is public is read
// when they are listed, as its name comes and goes. A post forwarded has
// fwd_from with its channel and channel_post (messages.forwardMessages); the
// automatic copy in the discussion group is written by postCopy, not here.
// A sublist of a monoforum is never public, and the caller leaves it out.
func recordPublicForward(b *userbox.Box, channelId int64, m *mtproto.Message) error {
	fwd := m.GetFwdFrom()
	if from, post := fwd.GetFromId().GetChannelId(), fwd.GetChannelPost().GetValue(); from != 0 && post != 0 {
		return channelstats.PublicForward(b.Tx(), channelstats.ForwardPost, mtproto.PEER_CHANNEL, from, post, channelId, m.Id, b.Date())
	}
	media := m.GetMedia()
	if media.GetPredicateName() == mtproto.Predicate_messageMediaStory && !media.GetViaMention() {
		if from := media.GetPeer().GetChannelId(); from != 0 && media.GetId() != 0 {
			return channelstats.PublicForward(b.Tx(), channelstats.ForwardStory, mtproto.PEER_CHANNEL, from, media.GetId(), channelId, m.Id, b.Date())
		}
	}
	return nil
}

// postCopy writes the copy of post m of channelId into its discussion
// group, locked: from the channel and forwarded from it
// (core.telegram.org/api/discussion: the thread of the "automatically
// forwarded channel message"), with the post's text and media. Its thread
// is the post's comments. The copies of an album are an album of their own,
// as forwarded ones are: albums maps the posts' grouped_id to the copies',
// since Web keeps the messages of a grouped_id together whatever the chat
// (tweb appMessagesManager.groupedMessagesStorage).
func postCopy(b *userbox.Box, group *channelbox.Channel, channelId int64, post *mtproto.Message, albums map[int64]int64) (ChannelSent, error) {
	m := proto.Clone(post).(*mtproto.Message)
	from := mtproto.MakePeerChannel(channelId)
	m.Id = group.NextMessageId()
	m.PeerId = mtproto.MakePeerChannel(group.Id())
	m.FromId = from
	m.Post = false
	m.ReplyTo = nil
	m.Replies = nil
	m.Views, m.Forwards = nil, nil
	m.Pinned = false
	if album := post.GetGroupedId().GetValue(); album != 0 {
		if albums[album] == 0 {
			albums[album] = rand.Int64N(math.MaxInt64) + 1 //nolint:gosec // an id, not a secret
		}
		m.GroupedId = mtproto.MakeFlagsInt64(albums[album])
	}
	if err := group.ApplyTTL(m); err != nil {
		return ChannelSent{}, err
	}
	m.FwdFrom = mtproto.MakeTLMessageFwdHeader(&mtproto.MessageFwdHeader{
		FromId:         from,
		Date:           post.Date,
		ChannelPost:    mtproto.MakeFlagsInt32(post.Id),
		SavedFromPeer:  from,
		SavedFromMsgId: mtproto.MakeFlagsInt32(post.Id),
	}).To_MessageFwdHeader()
	group.AddPtsUpdate(mtproto.MakeTLUpdateNewChannelMessage(&mtproto.Update{Message_MESSAGE: m}).To_Update(), 1)
	data, err := jsonx.MarshalToString(m)
	if err != nil {
		return ChannelSent{}, err
	}
	if _, err = b.Tx().Exec("INSERT INTO channel_messages (channel_id, id, sender_user_id, pts, message_filter_type, message_data, message, date2) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		group.Id(), m.Id, b.UserId(), group.Pts(), mtproto.GetMediaType(m), data, m.GetMessage(), b.Date()); err != nil {
		return ChannelSent{}, err
	}
	if _, err = b.Tx().Exec("INSERT INTO channel_discussion_posts (channel_id, post_id, group_id, group_message_id) VALUES (?, ?, ?, ?)",
		channelId, post.Id, group.Id(), m.Id); err != nil {
		return ChannelSent{}, err
	}
	return ChannelSent{Message: m, Pts: group.Pts()}, nil
}

// serviceMoved is movedTo for a service message without a topic: in a forum
// it goes to General, and the read mark of the dialog, which every topic
// counts from, stays (task 067).
func serviceMoved(b *userbox.Box, channelId int64, last int32) error {
	var forum []bool
	if err := b.Tx().QueryRowsPartial(&forum, "SELECT forum FROM channels WHERE id = ?", channelId); err != nil {
		return err
	}
	if len(forum) > 0 && forum[0] {
		b.InvalidateCache(dialog.GetDialogCacheKeyByPeer(b.UserId(), mtproto.PEER_CHANNEL, channelId))
		return channelbox.ForumMoved(b, channelId, channelbox.GeneralTopicId, last)
	}
	return movedTo(b, channelId, last)
}

// movedTo moves the channel's top message to last, b's owner's message, and
// the owner's dialog with it, read.
func movedTo(b *userbox.Box, channelId int64, last int32) error {
	if _, err := b.Tx().Exec("UPDATE channels SET top_message = ? WHERE id = ?", last, channelId); err != nil {
		return err
	}
	b.InvalidateCache(dialog.GetDialogCacheKeyByPeer(b.UserId(), mtproto.PEER_CHANNEL, channelId))
	res, err := b.Tx().Exec("UPDATE dialogs SET top_message = ?, read_inbox_max_id = ?, date2 = ?, deleted = 0 WHERE user_id = ? AND peer_type = ? AND peer_id = ?",
		last, last, b.Date(), b.UserId(), mtproto.PEER_CHANNEL, channelId)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		if _, err = b.Tx().Exec("INSERT INTO dialogs (user_id, peer_type, peer_id, peer_dialog_id, top_message, read_inbox_max_id, draft_message_data, date2) VALUES (?, ?, ?, ?, ?, ?, 'null', ?)",
			b.UserId(), mtproto.PEER_CHANNEL, channelId, mtproto.MakePeerDialogId(mtproto.PEER_CHANNEL, channelId), last, last, b.Date()); err != nil {
			return err
		}
	}
	return nil
}

// EmitChannelPush adds the push of the new messages of the channel to its
// members (sync.pushChannelUpdates, keyed by the channel). mentionAll are the
// messages whose "@all" mentions every member (task 119): the event names
// them instead of listing the members.
func (d *Dao) EmitChannelPush(b *userbox.Box, channelId, permAuthKeyId int64, sent []ChannelSent, mentioned []int64, mentionAll []int32) error {
	updates := make([]*mtproto.Update, 0, len(sent))
	for _, s := range sent {
		updates = append(updates, mtproto.MakeTLUpdateNewChannelMessage(&mtproto.Update{Message_MESSAGE: s.Message, Pts_INT32: s.Pts, PtsCount: 1}).To_Update())
	}
	in := &sync.TLSyncPushChannelUpdates{
		ChannelId:     channelId,
		FromId:        b.UserId(),
		FromAuthKeyId: permAuthKeyId,
		Mentioned:     mentioned,
		Updates:       mtproto.MakeUpdatesByUpdates(updates...),
		MentionAll:    mentionAll,
	}
	data, err := jsonx.Marshal(in)
	if err != nil {
		return err
	}
	b.Emit(userbox.Event{Topic: d.Topics.Sync, Recipient: channelId, Method: string(proto.MessageName(in)), Data: data})
	return nil
}

// InvitedToChannel shows the channel in b's owner's dialogs when it is in
// it (inbox.channelInvitedToInbox, task 041): the dialog is read up to the
// last message of the moment it was added, as a join leaves it; what came
// after, before this event, stays unread. It tells whether the owner is in
// the channel.
func (d *Dao) InvitedToChannel(b *userbox.Box, channelId int64) (bool, error) {
	side, err := monoforum.SideOf(b.Tx(), channelId)
	if err != nil {
		return false, err
	}
	if side.Monoforum {
		return shownMonoforum(b, channelId, side)
	}
	var rows []struct {
		Top  int32 `db:"top_message"`
		Read int32 `db:"read_max"`
	}
	if err := b.Tx().QueryRowsPartial(&rows,
		"SELECT c.top_message, (SELECT COALESCE(MAX(m.id), 0) FROM channel_messages m WHERE m.channel_id = c.id AND m.date2 <= p.`date`) AS read_max"+
			" FROM channels c JOIN channel_participants p ON p.channel_id = c.id AND p.user_id = ? AND p.state = 0 WHERE c.id = ? AND c.deleted = 0",
		b.UserId(), channelId); err != nil {
		return false, err
	}
	if len(rows) == 0 {
		return false, nil
	}
	return true, showChannelDialog(b, channelId, rows[0].Top, min(rows[0].Read, rows[0].Top))
}

// shownMonoforum shows the monoforum in the dialogs of b's owner when it
// may open it (task 084): an admin of the direct messages a sublist has a
// new message for, a subscriber the channel answered. Nobody is in a
// monoforum, so there is no moment of joining to read up to: an admin's
// unread is counted from the sublists, and a subscriber keeps the mark its
// dialog had. It tells whether the owner may open it.
func shownMonoforum(b *userbox.Box, channelId int64, side monoforum.Side) (bool, error) {
	m, err := monoforum.MemberOf(b.Tx(), side.LinkedId, b.UserId(), b.Date())
	if err != nil || !m.Access {
		return false, err
	}
	var top []int32
	if err = b.Tx().QueryRowsPartial(&top, "SELECT top_message FROM channels WHERE id = ? AND deleted = 0", channelId); err != nil || len(top) == 0 {
		return false, err
	}
	return true, showChannelDialog(b, channelId, top[0], 0)
}

// JoinedHidden shows the channel in the dialogs of b's owner, a ghost that
// joined it hidden (inbox.channelJoinedHiddenToInbox, ADR 0048): read up to
// readMax, what was there before the mention that brought it in, so that
// the mention and what came after stay unread. It tells whether the owner
// is in the channel.
func (d *Dao) JoinedHidden(b *userbox.Box, channelId int64, readMax int32) (bool, error) {
	var top []int32
	if err := b.Tx().QueryRowsPartial(&top,
		"SELECT c.top_message FROM channels c JOIN channel_participants p ON p.channel_id = c.id AND p.user_id = ? AND p.state = 0 WHERE c.id = ? AND c.deleted = 0",
		b.UserId(), channelId); err != nil {
		return false, err
	}
	if len(top) == 0 {
		return false, nil
	}
	return true, showChannelDialog(b, channelId, top[0], min(max(readMax, 0), top[0]))
}

// showChannelDialog writes b's owner's dialog with the channel: its last
// message top, read up to read at least.
func showChannelDialog(b *userbox.Box, channelId int64, top, read int32) error {
	b.InvalidateCache(dialog.GetDialogCacheKeyByPeer(b.UserId(), mtproto.PEER_CHANNEL, channelId))
	res, err := b.Tx().Exec("UPDATE dialogs SET top_message = ?, read_inbox_max_id = GREATEST(read_inbox_max_id, ?), date2 = ?, deleted = 0 WHERE user_id = ? AND peer_type = ? AND peer_id = ?",
		top, read, b.Date(), b.UserId(), mtproto.PEER_CHANNEL, channelId)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil || n > 0 {
		return err
	}
	_, err = b.Tx().Exec("INSERT INTO dialogs (user_id, peer_type, peer_id, peer_dialog_id, top_message, read_inbox_max_id, draft_message_data, date2) VALUES (?, ?, ?, ?, ?, ?, 'null', ?)",
		b.UserId(), mtproto.PEER_CHANNEL, channelId, mtproto.MakePeerDialogId(mtproto.PEER_CHANNEL, channelId), top, read, b.Date())
	return err
}
