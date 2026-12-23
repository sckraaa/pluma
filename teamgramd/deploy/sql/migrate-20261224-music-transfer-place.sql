-- What each name of a moved list became (task 166): a list moved again puts
-- the tracks that were missing between the same neighbours as in the other
-- service. Running the file again changes nothing.

SET @ddl = IF((SELECT COUNT(*) FROM information_schema.COLUMNS
               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'music_transfer_tracks' AND COLUMN_NAME = 'track_id') = 0,
  'ALTER TABLE `music_transfer_tracks` ADD COLUMN `track_id` bigint NOT NULL DEFAULT 0 COMMENT ''the track it was found to be, 0: none'', ADD COLUMN `added` tinyint NOT NULL DEFAULT 0 COMMENT ''1: this transfer added it, it was not there before'', ALGORITHM = INSTANT',
  'DO 0');
PREPARE ddl FROM @ddl;
EXECUTE ddl;
DEALLOCATE PREPARE ddl;
