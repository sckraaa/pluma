-- The account of the round video bot @round (1000104, task 172,
-- pkg/servicebots, docs/ops/round-video-bot.md), made as those of
-- z_pluma-inline-bots.sql: a bot account with a service number no client
-- sees, only while its username is free or already its own. It is in no
-- groups (bot_nochats). This file sorts after z_init.sql. Safe to run again.
--
-- bots.token is unique and holds the hex SHA-256 of a token's secret:
-- "builtin:<id>" matches no token, so nobody signs in as the bot until
-- pluma-admin bot token round gives it one; a second run keeps that.

INSERT IGNORE INTO users (id, user_type, access_hash, first_name, username, phone, country_code, is_bot, account_days_ttl, created_at, updated_at)
SELECT 1000104, 3, 6120947583361028457, 'Round Video', 'round', '42104', '', 1, 548, '2026-12-28 00:00:00', '2026-12-28 00:00:00' FROM DUAL
WHERE NOT EXISTS (SELECT 1 FROM username WHERE username = 'round' AND NOT (peer_type = 2 AND peer_id = 1000104));

INSERT IGNORE INTO username (username, peer_type, peer_id)
SELECT username, 2, id FROM users WHERE id = 1000104 AND is_bot = 1;

INSERT IGNORE INTO bots (bot_id, creator_user_id, token, bot_nochats)
SELECT id, 0, CONCAT('builtin:', id), 1 FROM users WHERE id = 1000104 AND is_bot = 1;
