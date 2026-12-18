-- Counts only. A zero in every warning column still proves no right to rewrite.
\set ON_ERROR_STOP on
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout = '90s';
SET LOCAL lock_timeout = '1s';

WITH mail AS (
  SELECT a.id, a.source_system, a.source_id, a.thread_key,
         a.source_revision, a.source_revision_seq, a.counterparty_email,
         a.archived_at IS NOT NULL AS archived, a.restricted_at IS NOT NULL AS restricted,
         a.body IS NULL OR a.body = '' AS missing_body, a.body_completeness,
         a.audience_reason = 'manual' AS manual, a.capture_label IS NOT NULL AS labeled,
         a.owed_verdict IS NOT NULL AND a.owed_verdict_ruleset IS NOT NULL AS versioned_owed,
         a.reply_verdict IS NULL AS empty_reply, a.assignee_id IS NOT NULL AS assigned,
         CASE WHEN a.source_system IN ('gmail','graph','imap') THEN a.source_system
              WHEN a.source_system IS NULL THEN 'legacy' ELSE 'other' END AS bucket,
         count(*) OVER (PARTITION BY a.source_system, a.source_id) AS copies
    FROM activity a WHERE a.kind = 'email'
), imports AS (
  SELECT a.id, count(*) AS seats, bool_or(i.connection_id IS NULL) AS no_connection,
         bool_or(i.verdict_status IN ('held_by_owner','shared_by_owner')
                 OR v.status IN ('held_by_owner','shared_by_owner')) AS owner_decision,
         bool_or(EXISTS (SELECT 1 FROM capture_sender_override s
                          WHERE s.user_id = i.user_id AND s.address = lower(a.counterparty_email))
              OR EXISTS (SELECT 1 FROM capture_counterparty_hold h WHERE h.user_id = i.user_id)
              OR EXISTS (SELECT 1 FROM capture_owner_identity c WHERE c.user_id = i.user_id)
              OR EXISTS (SELECT 1 FROM capture_owner_identity_withdrawn w WHERE w.user_id = i.user_id)) AS identity_review
    FROM mail a JOIN capture_import i ON i.activity_id = a.id
    LEFT JOIN capture_thread_verdict v ON v.thread_key = a.thread_key AND v.user_id = i.user_id
   GROUP BY a.id
), history AS (
  SELECT entity_id AS id, bool_or(actor_type = 'human') AS human,
         bool_or(on_behalf_of IS NOT NULL OR actor_type = 'agent') AS delegated
    FROM audit_log WHERE entity_type = 'activity' GROUP BY entity_id
), replies AS (
  SELECT activity_id AS id, bool_or(is_human) AS human, bool_or(is_human AND verdict IS NULL) AS cleared
    FROM activity_reply_verdict_history GROUP BY activity_id
)
SELECT coalesce(bucket,'all') AS source, count(*) AS activities,
       count(DISTINCT (a.id,source_revision,source_revision_seq)) AS current_revisions,
       count(*) FILTER (WHERE source_revision IS NULL AND source_revision_seq = 0) AS unknown_revision,
       count(DISTINCT thread_key) AS threads, count(*) FILTER (WHERE thread_key IS NULL) AS no_thread,
       coalesce(sum(i.seats),0) AS imports, count(*) FILTER (WHERE i.seats > 1) AS mirrored,
       count(*) FILTER (WHERE i.seats IS NULL) AS no_import,
       count(*) FILTER (WHERE i.no_connection OR a.counterparty_email IS NULL) AS identity_gap,
       count(*) FILTER (WHERE a.source_id IS NULL OR a.source_system IS NULL) AS unknown_source,
       count(*) FILTER (WHERE copies > 1 AND source_id IS NOT NULL AND source_system IS NOT NULL) AS repeated_key_rows,
       count(*) FILTER (WHERE archived) AS archived, count(*) FILTER (WHERE restricted) AS restricted,
       count(*) FILTER (WHERE missing_body) AS unavailable,
       count(*) FILTER (WHERE body_completeness IS DISTINCT FROM 'complete') AS incomplete,
       count(*) FILTER (WHERE manual) AS manual_audience,
       count(*) FILTER (WHERE i.owner_decision) AS owner_thread,
       count(*) FILTER (WHERE i.identity_review) AS check_identity_controls,
       count(*) FILTER (WHERE r.human) AS human_reply,
       count(*) FILTER (WHERE r.cleared OR (r.human AND empty_reply)) AS protected_empty_reply,
       count(*) FILTER (WHERE h.id IS NULL) AS missing_audit,
       count(*) FILTER (WHERE h.human) AS human_audit,
       count(*) FILTER (WHERE h.delegated) AS delegated,
       count(*) FILTER (WHERE labeled) AS label_origin_unproven,
       count(*) FILTER (WHERE versioned_owed) AS owed_with_ruleset,
       count(*) FILTER (WHERE EXISTS (SELECT 1 FROM activity_link l
                        WHERE l.activity_id = a.id AND l.relevance_source = 'human')) AS human_relevance,
       count(*) FILTER (WHERE assigned OR EXISTS (SELECT 1 FROM activity t
                        WHERE t.source_activity_id = a.id AND t.kind = 'task')
                     OR EXISTS (SELECT 1 FROM activity_request_settlement s
                        WHERE s.request_activity_id = a.id)
                     OR EXISTS (SELECT 1 FROM activity_reader_state rs WHERE rs.activity_id = a.id)
                     OR EXISTS (SELECT 1 FROM activity_commitment_admission ca
                        WHERE ca.source_activity_id = a.id)) AS linked_work
  FROM mail a LEFT JOIN imports i USING (id) LEFT JOIN history h USING (id) LEFT JOIN replies r USING (id)
 GROUP BY GROUPING SETS ((bucket),()) ORDER BY source;
ROLLBACK;
