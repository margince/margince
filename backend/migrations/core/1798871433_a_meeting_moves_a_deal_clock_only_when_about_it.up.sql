-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

-- A meeting moves a deal's clock only when something says it is about the deal:
-- meeting_about_deal. Nobody judging the link is not enough. Its choice and
-- inherited-project tests are provenance.HumanChoseDealSQL and
-- InheritedProjectLinkSQL, held there by
-- backend/gates/dealevidencereaders_test.go. A relink writes its audit row
-- after its link, so that row refreshes the clock again. The
-- unscoped_meetings_leave_the_deal_clock data task refolds stored clocks.
SET LOCAL lock_timeout = '3s';

CREATE FUNCTION meeting_about_deal(aid uuid, did uuid) RETURNS boolean
LANGUAGE sql STABLE AS $$
  SELECT EXISTS (SELECT 1 FROM activity a WHERE a.id = aid AND a.captured_by NOT LIKE 'connector:%')
  OR EXISTS (SELECT 1 FROM activity_link r WHERE r.activity_id = aid AND r.deal_id = did AND r.deal_relevance = 'relevant')
  OR (EXISTS (SELECT 1 FROM audit_log h WHERE h.entity_type = 'activity' AND h.entity_id = aid AND h.action = 'activity_relink'
	   AND (h.after->>'entity_type' = 'deal' OR h.before->>'entity_type' = 'deal')
	   AND h.actor_type IN ('human', 'agent') AND coalesce(h.after->>'entity_id', h.before->>'entity_id') = (did)::text AND h.after->>'entity_id' = (did)::text
	   AND NOT coalesce((h.after->>'declined')::boolean, false) AND NOT EXISTS (SELECT 1 FROM audit_log n WHERE n.entity_type = 'activity' AND n.entity_id = aid AND n.action = 'activity_relink'
	   AND (n.after->>'entity_type' = 'deal' OR n.before->>'entity_type' = 'deal')
	   AND n.actor_type IN ('human', 'agent')
	   AND coalesce(n.after->>'entity_id', n.before->>'entity_id') = coalesce(h.after->>'entity_id', h.before->>'entity_id') AND n.id > h.id))
	 OR EXISTS (SELECT 1 FROM activity_link marked WHERE marked.activity_id = aid
	   AND marked.entity_type = 'deal' AND marked.deal_id = did AND marked.relevance_source = 'human'))
  OR EXISTS (SELECT 1 FROM activity_link pl JOIN deal d ON d.project_id = pl.project_id
    WHERE pl.activity_id = aid AND pl.entity_type = 'project' AND d.id = did AND NOT coalesce((SELECT coalesce(m.evidence->>'project_rung', '') = 'deal' FROM audit_log m
	   WHERE m.entity_type = 'activity' AND m.entity_id = aid AND m.action = 'activity_relink'
	     AND m.after->>'entity_type' = 'project' AND m.after->>'entity_id' = (pl.project_id)::text
	   ORDER BY m.id DESC LIMIT 1), false))
$$;

