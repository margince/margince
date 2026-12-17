# Result 2: the Home review input is not clean, and it changes the advice

- Code: `main` at `cceec28131`. Files: `backend/internal/compose/sellerday/facts.go` unless named.
- Method: an integration test seeded demo data through the API, ran the real scheduler and captured the request the model gets.
- Then one made-up seller morning ran in two forms on three models: the format production sends, and the same morning cleaned.
- 33 runs, no call failed, about $1.30. The lane ends with FAIL only because a partial run may not write a full record.

## What changed in the advice

| | As sent today | Cleaned |
|---|---|---|
| Follows the customer's "do not send the offer before 20 January" | 0 of 18 | 15 of 15 |
| Call at 14:30 local given as 09:00 | 5 of 18 (Gemini 4 of 5, Sonnet 1 of 8) | 0 of 15 |
| An old quoted price (EUR 99,000) treated as a current price problem | 10 of 18 (Opus 3 of 5, Sonnet 7 of 8) | 0 of 15 |
| Contract of VND 480,000,000 quoted wrongly or in raw form | 2 of 2 quotes (Opus) | 0 of 7 quotes |
| Same request marked `act` twice | Gemini 5 of 5 | 0 of 15 |
| A lead typed in by hand called "inbound" | Gemini 4 of 5 | 0 of 15 |
| Output tokens a run, Opus / Sonnet / Gemini | 2,575 / 3,673 / 466 | 1,579 / 2,295 / 545 |
| Cost a run without cache, Opus / Sonnet / Gemini | $0.082 / $0.049 / $0.004 | $0.052 / $0.031 / $0.004 |

## Problems to fix, in this order

| # | Problem | Proof in the captured request | Fix |
|---|---|---|---|
| 1 | **The seller's own tasks use up the 3 message slots of a deal**, so customer mail is lost. The tasks are already sent as their own facts | Two `task` lines in the deal, the customer's "not before 20 January" mail missing | Ask for conversation kinds only |
| 2 | **Times are UTC, while the goal says "The clock is local"**: `reviewInstant`, `appendTouch`, `reviewMail`. Sent mail and date-only tasks are local, so both kinds are mixed | `Clock` is `+05:30`, the call is `due 2026-01-05T09:00:00Z` | Convert every time with `now.Location()` |
| 3 | **Old quoted text and signatures are sent as new text** in deal messages | `OLD QUOTED TEXT: our price is EUR 99,000` | Reuse `excerpt` from `dealstatus/model.go`. It trims the quote, keeps the ending and marks the cut |
| 4 | **Amounts in minor units.** For VND "minor" has no meaning: the stored number is already whole dong | `480000000 minor VND` | Readable amount with `MinorUnitDigits`. `dealstatus/model.go` `dealIn` sends minor units to the deal summary too (not tested) |
| 5 | **The same thing is sent twice.** This is wider than item 3 of Result 1: incoming mail too, and a lead plus its own task | `f5` and `f9` are one mail; `f1` and `f4` are one call | One fact per mail and per task |
| 6 | **"Not now" never ends.** The deal page keeps it only until the suggestion changes. Home ignores which suggestion it was, its age and a missing reason | `reader dismissed previous suggestion: ` with nothing after it | Send it only while it matches the current suggestion, with the reason in words |
| 7 | **The seller is called a colleague** | `by Admin (colleague, seller=true)` for the reader | Write `you` |
| 8 | **Long text is cut at 400 characters with no mark** | A mail ends in `Please` | Same `excerpt` as item 3 |
| 9 | **Empty lead fields are printed** | `inbound ; outbound ;` | Leave empty fields out, or say "no messages yet" |

Item 7 in the answers: 2 of 5 Opus runs told the seller, Sam, to check with Sam. One of the two came from quoted text (item 3).

Small: incoming mail names the sender by address even when the contact is known, and `thread` is a raw message ID.

## Two changes to Result 1

1. **Do not ship the "dismissed" line of `goal-on-main.patch` before item 6 is fixed.** A "Not now" has no end today, so the line could silence
   a deal for good. The other two goal lines are not affected.
2. **The 11 scenarios are cleaner than production.** They use local times, "by you", no quoted text and no doubles. So their pass rates
   say how models handle clean input. Please build the scenario facts in the production format, or through the real fact builder.

## Limits

- The morning was made up to contain these traps. The numbers show that a trap works, not how often it happens to real sellers.
- The cleaned form changes all items at once. The trace from each item to its effect comes from reading the answers.
- Items 6 and 8 are proven in the request only. Their effect on the advice was not measured.

## Next

Fix items 1 to 5 first and post the SHA. I run the same capture and the same pair again, then the full "after" pass.

Files in `eval-results/input-quality/`: the captured request, both scenarios, the capture test, all answers.
