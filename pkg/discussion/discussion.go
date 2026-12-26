// Package discussion knows the copies of the posts of a broadcast channel in
// its discussion group (core.telegram.org/api/discussion).
package discussion

// Querier reads rows: a transaction (*sqlx.Tx), or a database with a context.
type Querier interface {
	QueryRowsPartial(v any, query string, args ...any) error
}

// albumSpan is how far apart the messages of an album may be: the clients
// send at most ten (tdesktop attach_prepare.cpp, kMaxAlbumCount), written in
// a row.
const albumSpan = 9

// AlbumCopies are the copies of the posts of the album that message id of
// the group is a copy of, oldest first, without the deleted ones: id alone
// for any other message.
//
// The comments of an album are one thread, that of its first copy: the
// clients take the oldest message of messages.discussionMessage as what the
// thread starts from (Android ChatActivity.setThreadMessages, iOS
// applyDiscussionMessage, TDLib process_discussion_message_impl).
func AlbumCopies(q Querier, groupId int64, id int32) ([]int32, error) {
	var ids []int32
	if err := q.QueryRowsPartial(&ids,
		"SELECT s.id FROM channel_messages m"+
			" JOIN channel_messages s ON s.channel_id = m.channel_id AND s.id BETWEEN m.id - ? AND m.id + ? AND s.deleted = 0"+
			" JOIN channel_discussion_posts p ON p.group_id = s.channel_id AND p.group_message_id = s.id"+
			" WHERE m.channel_id = ? AND m.id = ? AND m.deleted = 0"+
			" AND JSON_EXTRACT(s.message_data, '$.grouped_id') = JSON_EXTRACT(m.message_data, '$.grouped_id')"+
			" ORDER BY s.id", albumSpan, albumSpan, groupId, id); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []int32{id}, nil
	}
	return ids, nil
}
