-- 1797583615: mail_owner_assessment.
SET LOCAL lock_timeout = '2s';

CREATE TABLE activity_mail_assessment (
    activity_id uuid NOT NULL,
    reader_id uuid NOT NULL,
    version bigint NOT NULL DEFAULT 1 CHECK (version BETWEEN 1 AND 9007199254740991),
    evidence_digest text NOT NULL CHECK (evidence_digest ~ '^[0-9a-f]{64}$'),
    policy text NOT NULL CHECK (length(policy) BETWEEN 1 AND 80),
    model_contract text NOT NULL CHECK (length(model_contract) BETWEEN 1 AND 80),
    work text NOT NULL CHECK (work IN ('work','personal','automation','marketing','spam','noise','unresolved')),
    work_origin text NOT NULL CHECK (work_origin IN ('machine','human','delegate','unknown')),
    confidence numeric(4,3) NOT NULL CHECK (confidence BETWEEN 0 AND 1),
    reason text NOT NULL CHECK (reason IN ('notice','acknowledgment','decision','uncertain','corrected','cleared')),
    requests integer NOT NULL CHECK (requests BETWEEN 0 AND 16),
    promises integer NOT NULL CHECK (promises BETWEEN 0 AND 16),
    unresolved integer NOT NULL CHECK (unresolved BETWEEN 0 AND 16),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (activity_id, reader_id),
    FOREIGN KEY (activity_id, reader_id) REFERENCES capture_import(activity_id, user_id) ON DELETE CASCADE,
    CHECK (work_origin = 'machine' OR (requests = 0 AND promises = 0))
);

ALTER TABLE capture_import ADD COLUMN mail_due_at timestamptz;

CREATE OR REPLACE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."activity_mail_assessment" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"evidence_digest":20000,"model_contract":20000,"policy":20000,"reason":20000,"work":20000,"work_origin":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"evidence_digest":20000,"model_contract":20000,"policy":20000,"reason":20000,"work":20000,"work_origin":20000}');
CREATE OR REPLACE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."activity_mail_assessment" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"evidence_digest":20000,"model_contract":20000,"policy":20000,"reason":20000,"work":20000,"work_origin":20000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"evidence_digest":20000,"model_contract":20000,"policy":20000,"reason":20000,"work":20000,"work_origin":20000}');
