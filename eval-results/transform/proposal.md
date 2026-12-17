# Proposal: choose, label and fit the Home review input

- Patch: `home-brief.patch`, on top of `47531087`. It is a proof of concept for you to review and implement.
- It changes how facts are chosen and written. It does not change the goal, and it adds no model call.
- It reads recorded fields only, never words in a text, so it works in every language.

## What it does

```
 your steps (kept)                     new steps
 amounts, local time, quotes,   ->     1. choose   2. label   3. group   4. fit   -> model
 one fact per mail, "Not right"
```

| Step | Change | Where |
|---|---|---|
| 1. Choose | Per deal or lead: newest 3 exchanges, plus the newest of each label (so the last received message stays), plus 2 notes | `sellerday/exchange.go` |
| 1. Choose | Leads that wait for an answer come first, then the newest exchange | `urgentFirst` in `sellerday/facts.go` |
| 2. Label | RECEIVED, SENT, CALL, MEETING, NOTE, DEAL ROOM, or SENDER SIDE UNKNOWN, with the writer's name | `entryLabel` |
| 3. Group | Plain text, not JSON. Tasks and mail stand under their deal. One message is one line, so its text cannot look like a fact | `homereview/brief.go` |
| 4. Fit | Text length steps down until the evidence is at most 80,000 bytes. Received text and notes get shorter last | `rooms` in `brief.go`, `Prepare` |

## Test

Checked on private test days with answer keys. The results are not on this branch, because the repository is public. Results on invented data are in `../round-3/`.

**What it does not do:** it does not save tokens, it does not improve the first item, and it marks more items `act`. Check these three in the engine round.

## Decisions for you

1. **Is more input worth it?** If not, lower `briefRoom`. Below 400 characters a message, the loss of facts is steep.
2. **Format and choice can ship apart.** Steps 1 and 2 fix wrong advice. Steps 3 and 4 make a full day fit.

## Found during the test

**Item 13: a mail that never left is shown as sent.** `includeDeals` and `leadHistory` read with `AuthorsOnly`, which skips the delivery state. So a parked or bounced mail looks like a normal sent mail, and the advice says "no answer yet". The follow-up list is right, because `awaitingTheirAnswerSQL` uses `undeliveredSQL`. Not fixed in the patch. Suggestion: give this read the delivery state and label such a mail NOT DELIVERED.

**Item 14: Deal Room replies are missing at `47531087`.** They are stored as notes, and the history now asks for `InteractionKinds()` only. This comes from my own earlier advice. The patch fixes it.

**Item 15: an announced document is read as a sent one.** A mail that announces a document can be described as containing it. Idea, not tested: print the recorded attachments, or "no attachment", on each sent mail.

## Checks

- Unit tests for `sellerday`, `homereview`, `textcut`, `dealstatus` and `aicert` pass. `craft static --strict` and `comment-budget` pass.
- New tests: our later mails do not hide the last received one, notes keep their places, a Deal Room reply stays, dates stay stable from day to day, lead order, a full day fits, a message cannot fake a line, a long message keeps its ending.
- Changed tests: those that read the old one-line `Summary` format, and one that fixed the lead order by position.
- `site_checks.golden` is updated, so the records for `home_review`, `morning_brief` and `overnight_at_risk_sweep` turn stale.
- Two gates fail with and without the patch: `TestWhetherAnActivityHappenedIsAskedOfItsOwner` and `TestReleasedDataTaskIDsStayInTheWorkerCatalog`.
- **Not run:** the integration lane, `make check`, and the paid engine lane.

## Next

Review the patch, take what you want into #15237 and post the SHA. Then I repeat this test and, when we agree to pay for it, run the engine round on all three models.
