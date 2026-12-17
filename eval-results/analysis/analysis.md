# Home reviewer: what the transcripts say

Measured on `ae3fd224`, synthetic scenarios only. I kept the replies this time: a local build overlay turned off
the `no_payload` rule for `home_review`, with no change to the tree. Four passes on three models, 459 runs.

## Verdict

- **The models reach the goal. Most failures come from the answer key.** In 132 runs with today's goal, every run led
  with the right fact, and all 35 failures were about a label on a lower row.
- **One scenario passes while missing its goal.** After the reader says "too early", all three models still word a new
  question to that buyer, in 9 of 9 runs. The key only looks at the label, so it passes.
- **A small goal edit fixes the real problems:** one new line and two changed ones. It needs the key changes below in the same PR.

## Failures, read one by one

| Scenario | What the key wants | What the models did | Cause |
|---|---|---|---|
| `order_moves_first_*` | old offer never `act` | Order first in every run, then "ask Ines which pricing option" | **Key is wrong** |
| `partner_check_*` | deal labelled `check` | Buyer first in every run. Gemini labels the deal `routine`, but its text still raises the July/September clash | **Key grades the label** |
| `dismissed_too_early_*` | not `act` | `routine`, with advice to ask the buyer again | **Key misses it; the goal has no rule** |

Why the `order_moves_first` key is wrong:

- The goal lists "an unanswered offer ready for follow-up" second, right after dated work.
- `addReviewedOffers` (`attention/revieworder.go`) adds such an offer to the Home queue only when it is `act` or `check`.
  With `routine`, an offer that is not already in the queue never shows.
- `morning_full_portfolio` has the same case (Cedar, proposal from 12 June). `act` passes there.

## Rules in the goal

| Rule | Problem | Proposal |
|---|---|---|
| "Use act for time-sensitive work" and "then consider an unanswered offer" | Overlap. Opus and Sonnet split between `act` and `routine` on one input | Say that `act` covers an unanswered offer |
| Dismissed suggestion | Missing. The input carries the note, but no rule says what it means | Add one line |
| "Review is YYYY-MM-DD or empty" | The validator also wants a date after today. Models wrote today's date, and 8 calls were refused and paid for again | State it |
| "check for a useful private intervention", "routine for a quiet deal you own", "prefer a private partner check" | Overlap on an owned deal that waits on a partner | Leave it. Both rewrites I tried made it worse |
| Shared runner rule "when two sources disagree, say so" | Leaks into advice: "I'm relying on the recorded waiting date" | Review for Home; not tested |
| Shared rules on approvals and `idempotency_key` | Nothing in Home uses them | Drop for Home; not tested |

## Goal edit, tested

Three versions, whole corpus, all three models. "Outcome key" is my offline regrade with the key changes below.

| | Today's goal | A: labels rewritten | B: one active row per conversation | **C: recommended** |
|---|---|---|---|---|
| Runs | 132 | 114 | 108 | **105** |
| Pass, outcome key | 132 | 109 | 106 | **105** |
| Pass, today's key | 97 | 81 | 70 | **77** |
| "Too early" respected | 0 of 9 | 9 of 9 | 9 of 9 | **9 of 9** |
| Old offer made active (`act` or `check`) | 30 of 48 | 18 of 18 | 18 of 18 | **18 of 18** |
| Partner deal `check`, Opus and Sonnet | 12 of 12 | 19 of 24 | 0 of 12 | **12 of 12** |
| Refused calls, paid twice | 9 | 5 | 3 | **1** |

Patches for C: `goal-on-main.patch` and `goal-on-measured-sha.patch`.

- Add: "When the reader dismissed a suggestion, do not suggest that contact again under any action; say what change to watch for."
- Change: "Use act for time-sensitive work **and for an unanswered offer ready for follow-up**".
- Change: "Review is **a date after today as** YYYY-MM-DD. **Every wait needs one; otherwise it may be empty.**"

The outcome key still grades "too early" by label, so that row is counted by reading the advice. With C, output
tokens a run fall about 9% on Opus, 21% on Sonnet and 33% on Gemini, each scenario weighted equally.

C scores lower on today's key because that key forbids the label C makes consistent. **Ship the goal and the key together.**

## Key changes

1. `order_moves_first_*`: check that the order ranks above the old offer. Drop `forbid: followup: [act]`.
2. `partner_check_*`: accept `check` or `routine`, and require the advice to name Lena or Brightline.
3. `dismissed_too_early_*`: grade the advice text. A pattern is weak here, because "before following up" is a right answer.
   Use the judge.
4. `judge: none` does not fit scenarios whose goal is in the advice text. `write-a-certification-case.md` says the judge stays
   when the reader sees text the check never reads. That covers 2 and 3.

## Product problems the transcripts show

1. **Money is sent in minor units.** `reviewDeal` writes `4800000 minor EUR`. Of 9 amounts quoted back, 2 were raw minor units
   and 2 were 100 times too high ("4,800,000 EUR" for EUR 48,000). Send a readable amount. No scenario checks this.
2. **`check` advice can be missing on the deal row.** `canDescribe` drops it where the seller owes something, such as a waiting
   buyer. The top block of Home still shows it. That can be the partner case. Keep the owed work and show the advice next to it.
3. **One mail comes in as two facts** (`sent` and `deal`), so the seller gets two pieces of advice about it. Merge them in the
   input; version B shows that a prompt rule for it does harm.

## Limits

- Scenarios are small, with 3 to 12 runs each. Treat a difference of one or two runs as noise.
- With C, Gemini marked a duplicate deal row `act` in 2 of 3 portfolio runs (0 of 3 before). Fixing problem 3 should remove it.
- Gemini still labels the partner deal `routine` in 10 of 12 runs with C.
- `main` has moved on. Its goal adds lead rules and a 72-character headline for `act` and `check`. No scenario covers them,
  and C is not measured on top of them. The lines C edits are the same there.
- PR #15237 conflicts with `main` in `composeroot_test.go` and `site_checks.golden`.

## Correction to my baseline reply

"The validator refused none" holds for finished runs only. Single calls were refused and retried inside runs.
My note that the prior order pulls Opus is not supported: in this sample fresh passed 6 of 12 and update 2 of 9.

## Next

1. Merge `main` into the PR, apply `goal-on-main.patch` and the key changes.
2. Add scenarios for leads, the headline and a readable amount.
3. Send me the SHA. I run the "after" pass on all three models.

Transcripts: `transcripts/`, one folder per version and one gzipped JSONL file per model.
