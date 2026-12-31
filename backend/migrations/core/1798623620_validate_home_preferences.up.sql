SET LOCAL lock_timeout = '3s';

ALTER TABLE home_layout VALIDATE CONSTRAINT home_preferences_bounded;
