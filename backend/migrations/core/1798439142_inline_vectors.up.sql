SET LOCAL lock_timeout = '3s';
ALTER TABLE embedding SET (toast_tuple_target=7900);
