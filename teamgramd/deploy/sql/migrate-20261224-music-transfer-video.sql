-- The video of a track of a list moved from YouTube Music (task 166): what
-- the open catalog does not have is taken by it. Running the file again
-- changes nothing.

SET @ddl = IF((SELECT COUNT(*) FROM information_schema.COLUMNS
               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'music_transfer_tracks' AND COLUMN_NAME = 'video') = 0,
  'ALTER TABLE `music_transfer_tracks` ADD COLUMN `video` varchar(16) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '''' COMMENT ''the id of its video in YouTube; empty of other services'', ALGORITHM = INSTANT',
  'DO 0');
PREPARE ddl FROM @ddl;
EXECUTE ddl;
DEALLOCATE PREPARE ddl;
