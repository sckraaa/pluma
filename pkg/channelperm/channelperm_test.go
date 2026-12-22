package channelperm

import (
	"fmt"
	"math"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

const now = int32(1_800_000_000)

var (
	supergroup = Channel{}
	broadcast  = Channel{Broadcast: true}
	member     = Participant{Role: RoleMember, State: StateIn}
	creator    = Participant{Role: RoleCreator, State: StateIn}
)

func admin(rights int32) Participant {
	return Participant{Role: RoleAdmin, State: StateIn, AdminRights: rights}
}

func restricted(rights, until int32) Participant {
	return Participant{Role: RoleMember, State: StateIn, BannedRights: rights, UntilDate: until}
}

var allActions = []Action{SendPlain, SendPhotos, SendVideos, SendRoundVideos, SendAudios, SendVoices, SendDocs,
	SendStickers, SendGifs, SendGames, SendInline, SendPolls, SendMedia, EmbedLinks, EditOthers, DeleteOthers, PinMessages,
	InviteUsers, ChangeInfo, BanUsers, AddAdmins, ManageCall, ManageTopics, MentionAll}

// check compares the errors by their text: Can answers with the errors of
// mtproto, which the clients read by text.
func check(t *testing.T, name string, got, want error) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%s: %v, want %v", name, got, want)
	}
}

// The creator does everything, in a channel of either kind, whatever the
// default restrictions.
func TestCreator(t *testing.T) {
	for _, ch := range []Channel{supergroup, broadcast, {Default: math.MaxInt32}} {
		for _, a := range allActions {
			check(t, "creator", Can(ch, creator, a, now), nil)
		}
	}
}

// Out of the channel, nothing: left and kicked get CHANNEL_PRIVATE, whatever
// the role they had.
func TestOutOfTheChannel(t *testing.T) {
	for _, state := range []int32{StateLeft, StateKicked} {
		for _, p := range []Participant{member, creator, admin(math.MaxInt32)} {
			p.State = state
			check(t, "out", Can(supergroup, p, SendPlain, now), mtproto.ErrChannelPrivate)
		}
	}
}

// Each admin right allows its action and only it; an admin of a supergroup
// sends anything, of a broadcast channel with post_messages only, and the
// restrictions of members do not apply to admins.
func TestAdminRights(t *testing.T) {
	bits := map[Action]int32{
		EditOthers: mtproto.ADMIN_EDIT_MESSAGES, DeleteOthers: mtproto.ADMIN_DELETE_MESSAGES,
		PinMessages: mtproto.ADMIN_PIN_MESSAGES, InviteUsers: mtproto.ADMIN_INVITE_USERS,
		ChangeInfo: mtproto.ADMIN_CHANGE_INFO, BanUsers: mtproto.ADMIN_BAN_USERS,
		AddAdmins: mtproto.ADMIN_ADD_ADMINS, ManageCall: mtproto.ADMIN_MANAGE_CALL,
		ManageTopics: mtproto.ADMIN_MANAGE_TOPICS,
	}
	for a, bit := range bits {
		check(t, "with the right", Can(supergroup, admin(bit), a, now), nil)
		check(t, "with every other right", Can(supergroup, admin(math.MaxInt32&^bit), a, now), mtproto.ErrChatAdminRequired)
	}
	everything := Channel{Default: math.MaxInt32}
	for a := range sendBits {
		check(t, "supergroup admin sends", Can(everything, admin(mtproto.ADMIN_OTHER), a, now), nil)
		check(t, "broadcast admin without post_messages", Can(broadcast, admin(mtproto.ADMIN_EDIT_MESSAGES), a, now), mtproto.ErrChatWriteForbidden)
		check(t, "broadcast admin with post_messages", Can(broadcast, admin(mtproto.ADMIN_POST_MESSAGES), a, now), nil)
	}
	// Pinning in a broadcast channel: pin_messages, or edit_messages as the
	// clients allow it.
	check(t, "broadcast pin by an editor", Can(broadcast, admin(mtproto.ADMIN_EDIT_MESSAGES), PinMessages, now), nil)
	check(t, "supergroup pin by an editor", Can(supergroup, admin(mtproto.ADMIN_EDIT_MESSAGES), PinMessages, now), mtproto.ErrChatAdminRequired)
}

// A member of a broadcast channel only reads.
func TestBroadcastMember(t *testing.T) {
	for _, a := range allActions {
		want := mtproto.ErrChatAdminRequired
		if _, send := sendBits[a]; send {
			want = mtproto.ErrChatWriteForbidden
		}
		check(t, "broadcast member", Can(broadcast, member, a, now), want)
	}
}

