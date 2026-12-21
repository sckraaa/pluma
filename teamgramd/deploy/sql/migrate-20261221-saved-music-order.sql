-- The music of a profile (task 131): user_saved_music is read the top first,
-- by order2 and then by the row id, and users.saved_music_id is the first
-- track of that list (userFull.saved_music).
--
-- Rows written before that could disagree with it:
--
--   order2 = 0 on a track of the list  a track taken off and saved again
--                                      kept the 0 that taking it off wrote,
--                                      which is the bottom of the list. It
--                                      gets the order of the time it was
--                                      saved again, as a newly saved track
--                                      had.
--   users.saved_music_id               was the track saved last, whatever
--                                      the list was, and was not cleared
--                                      when the list became empty.
--
-- Safe on an empty and on a populated database, and safe to run again: the
-- server never writes order2 = 0 for a track of the list, and the second
-- statement changes only the rows that differ from the list.

UPDATE `user_saved_music`
   SET `order2` = UNIX_TIMESTAMP(`updated_at`) << 32
 WHERE `deleted` = 0 AND `order2` = 0;

UPDATE `users` u
  LEFT JOIN `user_saved_music` f
    ON f.`id` = (SELECT m.`id` FROM `user_saved_music` m
                  WHERE m.`user_id` = u.`id` AND m.`deleted` = 0
                  ORDER BY m.`order2` DESC, m.`id` DESC LIMIT 1)
   SET u.`saved_music_id` = COALESCE(f.`saved_music_id`, 0)
 WHERE u.`saved_music_id` <> COALESCE(f.`saved_music_id`, 0);
