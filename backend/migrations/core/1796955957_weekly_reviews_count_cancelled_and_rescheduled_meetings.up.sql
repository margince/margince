SET LOCAL lock_timeout = '3s';
ALTER TABLE weekly_review_scorecard ADD COLUMN meetings_canceled integer CHECK (meetings_canceled >= 0), ADD COLUMN meetings_rescheduled integer CHECK (meetings_rescheduled >= 0);
