-- Task 135: the audio files of the Music section (ADR 0077 §4), kept by the
-- music service (app/service/music/internal/renditions); bff reads
-- music_renditions to check the requests of upload.getFile
-- (pkg/musicfiles). The statements are CREATE TABLE IF NOT EXISTS and
-- nothing else: running the file again changes nothing.
--
-- Times are unix milliseconds.

-- A file of a track: one immutable document. The bytes under an id never
-- change; a track fetched again after its file left the cache is a new row
-- with a new id. The document itself is not in `documents`: it cannot be
-- sent as a file, saved to a profile or reached by any method but
-- plumaMusic.getTrackFile, since its file does not stay.
CREATE TABLE IF NOT EXISTS `music_renditions` (
  `document_id` bigint NOT NULL,
  `access_hash` bigint NOT NULL,
  `track_id` bigint NOT NULL COMMENT 'music_tracks.id',
  `kind` varchar(8) COLLATE ascii_bin NOT NULL COMMENT 'yt: the sound of YouTube, AAC in MP4',
  `codec` varchar(8) COLLATE ascii_bin NOT NULL,
  `bitrate` int NOT NULL DEFAULT 0 COMMENT 'kbit/s, the size over the length',
  `duration` int NOT NULL DEFAULT 0 COMMENT 'seconds, of the file itself',
  `path` varchar(255) COLLATE utf8mb4_bin NOT NULL COMMENT 'in the music directory',
  `size` bigint NOT NULL COMMENT 'bytes',
  `cover_photo_id` bigint NOT NULL DEFAULT 0 COMMENT 'the photo whose sizes are the thumbnails of the document',
  `state` tinyint NOT NULL COMMENT '1 ready, 2 evicted',
  `ready_track_id` bigint NULL COMMENT 'track_id while ready: one ready file of a kind per track',
  `created_at` bigint NOT NULL,
  `handed_at` bigint NOT NULL COMMENT 'last handed out by plumaMusic.getTrackFile',
  `evicted_at` bigint NOT NULL DEFAULT 0,
  PRIMARY KEY (`document_id`),
  UNIQUE KEY `uk_ready` (`ready_track_id`, `kind`),
  KEY `idx_lru` (`state`, `handed_at`),
  KEY `idx_evicted` (`state`, `evicted_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Audio files of the music cache';

-- A fetch of a track from the source, held by a lease: one at a time for a
-- track, whichever process of the service runs it. The holder renews the
-- lease; one that stopped without letting go loses it.
CREATE TABLE IF NOT EXISTS `music_fetches` (
  `track_id` bigint NOT NULL,
  `kind` varchar(8) COLLATE ascii_bin NOT NULL,
  `owner` char(32) COLLATE ascii_bin NOT NULL,
  `lease_until` bigint NOT NULL,
  `started_at` bigint NOT NULL,
  PRIMARY KEY (`track_id`, `kind`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- A track the source has no recording of: `unavailable` of plumaMusicTrack.
-- It is checked again once a day.
CREATE TABLE IF NOT EXISTS `music_unavailable_tracks` (
  `track_id` bigint NOT NULL,
  `since` bigint NOT NULL,
  `checked_at` bigint NOT NULL,
  PRIMARY KEY (`track_id`),
  KEY `idx_checked` (`checked_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- The share of the traffic of the CDN deliveries (cdn_delivery_usage) that
-- was music, for the budget of music of its own (docs/ops/cdn.md).
CREATE TABLE IF NOT EXISTS `cdn_music_usage` (
  `dc_id` int NOT NULL,
  `month` char(7) NOT NULL COMMENT 'YYYY-MM, UTC',
  `origin_bytes` bigint NOT NULL DEFAULT 0,
  `edge_bytes_est` bigint NOT NULL DEFAULT 0,
  PRIMARY KEY (`dc_id`, `month`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
