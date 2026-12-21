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

package msgsearch

import (
	"strings"

	"github.com/teamgram/proto/mtproto"
)

// The kinds a filter of messages.search asks for that have no stored
// message_filter_type of their own; the others are mtproto.MEDIA_*.
const (
	KindEmpty       = int32(mtproto.MEDIA_EMPTY)
	KindGeo         = int32(100)
	KindContact     = int32(101)
	KindPoll        = int32(102)
	KindMyMentions  = int32(103)
	KindMissedCalls = int32(104)
	// KindMusicFiles is inputMessagesFilterMusic of a session that does not
	// read the Music section's messages (task 139): the audio files alone.
	KindMusicFiles = int32(105)
)

// KindOf is the kind the filter asks for; ok is false for a filter no kind
// answers. inputMessagesFilterPoll is known here by its name: it has no
// mtproto.MessagesFilterType.
func KindOf(f *mtproto.MessagesFilter) (kind int32, ok bool) {
	switch f.GetPredicateName() {
	case mtproto.Predicate_inputMessagesFilterEmpty, "":
		return KindEmpty, true
	case mtproto.Predicate_inputMessagesFilterPhotos:
		return mtproto.MEDIA_PHOTOS_ONLY, true
	case mtproto.Predicate_inputMessagesFilterVideo:
		return mtproto.MEDIA_VIDEOS_ONLY, true
	case mtproto.Predicate_inputMessagesFilterPhotoVideo:
		return mtproto.MEDIA_PHOTOVIDEO, true
	case mtproto.Predicate_inputMessagesFilterDocument:
		return mtproto.MEDIA_FILE, true
	case mtproto.Predicate_inputMessagesFilterUrl:
		return mtproto.MEDIA_URL, true
	case mtproto.Predicate_inputMessagesFilterGif:
		return mtproto.MEDIA_GIF, true
	case mtproto.Predicate_inputMessagesFilterVoice:
		return mtproto.MEDIA_VOICE_FILE, true
	case mtproto.Predicate_inputMessagesFilterMusic:
		return mtproto.MEDIA_MUSIC, true
	case mtproto.Predicate_inputMessagesFilterChatPhotos:
		return mtproto.MEDIA_CHAT_PHOTO, true
	case mtproto.Predicate_inputMessagesFilterPhoneCalls:
		if f.GetMissed() {
			return KindMissedCalls, true
		}
		return mtproto.MEDIA_PHONE_CALL, true
	case mtproto.Predicate_inputMessagesFilterRoundVoice:
		return mtproto.MEDIA_AUDIO, true
	case mtproto.Predicate_inputMessagesFilterRoundVideo:
		return mtproto.MEDIA_ROUND_FILE, true
	case mtproto.Predicate_inputMessagesFilterMyMentions:
		return KindMyMentions, true
	case mtproto.Predicate_inputMessagesFilterGeo:
		return KindGeo, true
	case mtproto.Predicate_inputMessagesFilterContacts:
		return KindContact, true
	case mtproto.Predicate_inputMessagesFilterPinned:
		return mtproto.MEDIA_PINNED, true
	case mtproto.Predicate_inputMessagesFilterPoll:
		return KindPoll, true
	}
	return 0, false
}

// Where is the conditions of a query on messages, each after " AND ".
type Where struct {
	SQL  string
	Args []any
}

// And adds one condition.
func (w *Where) And(cond string, args ...any) {
	w.SQL += " AND " + cond
	w.Args = append(w.Args, args...)
}

// Columns name the columns of the table queried: Prefix ("m." with a table
// alias) goes before each of them.
type Columns struct {
	Prefix string
}

func (c Columns) col(name string) string { return c.Prefix + name }

// Kind narrows w to messages of kind. Service messages are left out but
// for the ones a kind is about (a change of the photo, a call).
// KindMyMentions is the caller's: only it knows where mentions are kept.
func (c Columns) Kind(w *Where, kind int32) {
	switch kind {
	case KindMyMentions:
		return
	case mtproto.MEDIA_CHAT_PHOTO:
		w.And(c.col("message_filter_type")+" = ?", kind)
		return
	case mtproto.MEDIA_PHONE_CALL, KindMissedCalls:
		w.And(c.col("message_filter_type")+" = ?", mtproto.MEDIA_PHONE_CALL)
		if kind == KindMissedCalls {
			// A one-to-one call by its reason, an invitation to a
			// conference by its missed flag (task 117; Android lists it so,
			// CallLogActivity.java:291-300).
			w.And("(JSON_UNQUOTE(JSON_EXTRACT("+c.col("message_data")+", '$.action.reason.predicate_name')) = ? or JSON_UNQUOTE(JSON_EXTRACT("+c.col("message_data")+", '$.action.missed')) = 'true')",
				mtproto.Predicate_phoneCallDiscardReasonMissed)
		}
		return
	}
	w.And("JSON_UNQUOTE(JSON_EXTRACT("+c.col("message_data")+", '$.predicate_name')) = ?", mtproto.Predicate_message)
	switch kind {
	case KindEmpty:
	case mtproto.MEDIA_PINNED:
		w.And(c.col("pinned") + " = 1")
	case mtproto.MEDIA_PHOTOVIDEO:
		w.And(c.col("message_filter_type")+" IN (?, ?)", mtproto.MEDIA_PHOTOS_ONLY, mtproto.MEDIA_VIDEOS_ONLY)
	case mtproto.MEDIA_VOICE_FILE:
		c.audio(w, "voice")
	case mtproto.MEDIA_ROUND_FILE:
		c.audio(w, "round_message")
	case KindGeo:
		c.mediaIn(w, mtproto.Predicate_messageMediaGeo, mtproto.Predicate_messageMediaGeoLive, mtproto.Predicate_messageMediaVenue)
	case KindContact:
		c.mediaIn(w, mtproto.Predicate_messageMediaContact)
	case KindPoll:
		c.mediaIn(w, mtproto.Predicate_messageMediaPoll)
	case KindMusicFiles:
		w.And(c.col("message_filter_type")+" = ?", mtproto.MEDIA_MUSIC)
		c.mediaIn(w, mtproto.Predicate_messageMediaDocument)
	default:
		w.And(c.col("message_filter_type")+" = ?", kind)
	}
}

