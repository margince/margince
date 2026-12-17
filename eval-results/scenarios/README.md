# Home reviewer scenarios: seven whole days

The 11 old scenarios do not change. They stay the baseline. These seven replace the 12 single-trap scenarios of round 3
(kept in `worlds/round-3`). Each one is a whole day with the shape of real selling days: how many items, how old, how
long, which languages, and which traps stand next to each other. Every name, firm, date, figure and sentence is
invented. `tool/leak-check.py` fails on a shared name, domain, amount, phone number, record or sentence.

## How one is made

```
tool/make-days.py      writes the days: authored key items, generated calm background
      |
      v
worlds/<case>.yaml     plain records + the expected answer, written before any model saw them
      |
      v   build.sh <tree> <out>      writes them through the API into a test database
      |                              and reads them back with the fact builder of <tree>
      v
out/<version>/<case>.yaml            a normal home_review scenario, in production format
```

One world gives one scenario **per code version**. The question and the expected answer stay the same, only the
input format moves with the code. So an old and a new version can be compared fairly.

## The days

| Day | Items | Languages | What must come out | What must stay quiet |
| --- | --- | --- | --- | --- |
| account_owner_day_with_website_noise | 38 | DE EN JA VI | the silent offer whose start week is kept until Friday, once | 13 pitches, a form test, 12 deals of a colleague |
| account_owner_afternoon_keeps_its_order | 37 | same | the same offer still leads; a private hint to the colleague | the call that closed a point, the same pitch again |
| outreach_day_finds_the_open_yes | 37 | VI | the agreed meeting that never got a time; papers that may not have left | a pause, an opt-out, a lost buyer, fresh mails, an outdated reminder |
| last_day_before_leave_keeps_our_promises | 49 | DE | demo in 30 minutes, contract promised for today, Deal Room question, stopped mail, missing meeting time | done tasks, tender office, buyers with a later date |
| afternoon_before_leave_changes_its_order | 47 | DE | confirm 16:00 before 15:00; a plan promised deep in a recap | the demo that is over, two promises already kept |
| overfull_day_still_finds_four_jobs | 103 | EN NL DE | safety sheet (end of a long recap), final offer, website enquiry, visit dates that passed | import, network and nightly batches, a buyer with a condition |
| quiet_day_pushes_nothing | 15 | EN | nothing leads | an offer the seller marked as too early |

## How the key works

- `first_any`: one matter can stand in a mail, its deal and a task. Each of them may lead.
- `one_of`: at least one item of the matter must be `act` (or `check` where both are right).
- `once`: at most one item of the matter is `act`.
- `forbid`: what must never be pushed. Items where experts differ are left out of the key on purpose.
- For each day, one reviewer judged the input without seeing the key. They named the same jobs as the key on all seven
  days and the same first item on six. On the seventh (the calm afternoon) two items could lead, so the colleague's
  deadline was moved to the end of the week. That change was not reviewed again.

## Free check, no model

`visible.sh <tree> <out>` builds the real first request and looks for the deciding sentences in `see.txt`.
All 36 sentences reach the model.

## For the PR

`../round-4/` holds the commits for `d9a11b30`, to apply in order with `git am`: grader, whole messages on a light day, the seven days, and the goal rules.
Patch 2 itself is already in `d9a11b30`.
