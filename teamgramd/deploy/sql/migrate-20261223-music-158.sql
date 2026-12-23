-- The Music section after its release (task 158). Running the file again
-- changes nothing.

-- Everybody a track is by ("MACAN, Полка"); empty until known, and for a
-- track of one artist. credits_checked_at is when it was looked for.
SET @ddl = IF((SELECT COUNT(*) FROM information_schema.COLUMNS
               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'music_tracks' AND COLUMN_NAME = 'credits') = 0,
  'ALTER TABLE `music_tracks`
     ADD COLUMN `credits` varchar(500) NOT NULL DEFAULT '''' COMMENT ''everybody the track is by, empty: performer alone'',
     ADD COLUMN `credits_checked_at` bigint NOT NULL DEFAULT 0 COMMENT ''unix ms, 0: not looked for'',
     ALGORITHM = INSTANT',
  'DO 0');
PREPARE ddl FROM @ddl;
EXECUTE ddl;
DEALLOCATE PREPARE ddl;

-- A picture of an artist stored before this release came from the engine,
-- which gives that of a similar artist for one it has none of: only those
-- with cover_own 1 are shown, the others are found anew.
SET @ddl = IF((SELECT COUNT(*) FROM information_schema.COLUMNS
               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'music_artists' AND COLUMN_NAME = 'cover_own') = 0,
  'ALTER TABLE `music_artists`
     ADD COLUMN `cover_own` tinyint NOT NULL DEFAULT 0 COMMENT ''1: the picture was looked for as that of the artist themselves'',
     ALGORITHM = INSTANT',
  'DO 0');
PREPARE ddl FROM @ddl;
EXECUTE ddl;
DEALLOCATE PREPARE ddl;

-- What the words of a track were made of: 0 of the names alone, possibly of
-- another recording (read anew), 1 of the recording without one of the
-- sources, 2 of all of them.
SET @ddl = IF((SELECT COUNT(*) FROM information_schema.COLUMNS
               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'music_lyrics' AND COLUMN_NAME = 'source') = 0,
  'ALTER TABLE `music_lyrics`
     ADD COLUMN `source` tinyint NOT NULL DEFAULT 0 COMMENT ''0: by the names alone, 1: of the recording, partly, 2: of the recording'',
     ALGORITHM = INSTANT',
  'DO 0');
PREPARE ddl FROM @ddl;
EXECUTE ddl;
DEALLOCATE PREPARE ddl;

-- The cover of a playlist: the owner's picture (own_cover 1) or the one drawn
-- of its tracks, and the tracks it was drawn of (cover_key).
SET @ddl = IF((SELECT COUNT(*) FROM information_schema.COLUMNS
               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'music_playlists' AND COLUMN_NAME = 'cover_photo') = 0,
  'ALTER TABLE `music_playlists`
     ADD COLUMN `cover_photo` mediumblob NULL COMMENT ''protobuf of mtproto.Photo'',
     ADD COLUMN `own_cover` tinyint NOT NULL DEFAULT 0 COMMENT ''1: set by the owner'',
     ADD COLUMN `cover_key` varchar(64) NOT NULL DEFAULT '''' COMMENT ''hash of the tracks the cover was drawn of'',
     ALGORITHM = INSTANT',
  'DO 0');
PREPARE ddl FROM @ddl;
EXECUTE ddl;
DEALLOCATE PREPARE ddl;

-- Where each user stopped listening: kept for as long as the account.
CREATE TABLE IF NOT EXISTS `music_players` (
  `user_id` bigint NOT NULL,
  `queue` json NOT NULL COMMENT 'ids of the tracks',
  `queue_index` int NOT NULL COMMENT 'the track played, in the queue',
  `position` int NOT NULL COMMENT 'seconds of it that were played',
  `updated_at` bigint NOT NULL COMMENT 'unix ms',
  PRIMARY KEY (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