// audio is the stored MEDIA_AUDIO (voices and round videos together) with
// the flag of the document's attribute: documentAttributeAudio.voice,
// documentAttributeVideo.round_message.
func (c Columns) audio(w *Where, flag string) {
	w.And(c.col("message_filter_type")+" = ?", mtproto.MEDIA_AUDIO)
	w.And("JSON_CONTAINS(JSON_EXTRACT("+c.col("message_data")+", '$.media.document.attributes'), ?)", `{"`+flag+`":true}`)
}

// WithoutSectionTracks leaves the tracks of the Music section out of w, a
// search over several kinds of media by a session that does not read them
// (task 139). The section's albums and playlists have no kind of their own.
func (c Columns) WithoutSectionTracks(w *Where) {
	w.And("NOT ("+c.col("message_filter_type")+" = ? AND JSON_UNQUOTE(JSON_EXTRACT("+c.col("message_data")+", '$.media.predicate_name')) = ?)",
		mtproto.MEDIA_MUSIC, mtproto.Predicate_messageMediaPlumaTrack)
}

func (c Columns) mediaIn(w *Where, predicates ...string) {
	args := make([]any, len(predicates))
	for i, p := range predicates {
		args[i] = p
	}
	w.And("JSON_UNQUOTE(JSON_EXTRACT("+c.col("message_data")+", '$.media.predicate_name')) IN (?"+
		strings.Repeat(", ?", len(predicates)-1)+")", args...)
}

// fileNames are a file's name and the title and performer of an audio file.
var fileNames = []string{
	"$.media.document.attributes[*].file_name",
	"$.media.document.attributes[*].title.value",
	"$.media.document.attributes[*].performer.value",
}

// sectionNames are the titles and performers in the snapshots of the Music
// section (pkg/musicmedia).
var sectionNames = []string{
	"$.media.track.title", "$.media.track.performer",
	"$.media.album.title", "$.media.album.performer",
	"$.media.playlist.title",
}

// namesOf are the names searched along with the text of the messages of
// kind. The lists of files and of music search by name (Android
// SharedMediaLayout, iOS AttachmentFileController with
// messages.searchSentMedia). A search of text finds what was sent from the
// Music section by its title and performer: such a message often has no
// text at all (ADR 0077 §7).
func namesOf(kind int32) []string {
	switch kind {
	case KindEmpty:
		return sectionNames
	case mtproto.MEDIA_FILE, KindMusicFiles:
		return fileNames
	case mtproto.MEDIA_MUSIC:
		return append(append([]string{}, fileNames...), sectionNames...)
	}
	return nil
}

// Text narrows w to the messages that match q (Patterns), in their text or
// caption and in the names of their media (namesOf).
func (c Columns) Text(w *Where, kind int32, q string) {
	patterns := Patterns(q)
	if len(patterns) == 0 {
		return
	}
	expr := c.col("message")
	if names := namesOf(kind); len(names) > 0 {
		// One JSON_EXTRACT of all the paths: an array of those there are,
		// NULL, which CONCAT_WS skips, when there are none.
		expr = "CONCAT_WS(' ', " + expr + ", JSON_EXTRACT(" + c.col("message_data") + ", '" + strings.Join(names, "', '") + "'))"
	}
	for _, p := range patterns {
		w.And("REGEXP_LIKE("+expr+", ?, 'i')", p)
	}
}

// Dates narrows w by min_date and max_date (0: no bound).
func (c Columns) Dates(w *Where, minDate, maxDate int32) {
	if minDate > 0 {
		w.And(c.col("date2")+" >= ?", minDate)
	}
	if maxDate > 0 {
		w.And(c.col("date2")+" <= ?", maxDate)
	}
}
