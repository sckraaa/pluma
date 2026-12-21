-- Task 134: the registry of the Music section (ADR 0077 §4), kept by the
-- music service (app/service/music). Tracks, albums and artists are the
-- shared catalog of every user: Pluma's own ids, whatever ids the engine
-- gave them. The statements are CREATE TABLE IF NOT EXISTS and nothing
-- else: running the file again changes nothing.
--
-- Times are unix milliseconds. The ids of the engine are case-sensitive
-- base62 and compare as bytes (utf8mb4_bin).

-- An artist; one row per normalized name (identity.ArtistKey of
-- app/service/music/internal/identity).
CREATE TABLE IF NOT EXISTS `music_artists` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `name` varchar(255) NOT NULL,
  `key_hash` binary(32) NOT NULL COMMENT 'SHA-256 of identity.ArtistKey',
  `search_key` varchar(512) NOT NULL,
  `engine_id` varchar(64) COLLATE utf8mb4_bin NOT NULL DEFAULT '' COMMENT 'the id the engine is asked by',
  `cover_state` tinyint NOT NULL DEFAULT 0 COMMENT '0 not tried, 1 stored, 2 the engine has none, 3 failed',
  `cover_photo` mediumblob NULL COMMENT 'protobuf of the mtproto.Photo in media',
  `cover_checked_at` bigint NOT NULL DEFAULT 0,
  `loaded_at` bigint NOT NULL DEFAULT 0 COMMENT 'albums and top tracks read from the engine; 0 never',
  `created_at` bigint NOT NULL,
  `updated_at` bigint NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_key` (`key_hash`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Artists of the music catalog';

-- An album; one row per performer and whole title (identity.AlbumKey).
CREATE TABLE IF NOT EXISTS `music_albums` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `title` varchar(512) NOT NULL,
  `performer` varchar(512) NOT NULL,
  `artist_id` bigint NOT NULL DEFAULT 0,
  `year` int NOT NULL DEFAULT 0,
  `key_hash` binary(32) NOT NULL COMMENT 'SHA-256 of identity.AlbumKey',
  `search_key` varchar(1024) NOT NULL,
  `engine_id` varchar(64) COLLATE utf8mb4_bin NOT NULL DEFAULT '',
  `tracks_count` int NOT NULL DEFAULT 0,
  `duration` int NOT NULL DEFAULT 0 COMMENT 'seconds',
  `cover_state` tinyint NOT NULL DEFAULT 0 COMMENT 'as music_artists.cover_state',
  `cover_photo` mediumblob NULL,
  `cover_checked_at` bigint NOT NULL DEFAULT 0,
  `loaded_at` bigint NOT NULL DEFAULT 0 COMMENT 'tracks read from the engine; 0 never',
  `created_at` bigint NOT NULL,
  `updated_at` bigint NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_key` (`key_hash`),
  KEY `idx_artist` (`artist_id`, `year`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Albums of the music catalog';

-- A track. identity_key is identity.TrackKey; two rows may share it when
-- their lengths are further apart than identity.DurationTolerance. isrc,
-- when the engine gave one, is the stronger identity.
CREATE TABLE IF NOT EXISTS `music_tracks` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `title` varchar(512) NOT NULL,
  `performer` varchar(512) NOT NULL,
  `duration` int NOT NULL DEFAULT 0 COMMENT 'seconds',
  `album_id` bigint NOT NULL DEFAULT 0,
  `artist_id` bigint NOT NULL DEFAULT 0,
  `explicit` tinyint(1) NOT NULL DEFAULT 0,
  `isrc` char(12) COLLATE ascii_bin NULL,
  `identity_key` varchar(1024) NOT NULL,
  `key_hash` binary(32) NOT NULL COMMENT 'SHA-256 of identity_key',
  `search_key` varchar(1024) NOT NULL,
  `engine_id` varchar(64) COLLATE utf8mb4_bin NOT NULL DEFAULT '',
  `created_at` bigint NOT NULL,
  `updated_at` bigint NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_isrc` (`isrc`),
  KEY `idx_key` (`key_hash`),
  KEY `idx_album` (`album_id`),
  KEY `idx_artist` (`artist_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Tracks of the music catalog';

-- One row per identity key of a track, locked while a record of that key
-- is registered: two registrations of one song wait for each other
-- instead of both adding it.
CREATE TABLE IF NOT EXISTS `music_track_keys` (
  `key_hash` binary(32) NOT NULL,
  PRIMARY KEY (`key_hash`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Every id the engine gave an item of the registry: one song reaches it
-- under several (search, album, top songs).
CREATE TABLE IF NOT EXISTS `music_engine_refs` (
  `kind` tinyint NOT NULL COMMENT '1 track, 2 album, 3 artist',
  `engine_id` varchar(64) COLLATE utf8mb4_bin NOT NULL,
  `item_id` bigint NOT NULL,
  PRIMARY KEY (`kind`, `engine_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Ids of the engine for the music registry';

-- The track list of an album, in its order.
CREATE TABLE IF NOT EXISTS `music_album_tracks` (
  `album_id` bigint NOT NULL,
  `position` int NOT NULL,
  `track_id` bigint NOT NULL,
  PRIMARY KEY (`album_id`, `position`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- The top tracks of an artist, in their order.
CREATE TABLE IF NOT EXISTS `music_artist_tracks` (
  `artist_id` bigint NOT NULL,
  `position` int NOT NULL,
  `track_id` bigint NOT NULL,
  PRIMARY KEY (`artist_id`, `position`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