CREATE OR REPLACE FUNCTION last_activity_of_deal(did uuid) RETURNS timestamptz
    LANGUAGE sql STABLE
    AS $$
  SELECT max(a.occurred_at)
    FROM activity_link l
    JOIN activity a ON a.id = l.activity_id AND a.archived_at IS NULL
     AND a.audience IN ('workspace', 'participants')
     AND ((coalesce(a.audience_reason, '') <> 'personal' AND NOT EXISTS (
 SELECT 1 FROM capture_import thread_hold_import
 JOIN capture_thread_verdict thread_hold ON thread_hold.user_id=thread_hold_import.user_id
 AND thread_hold.thread_key=a.thread_key
 WHERE thread_hold_import.activity_id=a.id AND thread_hold.kind = 'personal' AND thread_hold.status IN ('held', 'held_by_owner', 'unsure'))) AND NOT EXISTS (SELECT 1 FROM activity_link judged WHERE judged.activity_id = a.id AND judged.deal_id = l.deal_id AND judged.deal_relevance IN ('unrelated', 'uncertain')))
     AND (a.kind <> 'meeting' OR meeting_about_deal(a.id, l.deal_id))
     AND a.origin NOT IN ('system_remediation', 'system_notice')
     AND (a.kind IN ('email','message','meeting','call','note') AND ((a.kind <> 'meeting' OR ((a.meeting_status IS NULL OR a.meeting_status IN ('booked','held')) AND (a.occurred_at <= greatest(now(), ((date_trunc('day', CAST(now() AS timestamptz) AT TIME ZONE COALESCE((SELECT st.value #>> '{}' FROM setting st WHERE st.key = 'installation.timezone'), 'UTC')) + interval '12 hours') AT TIME ZONE 'UTC')) AND (a.occurred_precision = 'day' AND a.occurred_at < ((date_trunc('day', CAST(now() AS timestamptz) AT TIME ZONE COALESCE((SELECT st.value #>> '{}' FROM setting st WHERE st.key = 'installation.timezone'), 'UTC')) + interval '12 hours') AT TIME ZONE 'UTC') OR a.occurred_precision = 'instant' AND a.occurred_at <= now())))) AND (a.kind <> 'call' OR (a.call_outcome IS NULL OR a.call_outcome IN ('reached','put_through')))) AND NOT (a.kind = 'note' AND (a.origin = 'agent' OR starts_with(coalesce(a.captured_by, ''), 'agent:'))) AND NOT (a.kind = 'email' AND a.bulk_mail_attested) AND ((a.kind = 'meeting' AND (a.occurred_at <= greatest(now(), ((date_trunc('day', CAST(now() AS timestamptz) AT TIME ZONE COALESCE((SELECT st.value #>> '{}' FROM setting st WHERE st.key = 'installation.timezone'), 'UTC')) + interval '12 hours') AT TIME ZONE 'UTC')) AND (a.occurred_precision = 'day' AND a.occurred_at < ((date_trunc('day', CAST(now() AS timestamptz) AT TIME ZONE COALESCE((SELECT st.value #>> '{}' FROM setting st WHERE st.key = 'installation.timezone'), 'UTC')) + interval '12 hours') AT TIME ZONE 'UTC') OR a.occurred_precision = 'instant' AND a.occurred_at <= now()))) OR (a.kind <> 'meeting' AND (a.occurred_at <= greatest(now(), ((date_trunc('day', CAST(now() AS timestamptz) AT TIME ZONE COALESCE((SELECT st.value #>> '{}' FROM setting st WHERE st.key = 'installation.timezone'), 'UTC')) + interval '12 hours') AT TIME ZONE 'UTC')) AND (a.occurred_precision = 'day' OR a.occurred_at <= now())))))
   WHERE l.deal_id = did
$$;

CREATE OR REPLACE FUNCTION last_activity_of_deal_activity(aid uuid, did uuid) RETURNS timestamptz
LANGUAGE sql STABLE AS $$SELECT max(a.occurred_at)
    FROM activity_link l
    JOIN activity a ON a.id = l.activity_id AND a.archived_at IS NULL
     AND a.audience IN ('workspace', 'participants')
     AND ((coalesce(a.audience_reason, '') <> 'personal' AND NOT EXISTS (
 SELECT 1 FROM capture_import thread_hold_import
 JOIN capture_thread_verdict thread_hold ON thread_hold.user_id=thread_hold_import.user_id
 AND thread_hold.thread_key=a.thread_key
 WHERE thread_hold_import.activity_id=a.id AND thread_hold.kind = 'personal' AND thread_hold.status IN ('held', 'held_by_owner', 'unsure'))) AND NOT EXISTS (SELECT 1 FROM activity_link judged WHERE judged.activity_id = a.id AND judged.deal_id = l.deal_id AND judged.deal_relevance IN ('unrelated', 'uncertain')))
     AND (a.kind <> 'meeting' OR meeting_about_deal(a.id, l.deal_id))
     AND a.origin NOT IN ('system_remediation', 'system_notice')
     AND (a.kind IN ('email','message','meeting','call','note') AND ((a.kind <> 'meeting' OR ((a.meeting_status IS NULL OR a.meeting_status IN ('booked','held')) AND (a.occurred_at <= greatest(now(), ((date_trunc('day', CAST(now() AS timestamptz) AT TIME ZONE COALESCE((SELECT st.value #>> '{}' FROM setting st WHERE st.key = 'installation.timezone'), 'UTC')) + interval '12 hours') AT TIME ZONE 'UTC')) AND (a.occurred_precision = 'day' AND a.occurred_at < ((date_trunc('day', CAST(now() AS timestamptz) AT TIME ZONE COALESCE((SELECT st.value #>> '{}' FROM setting st WHERE st.key = 'installation.timezone'), 'UTC')) + interval '12 hours') AT TIME ZONE 'UTC') OR a.occurred_precision = 'instant' AND a.occurred_at <= now())))) AND (a.kind <> 'call' OR (a.call_outcome IS NULL OR a.call_outcome IN ('reached','put_through')))) AND NOT (a.kind = 'note' AND (a.origin = 'agent' OR starts_with(coalesce(a.captured_by, ''), 'agent:'))) AND NOT (a.kind = 'email' AND a.bulk_mail_attested) AND ((a.kind = 'meeting' AND (a.occurred_at <= greatest(now(), ((date_trunc('day', CAST(now() AS timestamptz) AT TIME ZONE COALESCE((SELECT st.value #>> '{}' FROM setting st WHERE st.key = 'installation.timezone'), 'UTC')) + interval '12 hours') AT TIME ZONE 'UTC')) AND (a.occurred_precision = 'day' AND a.occurred_at < ((date_trunc('day', CAST(now() AS timestamptz) AT TIME ZONE COALESCE((SELECT st.value #>> '{}' FROM setting st WHERE st.key = 'installation.timezone'), 'UTC')) + interval '12 hours') AT TIME ZONE 'UTC') OR a.occurred_precision = 'instant' AND a.occurred_at <= now()))) OR (a.kind <> 'meeting' AND (a.occurred_at <= greatest(now(), ((date_trunc('day', CAST(now() AS timestamptz) AT TIME ZONE COALESCE((SELECT st.value #>> '{}' FROM setting st WHERE st.key = 'installation.timezone'), 'UTC')) + interval '12 hours') AT TIME ZONE 'UTC')) AND (a.occurred_precision = 'day' OR a.occurred_at <= now())))))
   WHERE l.activity_id = aid AND l.deal_id = did
$$;

CREATE FUNCTION trg_relink_deal_clock() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  PERFORM refresh_last_activity_for_links(NULL, ARRAY(
    SELECT l.deal_id FROM activity_link l JOIN activity a ON a.id = l.activity_id AND a.kind = 'meeting'
     WHERE l.activity_id = NEW.entity_id AND l.deal_id IS NOT NULL ORDER BY l.deal_id), NULL);
  RETURN NULL;
END;
$$;

CREATE TRIGGER audit_relink_deal_clock
	AFTER INSERT ON audit_log
	FOR EACH ROW
	WHEN (new.action = 'activity_relink' AND new.entity_type = 'activity')
	EXECUTE FUNCTION trg_relink_deal_clock();
