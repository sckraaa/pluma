-- Task 155: the music videos of the Music section (ADR 0077 §10), kept by the
-- music service (app/service/music/internal/renditions): their files are rows
-- of music_renditions of the kind "clip" (migrate-20261222-music-135.sql).
-- And the mark of a track removed for good (task 133, docs/ops/music.md).
-- Running the file again changes nothing.
--
-- Times are unix milliseconds.

-- What is known of the music video of a track: a track without a row was
-- never looked for. `has_clip` of plumaMusicTrack is state 1.
CREATE TABLE IF NOT EXISTS `music_clips` (
  `track_id` bigint NOT NULL,
  `state` tinyint NOT NULL COMMENT '0 none, 1 there is one',
  `video_id` varchar(16) COLLATE ascii_bin NOT NULL DEFAULT '' COMMENT 'its id at YouTube',
  `refused_id` varchar(16) COLLATE ascii_bin NOT NULL DEFAULT '' COMMENT 'a video that could not be had, not chosen again',
  `checked_at` bigint NOT NULL,
  PRIMARY KEY (`track_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Music videos of the music catalog';

SET @ddl = IF((SELECT COUNT(*) FROM information_schema.COLUMNS
               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'music_renditions' AND COLUMN_NAME = 'width') = 0,
  'ALTER TABLE `music_renditions`
     ADD COLUMN `width` int NOT NULL DEFAULT 0 COMMENT ''of a clip'',
     ADD COLUMN `height` int NOT NULL DEFAULT 0 COMMENT ''of a clip'',
     ADD COLUMN `preview` mediumblob NULL COMMENT ''protobuf of the mtproto.Photo of a clip, whose id is cover_photo_id'',
     ALGORITHM = INSTANT',
  'DO 0');
PREPARE ddl FROM @ddl;
EXECUTE ddl;
DEALLOCATE PREPARE ddl;

SET @ddl = IF((SELECT COUNT(*) FROM information_schema.COLUMNS
               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'music_unavailable_tracks' AND COLUMN_NAME = 'removed_at') = 0,
  'ALTER TABLE `music_unavailable_tracks`
     ADD COLUMN `removed_at` bigint NOT NULL DEFAULT 0 COMMENT ''not 0: removed by the operator, never fetched again'',
     ALGORITHM = INSTANT',
  'DO 0');
PREPARE ddl FROM @ddl;
EXECUTE ddl;
DEALLOCATE PREPARE ddl;
