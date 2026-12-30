SET LOCAL lock_timeout = '3s';

ALTER TABLE home_layout
    DROP COLUMN preferences,
    DROP COLUMN preference_revision;
