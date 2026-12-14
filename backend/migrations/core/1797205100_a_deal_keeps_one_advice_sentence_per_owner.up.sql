-- The one sentence Home shows under a deal, written by the model in the
-- background from the evidence the deal's owner may read. One row per deal and
-- owner. The fingerprint says which evidence the sentence was written from, and
-- Home shows the sentence only while the deal's current fingerprint equals it
-- and the reader may open every cited activity.
--
-- Derived content: it has no audit row and no outbox event, and a rewrite from
-- the deal replaces it. An empty text records a model call that gave no sentence.
SET LOCAL lock_timeout = '3s';

CREATE TABLE deal_advice (
    deal_id uuid NOT NULL,
    owner_id uuid NOT NULL,
    text text NOT NULL,
    fingerprint text NOT NULL,
    evidence uuid[] NOT NULL,
    seen uuid[] NOT NULL,
    input_key text NOT NULL,
    routing_key text NOT NULL,
    language text NOT NULL,
    written_at timestamptz DEFAULT now() NOT NULL,
    model_run_id uuid,
    CONSTRAINT deal_advice_pkey PRIMARY KEY (deal_id, owner_id),
    CONSTRAINT deal_advice_deal_id_fkey FOREIGN KEY (deal_id) REFERENCES deal(id) ON DELETE CASCADE ON UPDATE RESTRICT,
    CONSTRAINT deal_advice_owner_id_fkey FOREIGN KEY (owner_id) REFERENCES app_user(id) ON DELETE CASCADE ON UPDATE RESTRICT,
    CONSTRAINT deal_advice_language_fkey FOREIGN KEY (language) REFERENCES language(code) ON DELETE RESTRICT ON UPDATE RESTRICT,
    CONSTRAINT deal_advice_cites_something CHECK (text = '' OR cardinality(evidence) > 0),
    CONSTRAINT deal_advice_cites_only_what_it_saw CHECK (evidence <@ seen)
);

COMMENT ON TABLE deal_advice IS 'Derived Home sentence per deal and owner, shown only while its fingerprint is current and the reader may open every cited activity.';
COMMENT ON COLUMN deal_advice.seen IS 'Every activity the model was shown, cited or not. Home shows the sentence only while the reader may open all of them.';
COMMENT ON COLUMN deal_advice.input_key IS 'standingline.Fingerprint of the admitted input, the prompt, the routing version and the language, so a rewrite that would ask the same question is skipped.';
COMMENT ON COLUMN deal_advice.routing_key IS 'The prompt and routing part of input_key, which the nightly pass compares without reading any activity.';
COMMENT ON COLUMN deal_advice.model_run_id IS 'The correlation id of the model call that wrote the sentence, as ai_call.correlation_id records it. No foreign key: ai_call rows are pruned.';

CREATE INDEX IF NOT EXISTS deal_advice_seen_ix ON deal_advice USING gin (seen);
CREATE INDEX IF NOT EXISTS deal_advice_owner_ix ON deal_advice (owner_id);

GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE deal_advice TO margince_app;

DROP TRIGGER IF EXISTS "text_bound_insert" ON "public"."deal_advice";
DROP TRIGGER IF EXISTS "text_bound_update" ON "public"."deal_advice";
CREATE TRIGGER "text_bound_insert" AFTER INSERT ON "public"."deal_advice" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), NULL, '{"fingerprint":20000,"input_key":20000,"language":20000,"routing_key":20000,"text":2000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"fingerprint":20000,"input_key":20000,"language":20000,"routing_key":20000,"text":2000}');
CREATE TRIGGER "text_bound_update" AFTER UPDATE ON "public"."deal_advice" FOR EACH ROW
WHEN (public.text_row_exceeds_bounds(to_jsonb(NEW), to_jsonb(OLD), '{"fingerprint":20000,"input_key":20000,"language":20000,"routing_key":20000,"text":2000}')) EXECUTE FUNCTION public.refuse_oversized_text('{"fingerprint":20000,"input_key":20000,"language":20000,"routing_key":20000,"text":2000}');
