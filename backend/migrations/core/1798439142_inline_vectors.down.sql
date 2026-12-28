SET LOCAL lock_timeout = '3s';
ALTER TABLE embedding RESET (toast_tuple_target);
