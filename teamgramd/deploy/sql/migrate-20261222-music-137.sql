-- Task 137: what each user keeps in the Music section (ADR 0077 §4, §6):
-- the library, the playlists and the listening history (pkg/musiclibrary).
-- They are lists of ids of the registry (migrate-20261221-music.sql), no
-- sound: there is no limit on their size per user. The statements are
-- CREATE TABLE IF NOT EXISTS and nothing else: running the file again
-- changes nothing.
--
-- Times are unix milliseconds.

-- What a user saved. id is the order it was saved in, the newest last. A
-- playlist is in the library of its owner from its creation to its
-- deletion, and in those of the users it was shared with who saved it.
CREATE TABLE IF NOT EXISTS `music_library` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `user_id` bigint NOT NULL,
  `kind` tinyint NOT NULL COMMENT '1 track, 2 album, 3 artist, 4 playlist',
  `item_id` bigint NOT NULL,
  `saved_at` bigint NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_item` (`user_id`, `kind`, `item_id`),
  KEY `idx_kind` (`user_id`, `kind`, `id`),
  KEY `idx_user` (`user_id`, `id`),
  KEY `idx_holders` (`kind`, `item_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Music saved by users';

-- A playlist. access_hash is what lets another user open it: it travels
-- with the message the owner shares it in.
CREATE TABLE IF NOT EXISTS `music_playlists` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `access_hash` bigint NOT NULL,
  `owner_id` bigint NOT NULL,
  `title` varchar(128) NOT NULL,
  `about` varchar(255) NOT NULL DEFAULT '',
  `created_at` bigint NOT NULL,
  `updated_at` bigint NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_owner` (`owner_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Playlists of users';

-- The tracks of a playlist, each once, in the order of position (which may
-- have gaps).
CREATE TABLE IF NOT EXISTS `music_playlist_tracks` (
  `playlist_id` bigint NOT NULL,
  `track_id` bigint NOT NULL,
  `position` int NOT NULL,
  PRIMARY KEY (`playlist_id`, `track_id`),
  KEY `idx_position` (`playlist_id`, `position`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- The plays that count as a listen (musiclibrary.Store.RecordPlay), kept
-- until the user clears the history. started_at tells the plays of a track
-- apart.
CREATE TABLE IF NOT EXISTS `music_plays` (
  `user_id` bigint NOT NULL,
  `track_id` bigint NOT NULL,
  `started_at` bigint NOT NULL,
  `played_ms` bigint NOT NULL COMMENT 'how long it was heard, pauses aside',
  PRIMARY KEY (`user_id`, `track_id`, `started_at`),
  KEY `idx_started` (`started_at`, `track_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Listening history';

-- When a user cleared the history last: a play that began before is not
-- written again by a report that comes later.
CREATE TABLE IF NOT EXISTS `music_history_clears` (
  `user_id` bigint NOT NULL,
  `cleared_at` bigint NOT NULL,
  PRIMARY KEY (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
