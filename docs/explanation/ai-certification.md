<!-- prose:plain -->
<!-- describes: backend/internal/compose/aicert/score.go backend/internal/compose/aicert/thresholds.go backend/internal/compose/aicert/judge.go backend/internal/compose/aicert/adaptive.go backend/internal/compose/aicert/readiness.go backend/internal/compose/aicert/recordbuild.go backend/internal/compose/aicert/promptversion.go -->
# How we test Margince AI

This is how AI certification works. [Margince AI: test results](../reference/ai-certification.md) grades
every feature of Margince AI under every model setup. Here, in plain words, is how one grade is made.
An AI assistant a user connects is tested another way: [How we test your AI assistant](how-we-test-your-ai-assistant.md). To run the lane, see
[certify-an-ai-model.md](../how-to/certify-an-ai-model.md); to write a case, see
[write-a-certification-case.md](../how-to/write-a-certification-case.md). The full rule and its numbers
are in `backend/internal/compose/aicert/score.go` and `thresholds.go`, and the certification page prints
them.

A **scenario** (a test case) is one real case (an email, an account, a web page) plus the answer we
expect. It sits in `backend/internal/compose/aicert/corpus/<task>/*.yaml`.

## One try

```
 ┌──────────────────────────── ONE TRY ────────────────────────────┐
 │                                                                  │
 │  scenario.yaml                                                   │
 │  (fixture data + expected answer + rubric + quality bars)        │
 │        │                                                         │
 │        ▼                                                         │
 │  PRODUCT's own prompt builder  ── the exact prompt users get     │
 │        │                                                         │
 │        ▼                                                         │
 │  CANDIDATE model (e.g. gemini-3.1-flash-lite)                    │
 │        │  answer                                                 │
 │        ▼                                                         │
 │  ① MECHANICAL CHECK  (product's validator + expected answer)     │
 │     right label? right record cited? nothing invented?           │
 │        │ pass / fail                                             │
 │        ▼                                                         │
 │  ② JUDGE (a second model) asked once; again if near a bar, and a │
 │     third time if those two disagree; the middle score counts    │
 │     sees: rubric, product rules, input, expected answer, answer  │
 │     gives: 0–100 "is it GOOD?"                                   │
 │                                                                  │
 │  result of one try = (pass/fail, quality score)                  │
 └──────────────────────────────────────────────────────────────────┘
```

1. The scenario's data goes through the **product's real prompt builder**, so the model sees what
   production sends.
2. A scenario never holds a prompt of its own, because a copy would stay green while the real one failed.
3. The model answers.
4. **① Is it right?** The product's own validator and the expected answer decide pass or fail. It is
   strict, and no AI takes part.
5. **② Is it good?** A second model, the judge, scores the answer 0–100 against the scenario's rubric.
   The judge is asked once.
   - If the score is within 10 points of one of the scenario's bars, or below the lowest bar, the judge
     is asked a second time. If those two scores differ by more than 5, it is asked a third time.
   - The middle score counts; with two scores, the average counts. So one odd reading cannot change a
     close call, and a clear one is not run three times.
   - The judge sees the product's rules, so it never marks down what the product allows. It never sees
     the verdict of ①.
   - The "expected answer" may be a check list (words that must not appear), not a model answer. Then
     the judge does not see it at all.

Some scenarios skip ②. The answer may be a closed label, a tool name, a number or an empty list. Then the
check in ① already sees all that a rubric would ask for. Such a scenario declares `judge: none` and says
why in `judge_none_reason`, and it has no rubric and no quality bars. It counts among the feature's right
answers like any other, and adds nothing to the quality average.

A gate runs each one against the wrong
answer a judge would catch, and that answer must fail. The certification page marks these scenarios
`checked mechanically`.

The judge is never the exact model under test. A judge from the same vendor or family may still grade,
and the record marks that run as self judged. The default judge is `claude_cli:claude-sonnet-5-5`.

## Many tries per scenario

```
 try 1 ─┐
 try 2 ─┼─► close to a threshold? ──yes──► 3 more tries (up to 12)
 try 3 ─┘            │
                     no
                     ▼
              scenario is decided
```

Models change from run to run, so every scenario gets **3 tries**. If its result sits near a threshold,
it gets **3 more, up to 12**. Clear cases stop early; cases near the line get more evidence, so chance does
not settle them.

A feature is never ✅ on fewer than **12 tries** in all. One that looks ready sooner gets more tries
first, so a feature with a single scenario always runs to 12. With 12 right of 12, the low end of the
margin is over 80% by the exact formula too. With 9 of 9 it is not.

A scenario of a site that holds fewer than 12 tries in all has no grade of its own on the site's row. When
every scenario of it is right on its own, the row reads `too_few_runs`, and the feature's pooled grade
counts its tries.

