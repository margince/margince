-- The four tables and the functions come back empty. The triggers on other
-- tables that advanced the fence do not come back, because nothing reads the
-- fence any more.
SET LOCAL lock_timeout = '3s';

CREATE TABLE public.home_read_cache (
    reader_id uuid NOT NULL REFERENCES public.app_user(id) ON DELETE CASCADE,
    read text NOT NULL CHECK (read IN ('worklist', 'magic')),
    request_key text NOT NULL,
    fence bigint NOT NULL,
    computed_at timestamp with time zone NOT NULL,
    valid_until timestamp with time zone NOT NULL,
    receipt_fence bigint NOT NULL,
    walk_id uuid,
    lifted_snooze_digest bytea,
    payload jsonb NOT NULL,
    PRIMARY KEY (reader_id, read, request_key)
);
CREATE TABLE public.home_read_forgotten (
    reader_id uuid PRIMARY KEY REFERENCES public.app_user(id) ON DELETE CASCADE,
    at timestamp with time zone NOT NULL
);
CREATE TABLE public.home_read_fence (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    generation bigint NOT NULL DEFAULT 0,
    receipt_generation bigint NOT NULL DEFAULT 0
);
INSERT INTO public.home_read_fence DEFAULT VALUES;
CREATE TABLE public.home_read_fence_pending (
    xact xid8 NOT NULL,
    fence text NOT NULL CHECK (fence IN ('access', 'receipt')),
    PRIMARY KEY (xact, fence)
);
GRANT SELECT, INSERT, DELETE, UPDATE ON TABLE public.home_read_cache, public.home_read_forgotten,
    public.home_read_fence, public.home_read_fence_pending TO margince_app;

CREATE FUNCTION advance_home_read_fence_now(fence text) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
  IF current_setting('margince.home_read_fence_' || fence, true) IS DISTINCT FROM 'on' THEN
    INSERT INTO home_read_fence_pending (xact, fence) VALUES (pg_current_xact_id(), fence) ON CONFLICT DO NOTHING;
    PERFORM set_config('margince.home_read_fence_' || fence, 'on', true);
  END IF;
END;
$$;

CREATE FUNCTION advance_home_read_fence() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  PERFORM advance_home_read_fence_now('access');
  RETURN NULL;
END;
$$;

CREATE FUNCTION commit_home_read_fence() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  UPDATE home_read_fence SET generation = generation + 1 WHERE singleton;
  DELETE FROM home_read_fence_pending WHERE xact = NEW.xact AND fence = NEW.fence;
  RETURN NULL;
END;
$$;

CREATE CONSTRAINT TRIGGER home_read_fence_at_commit AFTER INSERT ON home_read_fence_pending
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION commit_home_read_fence();
