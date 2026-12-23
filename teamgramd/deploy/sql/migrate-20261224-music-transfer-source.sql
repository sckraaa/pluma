-- Where a list moved from another music service comes from (task 157): moved
-- again, it adds to the playlist it made instead of making a second one.
-- Running the file again changes nothing.

SET @ddl = IF((SELECT COUNT(*) FROM information_schema.COLUMNS
               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'music_playlists' AND COLUMN_NAME = 'source') = 0,
  'ALTER TABLE `music_playlists` ADD COLUMN `source` varchar(190) NOT NULL DEFAULT '''' COMMENT ''the list of another service it was made of'', ALGORITHM = INSTANT',
  'DO 0');
PREPARE ddl FROM @ddl;
EXECUTE ddl;
DEALLOCATE PREPARE ddl;

SET @ddl = IF((SELECT COUNT(*) FROM information_schema.COLUMNS
               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'music_transfers' AND COLUMN_NAME = 'source') = 0,
  'ALTER TABLE `music_transfers` ADD COLUMN `source` varchar(190) NOT NULL DEFAULT '''' COMMENT ''the list there; empty when it has no lasting name'', ALGORITHM = INSTANT',
  'DO 0');
PREPARE ddl FROM @ddl;
EXECUTE ddl;
DEALLOCATE PREPARE ddl;
