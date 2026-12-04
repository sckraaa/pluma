// Pluma's own fields of Telegram's constructors (tools/tllayergen -overlay).
// Each line is a constructor of the layer under its id with the true flags
// Pluma adds on bits the layer leaves free; the generator stops when a layer
// takes one of them.

// chatBannedRights (task 119, ADR 0076): mention_all forbids "@all", the
// mention of every member of a group; mention_all_known marks rights sent by
// a client that knows mention_all, the only ones whose mention_all the server
// takes. The server never stores nor sends mention_all_known.
chatBannedRights#9f120418 flags:# view_messages:flags.0?true send_messages:flags.1?true send_media:flags.2?true send_stickers:flags.3?true send_gifs:flags.4?true send_games:flags.5?true send_inline:flags.6?true embed_links:flags.7?true send_polls:flags.8?true change_info:flags.10?true invite_users:flags.15?true pin_messages:flags.17?true manage_topics:flags.18?true send_photos:flags.19?true send_videos:flags.20?true send_roundvideos:flags.21?true send_audios:flags.22?true send_voices:flags.23?true send_docs:flags.24?true send_plain:flags.25?true edit_rank:flags.26?true send_reactions:flags.27?true manage_linked_peers:flags.28?true mention_all_known:flags.30?true mention_all:flags.31?true until_date:int = ChatBannedRights;
