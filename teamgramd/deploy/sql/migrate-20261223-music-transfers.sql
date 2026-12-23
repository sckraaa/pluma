-- The lists moved from other music services into the Music section (task 157).
-- Running the file again changes nothing.

CREATE TABLE IF NOT EXISTS `music_transfers` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `user_id` bigint NOT NULL,
  `title` varchar(255) NOT NULL,
  `favorites` tinyint NOT NULL DEFAULT 0 COMMENT '1: the tracks join the liked ones, no playlist is made',
  `listed` int NOT NULL COMMENT 'the tracks of the list in the other service, more than were read when it does not show them all',
  `playlist_id` bigint NOT NULL DEFAULT 0 COMMENT '0: none, of favorites',
  `created_at` bigint NOT NULL COMMENT 'unix ms',
  `done_at` bigint NOT NULL DEFAULT 0 COMMENT 'unix ms, 0: goes on',
  PRIMARY KEY (`id`),
  KEY `user_id` (`user_id`),
  KEY `done_at` (`done_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `music_transfer_tracks` (
  `transfer_id` bigint NOT NULL,
  `position` int NOT NULL,
  `title` varchar(255) NOT NULL,
  `artist` varchar(255) NOT NULL,
  `seconds` int NOT NULL DEFAULT 0 COMMENT '0: not known',
  `state` tinyint NOT NULL DEFAULT 0 COMMENT '0: not looked for yet, 1: moved, 2: not found',
  `tries` tinyint NOT NULL DEFAULT 0 COMMENT 'searches that failed',
  PRIMARY KEY (`transfer_id`, `position`),
  KEY `state` (`transfer_id`, `state`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