// A member of a broadcast group only reads, whatever the default
// restrictions say; its admins send without post_messages, as in a
// supergroup, and do what their rights allow.
func TestGigagroup(t *testing.T) {
	giga := Channel{Gigagroup: true}
	for _, a := range allActions {
		want := mtproto.ErrChatAdminRequired
		if _, send := sendBits[a]; send {
			want = mtproto.ErrChatWriteForbidden
		}
		check(t, "gigagroup member", Can(giga, member, a, now), want)
		check(t, "gigagroup creator", Can(giga, creator, a, now), nil)
	}
	for a := range sendBits {
		check(t, "gigagroup admin", Can(giga, admin(mtproto.ADMIN_BAN_USERS), a, now), nil)
	}
	check(t, "gigagroup admin's right", Can(giga, admin(mtproto.ADMIN_BAN_USERS), BanUsers, now), nil)
	check(t, "gigagroup admin without the right", Can(giga, admin(mtproto.ADMIN_BAN_USERS), InviteUsers, now), mtproto.ErrChatAdminRequired)
}

// A member of a supergroup does what no restriction forbids; each flag of
// chatBannedRights forbids its action with its own error, send_messages
// every message, send_media every kind of media; the default restrictions
// and the member's own add up; admin-only actions stay forbidden.
func TestMemberRestrictions(t *testing.T) {
	for _, a := range []Action{SendPlain, SendPhotos, SendStickers, SendPolls, PinMessages, InviteUsers, ChangeInfo, ManageTopics} {
		check(t, "free member", Can(supergroup, member, a, now), nil)
	}
	for _, a := range []Action{EditOthers, DeleteOthers, BanUsers, AddAdmins, ManageCall} {
		check(t, "admin-only", Can(supergroup, member, a, now), mtproto.ErrChatAdminRequired)
	}
	for a, s := range sendBits {
		if s.banned != 0 {
			check(t, "own flag", Can(supergroup, restricted(s.banned, 0), a, now), s.err)
			check(t, "default flag", Can(Channel{Default: s.banned}, member, a, now), s.err)
		}
		check(t, "send_messages", Can(supergroup, restricted(mtproto.BANNED_SEND_MESSAGES, 0), a, now), mtproto.ErrChatWriteForbidden)
		want := error(nil)
		if s.media {
			want = s.err
		}
		check(t, "send_media", Can(supergroup, restricted(mtproto.BANNED_SEND_MEDIA, 0), a, now), want)
	}
	for a, bit := range memberBits {
		check(t, "own member flag", Can(supergroup, restricted(bit, 0), a, now), mtproto.ErrChatAdminRequired)
		check(t, "default member flag", Can(Channel{Default: bit}, member, a, now), mtproto.ErrChatAdminRequired)
	}
	// Photos forbidden by default, stickers by the member's own restriction.
	both := restricted(mtproto.BANNED_SEND_STICKERS, 0)
	ch := Channel{Default: mtproto.BANNED_SEND_PHOTOS}
	check(t, "default part", Can(ch, both, SendPhotos, now), mtproto.ErrChatSendPhotosForbidden)
	check(t, "own part", Can(ch, both, SendStickers, now), mtproto.ErrChatSendStickersForbidden)
	check(t, "neither", Can(ch, both, SendPlain, now), nil)
}

// A restriction is over at its until_date; 0 and Int32.max are for good.
// The default restrictions have no date.
func TestUntilDate(t *testing.T) {
	stickers := mtproto.BANNED_SEND_STICKERS
	check(t, "running", Can(supergroup, restricted(int32(stickers), now+60), SendStickers, now), mtproto.ErrChatSendStickersForbidden)
	check(t, "over", Can(supergroup, restricted(int32(stickers), now-1), SendStickers, now), nil)
	check(t, "at its date", Can(supergroup, restricted(int32(stickers), now), SendStickers, now), nil)
	check(t, "for good (0)", Can(supergroup, restricted(int32(stickers), 0), SendStickers, now), mtproto.ErrChatSendStickersForbidden)
	check(t, "for good (max)", Can(supergroup, restricted(int32(stickers), math.MaxInt32), SendStickers, now), mtproto.ErrChatSendStickersForbidden)
	over := restricted(int32(stickers), now-1)
	check(t, "default after the own is over", Can(Channel{Default: int32(stickers)}, over, SendStickers, now), mtproto.ErrChatSendStickersForbidden)
}

// The until_date a client sends: under 30 seconds or over 366 days from
// now is for good.
func TestUntilDateOfARequest(t *testing.T) {
	for _, c := range []struct{ in, want int32 }{
		{0, math.MaxInt32},
		{now + 29, math.MaxInt32},
		{now + 30, now + 30},
		{now + 86400, now + 86400},
		{now + 366*86400, now + 366*86400},
		{now + 366*86400 + 1, math.MaxInt32},
		{now - 10, math.MaxInt32},
		{math.MaxInt32, math.MaxInt32},
	} {
		if got := UntilDate(c.in, now); got != c.want {
			t.Errorf("UntilDate(%d) = %d, want %d", c.in-now, got, c.want)
		}
	}
}

