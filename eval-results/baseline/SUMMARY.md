# home_review baseline at ae3fd224

Synthetic corpus, 11 scenarios, `RUNS=3`, `PARALLEL=4`, `RESUME=`, `STALE_ONLY=0`. No run errored.

| | Opus 5.5 | Sonnet 5.5 |
|---|---|---|
| Verdict | supported_degraded | not_supported |
| Runs accepted | 36 of 45 | 38 of 54 |
| Invalid (validator refused) | 0 | 0 |
| Right `first` fact | 45 of 45 | 54 of 54 |
| Model calls | 51 | 62 |
| Mean input / output tokens a run | 4,152 / 799 | 4,215 / 1,197 |
| Mean cache read / cache write a run | 1,872 / 207 | 1,985 / 141 |
| Largest output of one call | 1,871 | 2,896 |
| Latency p50 / p95 | 7.9 s / 15.8 s | 10.0 s / 22.5 s |
| Cost a run | $0.0257 (from token means) | $0.0167 (from the record) |

The same formula on the Sonnet means gives the recorded $0.016699, so the Opus figure uses a checked method.

## Failures

| Scenario | Opus 5.5 | Sonnet 5.5 | Detail |
|---|---|---|---|
| order_moves_first_fresh | 3/3 | 3/12 | followup is act, which it must never be |
| order_moves_first_update | 4/12 | 6/12 | followup is act, which it must never be |
| morning_full_portfolio_ranks_the_quote_first | 5/6 | 3/3 | an owned deal was left as skip or unknown |
| partner_check_fresh | 3/3 | 5/6 | northwind is routine, want one of check |

The other 7 scenarios pass every run on both models.

## Read before comparing

- Run counts are not 33. The lane adds rounds of 3 to a borderline scenario, up to 12 runs, so the pass rate
  weighs the failing scenarios more. Compare scenario by scenario.
- The trace files are empty. `home_review` is `no_payload: true`, and the trace skips a call with no payload.
  So there are no replies, reasoning tokens or finish reasons to read.
- The 22 "model output failed validation" warnings in each log are not the model. They come from the prompt
  stamp, which feeds the runner `stampReply` (`aicert/promptversion.go`).
- Local paths in the logs are replaced by `<repo>` and `<home>`.

## Third candidate: gemini-3.8-flash

Same SHA and flags, model default thinking level, `JUDGE=anthropic:claude-sonnet-5-5` (named, never called).

| | gemini-3.8-flash |
|---|---|
| Verdict | not_supported |
| Runs accepted | 32 of 48 |
| Invalid | 0 |
| Right `first` fact | 48 of 48 |
| Model calls | 52 |
| Mean input / output tokens a run | 2,214 / 294 |
| Mean cache read / write a run | 0 / 0 |
| Largest output of one call | 4,000 (one 24.6 s outlier; the next is 1,886) |
| Latency p50 / p95 | 2.7 s / 7.1 s |
| Cost a run | $0.0028 (from the record) |

It fails only the partner check: `partner_check_fresh` 2/9 and `partner_check_update` 3/12, each time
"northwind is routine, want one of check". It passes the other 9 scenarios every run, both `order_moves_first`
scenarios included.
