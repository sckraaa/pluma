-- Task 138: the charts, the home screen and the lyrics of the Music section
-- (ADR 0077 §5, §6), kept by the music service
-- (app/service/music/internal/home). They are lists of ids of the registry
-- (migrate-20261221-music.sql), written by its daily job and read by
-- plumaMusic.getChart and getHome, which so answer with the engine stopped.
-- Running the file again changes nothing.
--
-- Times are unix milliseconds.

-- A list the job made. name tells the lists of one kind and owner apart: a
-- country code, "cis", "world", "pluma", the name of a mix.
CREATE TABLE IF NOT EXISTS `music_lists` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `kind` tinyint NOT NULL COMMENT '1 chart of a country, 2 chart, 3 personal',
  `owner_id` bigint NOT NULL DEFAULT 0 COMMENT 'the user of a personal list, else 0',
  `name` varchar(32) COLLATE ascii_bin NOT NULL,
  `updated_at` bigint NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_list` (`kind`, `owner_id`, `name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Charts and personal lists of the Music section';

-- The items of a list in its order: tracks, or albums in "new_albums".
CREATE TABLE IF NOT EXISTS `music_list_items` (
  `list_id` bigint NOT NULL,
  `position` int NOT NULL,
  `item_id` bigint NOT NULL,
  PRIMARY KEY (`list_id`, `position`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- When the personal lists of a user are made next.
CREATE TABLE IF NOT EXISTS `music_list_builds` (
  `user_id` bigint NOT NULL,
  `next_at` bigint NOT NULL,
  PRIMARY KEY (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- The words of a track, once asked for.
CREATE TABLE IF NOT EXISTS `music_lyrics` (
  `track_id` bigint NOT NULL,
  `state` tinyint NOT NULL COMMENT '0 the sources have none, 1 plain, 2 synced',
  `words` mediumblob NULL COMMENT 'JSON [{"t": ms, "s": text}]',
  `checked_at` bigint NOT NULL,
  PRIMARY KEY (`track_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Lyrics of the music catalog';

-- The genre of an album as the catalog names it; the engine tells it with
-- the track list alone.
SET @ddl = IF((SELECT COUNT(*) FROM information_schema.COLUMNS
               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'music_albums' AND COLUMN_NAME = 'genre') = 0,
  'ALTER TABLE `music_albums` ADD COLUMN `genre` varchar(64) NOT NULL DEFAULT '''', ALGORITHM = INSTANT',
  'DO 0');
PREPARE ddl FROM @ddl;
EXECUTE ddl;
DEALLOCATE PREPARE ddl;