func document(attrs ...*mtproto.DocumentAttribute) *mtproto.Message {
	return &mtproto.Message{Media: mtproto.MakeTLMessageMediaDocument(&mtproto.MessageMedia{
		Document: mtproto.MakeTLDocument(&mtproto.Document{Attributes: attrs}).To_Document(),
	}).To_MessageMedia()}
}

// The kind of a message is the action that sending it is.
func TestMessageActions(t *testing.T) {
	filename := mtproto.MakeTLDocumentAttributeFilename(&mtproto.DocumentAttribute{FileName: "a.mp4"}).To_DocumentAttribute()
	video := mtproto.MakeTLDocumentAttributeVideo(&mtproto.DocumentAttribute{}).To_DocumentAttribute()
	round := mtproto.MakeTLDocumentAttributeVideo(&mtproto.DocumentAttribute{RoundMessage: true}).To_DocumentAttribute()
	audio := mtproto.MakeTLDocumentAttributeAudio(&mtproto.DocumentAttribute{}).To_DocumentAttribute()
	voice := mtproto.MakeTLDocumentAttributeAudio(&mtproto.DocumentAttribute{Voice: true}).To_DocumentAttribute()
	sticker := mtproto.MakeTLDocumentAttributeSticker(&mtproto.DocumentAttribute{}).To_DocumentAttribute()
	animated := mtproto.MakeTLDocumentAttributeAnimated(&mtproto.DocumentAttribute{}).To_DocumentAttribute()
	media := func(m *mtproto.MessageMedia) *mtproto.Message { return &mtproto.Message{Media: m} }
	for _, c := range []struct {
		name string
		m    *mtproto.Message
		want []Action
	}{
		{"text", &mtproto.Message{Message: "hi"}, []Action{SendPlain}},
		{"text with a preview", media(mtproto.MakeTLMessageMediaWebPage(&mtproto.MessageMedia{}).To_MessageMedia()), []Action{SendPlain}},
		{"photo", media(mtproto.MakeTLMessageMediaPhoto(&mtproto.MessageMedia{}).To_MessageMedia()), []Action{SendPhotos}},
		{"file", document(filename), []Action{SendDocs}},
		{"video", document(filename, video), []Action{SendVideos}},
		{"round video", document(round), []Action{SendRoundVideos}},
		{"music", document(filename, audio), []Action{SendAudios}},
		{"a track of the Music section", media(mtproto.MakeTLMessageMediaPlumaTrack(&mtproto.MessageMedia{}).To_MessageMedia()), []Action{SendAudios}},
		{"its album", media(mtproto.MakeTLMessageMediaPlumaAlbum(&mtproto.MessageMedia{}).To_MessageMedia()), []Action{SendAudios}},
		{"its playlist", media(mtproto.MakeTLMessageMediaPlumaPlaylist(&mtproto.MessageMedia{}).To_MessageMedia()), []Action{SendAudios}},
		{"voice", document(voice), []Action{SendVoices}},
		{"sticker", document(sticker, filename), []Action{SendStickers}},
		{"gif", document(video, animated), []Action{SendGifs}},
		{"poll", media(mtproto.MakeTLMessageMediaPoll(&mtproto.MessageMedia{}).To_MessageMedia()), []Action{SendPolls}},
		{"game", media(mtproto.MakeTLMessageMediaGame(&mtproto.MessageMedia{}).To_MessageMedia()), []Action{SendGames}},
		{"widget", media(mtproto.MakeTLMessageMediaWidget(&mtproto.MessageMedia{}).To_MessageMedia()), []Action{SendPhotos}},
		{"dice", media(mtproto.MakeTLMessageMediaDice(&mtproto.MessageMedia{}).To_MessageMedia()), []Action{SendStickers}},
		{"location", media(mtproto.MakeTLMessageMediaGeo(&mtproto.MessageMedia{}).To_MessageMedia()), []Action{SendMedia}},
		{"contact", media(mtproto.MakeTLMessageMediaContact(&mtproto.MessageMedia{}).To_MessageMedia()), []Action{SendMedia}},
		{"through a bot", &mtproto.Message{Message: "hi", ViaBotId: wrapperspb.Int64(7)}, []Action{SendPlain, SendInline}},
	} {
		if got := MessageActions(c.m); fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// The creator gives every right, an admin with add_admins its own, others
// none.
func TestGrantable(t *testing.T) {
	mine := mtproto.ADMIN_ADD_ADMINS | mtproto.ADMIN_PIN_MESSAGES
	for _, c := range []struct {
		name string
		p    Participant
		want int32
	}{
		{"creator", creator, AdminMask},
		{"admin with add_admins", admin(mine), mine},
		{"admin without add_admins", admin(mtproto.ADMIN_PIN_MESSAGES), 0},
		{"member", member, 0},
		{"left creator", Participant{Role: RoleCreator, State: StateLeft}, 0},
	} {
		if got := Grantable(supergroup, c.p, now); got != c.want {
			t.Errorf("%s: %b, want %b", c.name, got, c.want)
		}
	}
}

func TestBlockedChannel(t *testing.T) {
	blocked := Channel{Broadcast: false, Blocked: true}
	for _, p := range []Participant{member, creator, admin(math.MaxInt32)} {
		for _, a := range []Action{SendPlain, InviteUsers, ChangeInfo, PinMessages} {
			check(t, "blocked", Can(blocked, p, a, now), mtproto.ErrChannelPrivate)
		}
	}
}

// The statistics: the creator in the channel, an admin with post_messages
// in a broadcast channel, with ban_users in a supergroup (a broadcast group
// too); nobody else, nobody out of the channel, nothing in the direct
// messages of a channel or a blocked one.
func TestCanViewStats(t *testing.T) {
	gigagroup := Channel{Gigagroup: true}
	left := creator
	left.State = StateLeft
	kicked := admin(math.MaxInt32)
	kicked.State = StateKicked
	for _, c := range []struct {
		name string
		ch   Channel
		p    Participant
		want bool
	}{
		{"creator of a channel", broadcast, creator, true},
		{"creator of a supergroup", supergroup, creator, true},
		{"creator who left", broadcast, left, false},
		{"kicked admin", supergroup, kicked, false},
		{"channel admin who posts", broadcast, admin(mtproto.ADMIN_POST_MESSAGES), true},
		{"channel admin who does not post", broadcast, admin(CreatorRights &^ mtproto.ADMIN_POST_MESSAGES), false},
		{"group admin who bans", supergroup, admin(mtproto.ADMIN_BAN_USERS), true},
		{"group admin who does not ban", supergroup, admin(CreatorRights &^ mtproto.ADMIN_BAN_USERS), false},
		{"broadcast group admin who bans", gigagroup, admin(mtproto.ADMIN_BAN_USERS), true},
		{"channel subscriber", broadcast, member, false},
		{"group member", supergroup, member, false},
		{"direct messages", Channel{Monoforum: true}, creator, false},
		{"blocked", Channel{Broadcast: true, Blocked: true}, creator, false},
	} {
		if got := CanViewStats(c.ch, c.p); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// "@all" (task 119, ADR 0076): every member by default; mention_all of the
// default rights leaves it to the creator and the admins, whatever their
// admin rights; mention_all of a member's own restriction to all but that
// member, until its date.
func TestMentionAll(t *testing.T) {
	adminsOnly := Channel{Default: MentionAllBanned}
	check(t, "member", Can(supergroup, member, MentionAll, now), nil)
	check(t, "member, admins only", Can(adminsOnly, member, MentionAll, now), ErrChatSendMentionAllForbidden)
	check(t, "admin, admins only", Can(adminsOnly, admin(0), MentionAll, now), nil)
	check(t, "creator, admins only", Can(adminsOnly, creator, MentionAll, now), nil)
	check(t, "restricted", Can(supergroup, restricted(MentionAllBanned, 0), MentionAll, now), ErrChatSendMentionAllForbidden)
	check(t, "restriction over", Can(supergroup, restricted(MentionAllBanned, now-1), MentionAll, now), nil)
	// The flag forbids nothing else.
	check(t, "send, admins only", Can(adminsOnly, member, SendPlain, now), nil)
	check(t, "send, restricted", Can(supergroup, restricted(MentionAllBanned, 0), SendPlain, now), nil)
	if int32(MentionAllBanned) != math.MinInt32 {
		t.Fatalf("mention_all is not bit 31: %x", int64(MentionAllBanned))
	}
	if BannedMask&MentionAllBanned == 0 || BannedMask&MentionAllKnown != 0 {
		t.Fatal("BannedMask")
	}
}

// The marker decides whose mention_all is kept: a client that knows the flag
// sets and clears it; one that does not leaves the stored one as it was.
func TestWithMentionAll(t *testing.T) {
	const polls = int32(mtproto.BANNED_SEND_POLLS)
	for _, c := range []struct {
		name          string
		rights, store int32
		want          int32
	}{
		{"old client keeps it set", polls, MentionAllBanned, polls | MentionAllBanned},
		{"old client keeps it clear", polls | MentionAllBanned, 0, polls},
		{"new client sets it", polls | MentionAllKnown | MentionAllBanned, 0, polls | MentionAllBanned},
		{"new client clears it", polls | MentionAllKnown, MentionAllBanned, polls},
	} {
		if got := WithMentionAll(c.rights, c.store); got != c.want {
			t.Errorf("%s: %x, want %x", c.name, uint32(got), uint32(c.want))
		}
	}
}
