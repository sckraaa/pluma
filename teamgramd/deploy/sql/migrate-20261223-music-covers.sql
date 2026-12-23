-- An album the engine had no picture of is looked for in the open catalog
-- too since task 158: at once, not after the usual week.
UPDATE `music_albums` SET `cover_state` = 0 WHERE `cover_state` = 2;
