-- A reader with no summary written from the current input may be served one
-- another reader wrote from the same input: the fingerprint digests the whole
-- input, and each input is assembled from its reader's own gated read.
COMMENT ON TABLE generated_summary IS 'Read-model cache of generated summaries, keyed per READER. A row crosses readers only to a reader whose input gives the same fingerprint.';
