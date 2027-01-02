# Deal scenario replay

These 31 deals are invented. They show what the nightly passes do with each one.
They are no claim about accuracy on real deals.

The expected behaviour was written before any replay, in
[reference.json](../../backend/internal/compose/testdata/pipelinereplay/reference.json).

No results are published yet. Publish them with
`make test-it DIR=backend/internal/compose RUN=TestDealScenarioReplay IT_ARGS=-update-deal-replay`.
