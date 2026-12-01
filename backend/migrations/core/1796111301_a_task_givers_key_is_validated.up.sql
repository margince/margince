SET LOCAL lock_timeout = '5s';

ALTER TABLE activity_link VALIDATE CONSTRAINT activity_link_work_given_by_fkey;