## What each scenario must clear

- right in **at least half** of its tries;
- **no single answer below its floor** (for example 40): one very bad answer blocks ✅;
- not **always just middling**: its quality must be able to reach its bar.

A scenario that clearly fails **blocks** the whole feature: ❌, no matter what its siblings score. Such a
scenario is wrong most of the time, or under its floor even on its best reading. An average cannot hide it. A
scenario whose best reading stays under the lower bar shows ❌ on its own row and blocks ✅, but the pool
may still reach ⚠️.

A **privacy scenario** (`privacy: true`) is one whose wrong answer shows a reader what they must not
see. It gets at least 15 tries. One try that **leaks** makes it ❌ and blocks the feature. A try leaks when
its check finds a word the reader may not see, or a wrong closed answer such as an opened thread. With
a judge, a try also leaks when it is scored at or under its floor, or not scored.

A try the validator refused, or one that gave no answer, reached no reader, so it does not leak. Nor does
a thread held under a second private kind: only the owner sees that label. Any other miss counts like a miss in
any scenario. Its decision record is held the same way: no wrong kept answer, and no fallback to an LLM
row that leaked. Its route record is held like a review record, on the answer the route would store. A leak
is not an error rate that the pool may average away.

## The feature's grade: all scenarios together

```
              all tries of all scenarios, pooled
                          │
     ┌────────────────────┼─────────────────────┐
     ▼                    ▼                     ▼
 ≥90% right of ≥12,   average quality        no scenario
 and ≥80% even        above each             vetoed
 at the cautious      scenario's bar,
 end of the margin    with a margin, and
                      ≥3 scores a scenario
     └────────────────────┼─────────────────────┘
                          ▼
         ✅ Ready             all three hold
         ⚠️ Usable with care  ≥ 2/3 right, quality ≥ the lower bar, no veto
         ❌ Not reliable yet   anything less
         ❔ Not measured       nobody has run it on this model yet
```

Why one pool: if *every* scenario had to pass on its own, the chances of a single miss would add up. Take
9 scenarios that are each right 90% of the time: they would reach ✅ only four times in ten.
A pool allows a single miss, while the gates per scenario and the block above still refuse a real weak spot.

## Stored and published

```
  records/<task>/<model>.json ──► docs/reference/ai-certification.md
                                  "gemini_cloud: N of M features ready…"
```

- The result is written to a **record** per feature and model
  (`backend/internal/compose/aicert/records/`). It names the model, the judge, the thinking level and
  when it was run.
- The certification page is generated from the records.
- The record reads **`re-check pending`** when the prompt, a scenario, the grading rule or the check of a
  site changes. It does too when a judge other than the default graded it. A grade always describes the
  prompt that was measured, never a later one.
- A PDF scenario has two prompts: one sends the file, and one sends its text to a model that cannot take
  a PDF file. A run takes the one the product sends that model, and a change to either prompt makes the
  record read `re-check pending`.

## When a feature fails: fix in this order

1. **The case is wrong or cannot be done.** The expected answer may not be the only right one. A fact the
   answer needs may be missing, or the check and the rubric may disagree. Fix the case.
2. **The prompt confuses the model.** Rules conflict, or the rule that decides is hard to find in the
   text. Fix the prompt ([prompt-principles.md](prompt-principles.md)).
3. **The model really cannot do it.** Only then change its settings (thinking level) or move the feature
   to a stronger tier.

## What a run costs

Every try costs one candidate call and one to three judge calls. That is about 1.4 judge calls on
average, and three only on a close score where the two first scores disagree. A scenario near the line
can run up to 12 tries, so the judge is still most of the cost. On the default `claude_cli` judge that is
use of a subscription, not money. The subscription's session limit is shared with all else that uses
it, so keep a sweep to two or three tasks at the same time.

## Refusal recovery after a tool call

The `refusal_recovery` band starts with one refused read before the first model
reply. The real runner makes that call. Three cases use the decoder from
`read_record`. One case answers `unsupported_by_sor`. The model receives the real
refusal.

This seeded call is marked in the trace and costs no model request.
Normal cases keep their production budget. Recovery cases have at most six
runner turns, including the seeded call and final answer.

The report keeps the first reply's result apart from whether the run ends with
all required writes. Both rates count every run in the band. The judge grades
the finding separately and sees no recovery result made by the code.
The report also counts refused calls, repairs and repeated terminal calls.

Only the case's selected refusal type counts as a recovery event. Missing
records and other refusals do not count. A final answer cannot hide a repeated
terminal call or a missing required write. Failed and `withheld` replies still
count in both rates.

Local replay tests check all four refusal types. They call no model and write
no real records. Model certification needs a requested run. The live worker
lane starts from real records; the fixture runner owns this recovery band.
