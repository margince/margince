SET LOCAL lock_timeout = '3s';

ALTER TABLE activity DROP COLUMN closes_thread;
