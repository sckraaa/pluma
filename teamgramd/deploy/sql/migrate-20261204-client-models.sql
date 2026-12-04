-- The models the clients run themselves (task 121, docs/ops/client-models.md):
-- speech recognition and the recovery of lost sound in calls. One row for each
-- file of a line, by the first version of the client's library that reads it;
-- document_id is the file in media. `pluma-admin models import` writes the
-- rows. Safe on an empty and on a populated database, and safe to run again.

CREATE TABLE IF NOT EXISTS `client_models` (
  `kind` varchar(16) COLLATE utf8mb4_bin NOT NULL,
  `line` varchar(32) COLLATE utf8mb4_bin NOT NULL,
  `min_version` int(11) NOT NULL,
  `position` int(11) NOT NULL,
  `file_name` varchar(128) COLLATE utf8mb4_unicode_ci NOT NULL,
  `languages` json NOT NULL,
  `sha256` char(64) COLLATE utf8mb4_bin NOT NULL,
  `document_id` bigint(20) NOT NULL,
  `created_at` timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`kind`, `line`, `min_version`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Models the clients run themselves';
