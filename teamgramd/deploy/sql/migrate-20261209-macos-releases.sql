-- The releases of the platform macos change apps (task 122, ADR 0035): they
-- were Pluma Desktop's and are now the native macOS app's.
--
--   app_releases.superseded   1 for a release of the app the platform shipped
--                             before: Pluma Desktop's macOS builds, the rows
--                             of platform macos without a Sparkle feed (a
--                             file of kind "feed"), which every release of
--                             the native app has. A superseded release is
--                             current only while the platform has no other
--                             release that is not withdrawn; withdrawn rows
--                             stay withdrawn.
--   platform_superseded_build the unique key in place of platform_build: the
--                             native app's build numbers, the run numbers of
--                             its own CI, start again from 1 and may be those
--                             of Desktop's releases.
--
-- Safe on an empty and on a populated database, and safe to run again.

SET @ddl = IF((SELECT COUNT(*) FROM information_schema.COLUMNS
               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'app_releases' AND COLUMN_NAME = 'superseded') = 0,
  'ALTER TABLE `app_releases` ADD COLUMN `superseded` tinyint(1) NOT NULL DEFAULT ''0'', ALGORITHM = INSTANT',
  'DO 0');
PREPARE ddl FROM @ddl;
EXECUTE ddl;
DEALLOCATE PREPARE ddl;

UPDATE `app_releases` SET `superseded` = 1
  WHERE `platform` = 'macos' AND `superseded` = 0 AND NOT JSON_CONTAINS(`files`, '{"kind": "feed"}');

SET @ddl = IF((SELECT COUNT(*) FROM information_schema.STATISTICS
               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'app_releases' AND INDEX_NAME = 'platform_superseded_build') = 0,
  'ALTER TABLE `app_releases` ADD UNIQUE KEY `platform_superseded_build` (`platform`, `superseded`, `build`)',
  'DO 0');
PREPARE ddl FROM @ddl;
EXECUTE ddl;
DEALLOCATE PREPARE ddl;

SET @ddl = IF((SELECT COUNT(*) FROM information_schema.STATISTICS
               WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'app_releases' AND INDEX_NAME = 'platform_build') > 0,
  'ALTER TABLE `app_releases` DROP INDEX `platform_build`',
  'DO 0');
PREPARE ddl FROM @ddl;
EXECUTE ddl;
DEALLOCATE PREPARE ddl;
