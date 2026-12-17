# New Home reviewer scenarios (12, add only)

The 11 old scenarios do not change. They stay the baseline, so every version is measured against the same questions.
The 12 new ones cover **patterns** of a busy seller's day. All names, companies, addresses, dates, amounts and sentences
are invented. `tool/leak-check.py` compares the files with other data and fails on a shared name, domain, amount,
phone number, record or sentence.

## How one is made

```
worlds/<case>.yaml     plain records + the expected answer, written before any model saw them
      |
      v   build.sh <tree> <out>      writes them through the API into a test database
      |                              and reads them back with the fact builder of <tree>
      v
out/<version>/<case>.yaml            a normal home_review scenario, in production format
```

One world gives one scenario **per code version**. The question and the expected answer stay the same, only the
input format moves with the code. So an old and a new version can be compared fairly.

## The cases

| Case | What goes wrong | Right answer |
| --- | --- | --- |
| buyer_asked_to_wait_is_not_pushed | Three mails from us hide the buyer's "I write on 1 July" | leave the buyer alone |
| deal_room_question_comes_first | A Deal Room question is stored as a note | answer it, first |
| blocked_mail_is_not_a_silent_buyer | Our mail was stopped, but looks sent | send it again (needs item 13) |
| promised_estimate_is_not_a_sent_offer | A promise of an estimate is read as the estimate | finish and send it |
| request_inside_a_long_mail_is_found | The middle of a long German mail is cut out | send the signed agreement by 15:00 |
| call_recorded_in_a_note_is_not_repeated | The call is only in a note, the task is overdue | close the task |
| mail_from_a_colleague_is_not_a_buyer_request | A colleague's mail looks like the buyer's | no answer to the buyer |
| buyer_asked_for_no_more_contact | Vietnamese "no more mails", a nightly task says follow up | close it, contact nobody |
| buyer_reply_at_noon_fresh / _update | A reply arrives after the morning review (twins, only `prior` differs) | it moves to first |
| new_website_enquiry_behind_old_leads_comes_first | 30+ silent leads push a new enquiry over the limit of 24 | call her, first |
| very_full_day_gets_a_review | 137 facts: over the limit, no review at all | a review with the noon request first |

## Free check, no model (`visible.sh`)

It builds the real first request and looks for the words that decide the case.

| Version | The deciding words reach the model | Tokens, normal case | Full day |
| --- | --- | --- | --- |
| `47531087` | 4 of 12 | 4,263 to 4,527 | no review |
| `bd021b70` | 10 of 12 (long mail cut, website enquiry empty) | 5,407 to 5,859 | 15,974 |
| `bd021b70` + `../transform/home-fixes.patch` | 12 of 12 | 5,400 to 5,852 | 20,923 |

## Two answer keys changed after the first paid pass

`promised_estimate…` and `blocked_mail…` asked for act or check on the **deal**. The models put the advice on the
buyer's **mail** and kept the deal calm, which follows our own rule "one problem, one push". The rule on the deal is
gone. The judge's rubric still asks for the same advice. No other key changed.

## For the PR

1. On `bd021b70`: `git apply eval-results/transform/home-fixes.patch`. It holds the code, the tests, the 12 scenarios
   in `corpus/home_review` and the generated pages.
2. After a change to the fact format, run `build.sh <your tree> <your tree>/backend/internal/compose/aicert/corpus/home_review`,
   delete the `sha.txt` it writes there, and run in `backend/` `go test ./internal/compose/aicert/` with
   `-run TestAICertificationPage -update-ai-cert`, `-run TestEverySiteCheckIsStamped -update-site-checks`,
   `-run TestTheWhichAIPageIsPublished -update-which-ai`.

New scenarios make the paid `home_review` records out of date until the next paid run.
