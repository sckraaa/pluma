-- The covers of the Music section (task 134) stored before the service
-- recognized every picture the engine draws for a missing cover. A cover with
-- cover_recognized 0 is looked at once by the music service at its start
-- (app/service/music/internal/registry/placeholders.go).
-- Running the file again changes nothing.
SET @ddl = IF((SELECT COUNT(*) FROM information_schema.COLUMNS
               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'music_albums' AND COLUMN_NAME = 'cover_recognized') = 0,
  'ALTER TABLE `music_albums`
     ADD COLUMN `cover_recognized` tinyint NOT NULL DEFAULT 0 COMMENT ''1: known not to be the picture the engine draws for a missing cover'',
     ALGORITHM = INSTANT',
  'DO 0');
PREPARE ddl FROM @ddl;
EXECUTE ddl;
DEALLOCATE PREPARE ddl;

SET @ddl = IF((SELECT COUNT(*) FROM information_schema.COLUMNS
               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'music_artists' AND COLUMN_NAME = 'cover_recognized') = 0,
  'ALTER TABLE `music_artists`
     ADD COLUMN `cover_recognized` tinyint NOT NULL DEFAULT 0 COMMENT ''1: known not to be the picture the engine draws for a missing cover'',
     ALGORITHM = INSTANT',
  'DO 0');
PREPARE ddl FROM @ddl;
EXECUTE ddl;
DEALLOCATE PREPARE ddl;
