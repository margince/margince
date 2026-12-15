SET LOCAL lock_timeout = '3s';
ALTER TABLE weekly_review_scorecard DROP COLUMN meetings_canceled, DROP COLUMN meetings_rescheduled;
