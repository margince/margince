-- pgmigrate:no-transaction
-- The deal evidence clause asks, for each activity on a deal, whether its link
-- was judged unrelated or uncertain. Few links carry such a mark. Without this
-- index the planner served the probe from idx_alink_deal and read every link of
-- the deal once per activity, so a long deal history cost its square.
SET lock_timeout = '3s';

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_alink_deal_judged ON activity_link (deal_id, activity_id)
  WHERE deal_relevance IN ('unrelated', 'uncertain');

RESET lock_timeout;
