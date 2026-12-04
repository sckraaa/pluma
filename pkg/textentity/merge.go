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

package textentity

import (
	"github.com/teamgram/proto/mtproto"
)

// Unblocked returns the found entities the entities of the sender leave
// room for, as tdlib's merge_new_entities does: the sender's entities win.
//   - Formatting (bold, italic, underline, strikethrough, spoiler) holds
//     found entities.
//   - A quote holds them whole: one that crosses its start or end is
//     dropped (remove_entities_intersecting_blockquote).
//   - Any other entity of the sender (code, a text link, a mention by
//     name, a custom emoji, a link the client marked itself) leaves out
//     the found ones it intersects (merge_entities).
func Unblocked(found []Entity, sender []*mtproto.MessageEntity) []Entity {
	if len(found) == 0 || len(sender) == 0 {
		return found
	}
	kept := found[:0:0]
	for _, f := range found {
		start, end := f.Offset, f.Offset+f.Length
		blocked := false
		for _, e := range sender {
			eStart, eEnd := e.GetOffset(), e.GetOffset()+e.GetLength()
			switch e.GetPredicateName() {
			case mtproto.Predicate_messageEntityBold,
				mtproto.Predicate_messageEntityItalic,
				mtproto.Predicate_messageEntityUnderline,
				mtproto.Predicate_messageEntityStrike,
				mtproto.Predicate_messageEntitySpoiler:
			case mtproto.Predicate_messageEntityBlockquote:
				blocked = start < eStart && eStart < end || start < eEnd && eEnd < end
			default:
				blocked = start < eEnd && eStart < end
			}
			if blocked {
				break
			}
		}
		if !blocked {
			kept = append(kept, f)
		}
	}
	return kept
}
