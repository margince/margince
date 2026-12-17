# From the database to what the AI reads

All examples on this page are made up.

No AI is used in these steps. They are plain code: the same data always gives the same text.

## The whole way

```
 DATABASE                                                       what is stored
 mails, notes, calls, meetings, tasks, deals, leads
    |
    |   1. PERMISSION   only what this seller may see           was there before
    v
 +------------------------------------------------------------+
 | 2. CLEAN                                  by the analyzer  |
 |    cut old quoted mail and signatures                      |
 |    480000 minor EUR      ->  4800.00 EUR                   |
 |    09:00 UTC             ->  14:30 local time              |
 |    same mail twice       ->  once                          |
 |    "Not right" answer    ->  ends when the advice changes  |
 +------------------------------------------------------------+
    |
    v
 +------------------------------------------------------------+
 | 3. CHOOSE                                 my patch         |
 |    per deal: the newest 3 entries                          |
 |            + the last message we RECEIVED                  |
 |            + the last message we SENT                      |
 |            + 2 notes                                       |
 |    leads: people waiting for an answer come first          |
 +------------------------------------------------------------+
    |
    v
 +------------------------------------------------------------+
 | 4. LABEL                                  my patch         |
 |    RECEIVED / SENT / CALL / MEETING / NOTE                 |
 |    from database fields, never from words in the text,     |
 |    so it works in every language                           |
 +------------------------------------------------------------+
    |
    v
 +------------------------------------------------------------+
 | 5. GROUP AND WRITE                        my patch         |
 |    plain text, not JSON                                    |
 |    tasks and mails stand under their deal                  |
 +------------------------------------------------------------+
    |
    v
 +------------------------------------------------------------+
 | 6. FIT                                    my patch         |
 |    normal day: up to 800 characters per message            |
 |    full day: our own text gets shorter first,              |
 |              what others wrote gets shorter last           |
 +------------------------------------------------------------+
    |
    v
 AI reads it and answers
```

## The same deal, before and after

Before (step 2 only):

```
{"id":"f7","kind":"deal","record":"r1","summary":"Your deal: Alder (Offer) 4800.00 EUR
\n2026-01-04T10:00:00+07:00 email r2 outbound by you Any news?
\n2026-01-03T10:00:00+07:00 email r3 outbound by you Did you see my mail?
\n2026-01-02T10:00:00+07:00 email r4 outbound by you Just checking in","owner":"me"}
{"id":"f1","kind":"task","record":"r1","summary":"Follow up Alder", ...}
```

The AI sees 3 reminders from us. It does **not** see that Ana asked us to wait.

After:

```
## MY DEALS
f7 | Your deal: Alder (Offer) 4800.00 EUR; last received: Mon 22 Dec, sent: Sun 4 Jan | r1
  f1 ! | task | Follow up Alder | due Mon 5 Jan 2026 | r1
  SENT Sun 4 Jan 2026 10:00, email by you (r2): Any news?
  SENT Sat 3 Jan 2026 10:00, email by you (r3): Did you see my mail?
  SENT Fri 2 Jan 2026 10:00, email by you (r4): Just checking in
  RECEIVED Mon 22 Dec 2025 09:12, email by Ana Berg (r5): Please wait until 20 January.
  NOTE Fri 19 Dec 2025 16:00 (r6): Call with Ana. Budget is approved in January.
```

## Who did what

| Step | Who | State |
|---|---|---|
| 2. Clean | Analyzer | In PR #15237, commit `47531087` |
| 3 to 6 | Runner | POC patch, tested, not in the PR |

## Did it help?

More of the facts that matter reach the AI, and a full day gets a review. It does not make the input cheaper: it uses the free space to show more facts. Results on invented data are in `../round-3/`.

## Foot-guns

| Foot-gun | State |
|---|---|
| "5 days ago" changes every day, so saved advice is thrown away | Fixed: real dates only |
| Calling every received mail "customer". It can be a partner or a colleague | Fixed: RECEIVED plus the name |
| Our 3 newest mails hide the customer's last mail | Fixed |
| A Deal Room reply is stored as a note, and today notes are left out. Caused by my own earlier advice | Fixed |
| The newest leads are dropped when there are more than 24 | Fixed: waiting leads first |
| Mail text could look like a new line of our format | Fixed: one message, one line |
| A mail that was blocked and never left is shown as "sent" | **Open.** In the code, both versions |
| A mail says "we will show you the estimate" and the AI says the estimate was sent | **Open.** |
| Signature cutting uses English and German words | **Small risk.** |
| Signatures and legal text still reach the AI in some mails | **Open.** Costs space, loses nothing |

## Files

Branch `eval/home-results`, folder `eval-results/transform/`:

- `home-brief.patch`: the code
- `proposal.md`: the technical version of this page
