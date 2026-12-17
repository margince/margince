# Home reviewer, round 3: corrected conclusion and a second patch

This corrects parts of `home-round-3.md`. Four AI reviewers read the saved requests and replies again (23 scenarios, 3 models, 3 runs). I checked the claims below against the raw replies, except where the text says otherwise. The first patch and its gains stay as posted.

## 1. Corrected conclusion

**"Gemini 69 of 69" was too good.** Part of it came from answer keys that let a miss pass. With stricter keys on the same replies:

| First patch, 69 runs each | Action right, keys as posted | Action right, stricter keys | Same, if a left-out deal is not counted as wrong |
|---|---|---|---|
| Opus 5.5 | 65 | **65** | 68 |
| Sonnet 5.5 | 68 | **66** | 67 |
| Gemini 3.8 Flash | 69 | **59** | 59 |

- **Opus is not worse at choosing the action.** Three of its four misses leave out one deal whose only step is already covered by a task above it. The fourth is the right action on the deal row, where the key accepts only the mail row.
- **Gemini is the cheapest and passes the validator, but misses more work.** It let the partner check rest in 5 of 6 runs, the promised estimate in 3 of 3, and the unanswered offer in 2 of 6.
- **Gemini marks one thread `act` twice** in 9 runs. Opus and Sonnet never do. No key checks this today.
- **Gemini never says to check who may sign**, in 6 of 6 runs with a contract or a signed offer. Opus and Sonnet say it in 6 of 6.

**Please do not choose a model from our first table.** On actions, Opus and Sonnet are level and Gemini is behind. This is the model's default thinking level, with few runs per case. Gemini at `low` is not tested yet.

**The reason scores are not comparable between models.** Sonnet judged Gemini, and Gemini Flash-Lite judged the other two. The Sonnet judge also gave low scores of 12 to 40 because a reply "failed validation", although the new validator accepts those same replies. One AI reviewer with one standard gave 36, 34 and 29 of 36 (I did not check each of these) (Opus, Sonnet, Gemini) on the new scenarios, where the judges gave 34, 32 and 24. The order stays, the gap is smaller.

**Caching: I drop the plan to move the goal before the random marker.** I tested it. Gemini cached nothing when only the goal was the same and the day was different. On Claude the fixed rules are already cached, and the gain is small. The calls inside one run are already cache-friendly: a reviewer compared 180 call pairs, and each time the next request starts with every byte of the one before. No code change is needed.

## 2. Second patch: `home-fixes-2.patch`

Apply it after `home-fixes.patch`. 102 lines of product code added, 29 removed, plus tests and the 12 new scenarios built again.

```
git fetch origin eval/home-results
git show origin/eval/home-results:eval-results/transform/home-fixes.patch | git apply
git show origin/eval/home-results:eval-results/transform/home-fixes-2.patch | git apply
```

| # | Bug | Fix | Where |
|---|---|---|---|
| 1 | A deal's description is cut at 180 characters, in the SQL **and** again in the fact | 600 in both | `homedeals.go`, `dealfacts.go` |
| 2 | A meeting recap is cut at 800, so its action list is lost | A meeting or call of the last 7 days keeps up to 3,000 | `entries.go`, `leads.go` |
| 3 | A full day drops the deal behind its own urgent task or mail. In our full-day scenario the reviewer said "check the offer", but the offer's deal was not in the request | What belongs to an obligation is dropped last, and its newest entries keep 240 characters | `fit.go` |
| 4 | A lead who wrote to us is dropped like a quiet lead | It stays longer | `fit.go` |
| 5 | Seconds and time zone on every time; "author is deal owner" when that is the reader | Removed. `Clock` gives the zone once | `entries.go`, `dealfacts.go` |

| Measured on the requests, no model called | First patch | Both patches |
|---|---|---|
| Full-day scenario: items sent | 101 of 137 | **113 of 137** |
| Full-day scenario: terms of the urgent offer visible | no | **yes** |

The price: a full day can send a few quiet items less. **No model has run on the second patch yet.** So it proves that the facts arrive, not that the answers get better.

Checks that pass: unit tests (`homereview`, `sellerday`, `deals`, `aicert`, `compose`, `agents`), gates, `craft static --strict`, `comment-budget`. I did not run the full integration lane or `make check`.

**Why tokens went up.** The old request was small because it lost content: empty website enquiries and dropped deals. Against the same day without any shortening, the request is still clearly smaller.

## 3. For you to decide

**Answer keys.** I changed none of them, because the 11 old ones are our baseline. `round-3/tool/strict.py` holds the stricter rules, and `round-3/strict-keys.txt` the result per run.

| Scenario | Today | Proposal |
|---|---|---|
| `partner_check_*` | passes when the partner is left to rest | the partner item must be `act` or `check` |
| `promised_estimate_*` | passes when the estimate due tomorrow rests | one of its items must be `act` or `check` |
| `order_moves_first_*` | passes when the unanswered offers rest | one of the two must be `act` or `check` |
| `blocked_mail_*` | passes without an `act` on the buyer's request | the mail or its task must be `act` |
| `morning_mail_for_colleague_*` | allows `check` on a colleague's mail | `check` is wrong there |
| `request_inside_a_long_mail_*` | accepts only the mail row | accept the deal row too |
| `dismissed_too_early` rubric | asks "what change to watch for" | the goal bans "watch", so remove it |

**Goal text.** These rules pull against each other:

1. "Every open deal needs a brief" against "avoid duplicate outreach". This is why Opus leaves a deal out. One rule could end it: one `act` per matter, and the other row is `routine` and points to it.
2. "Prefer a private partner check" does not say that it comes before the answer to the buyer.
3. "If a week has passed, check the thread now" against "never infer a reply is owed", for leads who never answered.
4. No rule says that a newer note about a finished call outranks the open task for that call.
5. `Partial: true` is sent, but no rule explains it.

**One product bug I did not fix.** A colleague's internal mail about a deal counts as our last mail to the buyer. The deal says "sent 16 June", although the buyer got nothing that day. The same mail is `RECEIVED` in its own item. It needs a recorded field for "internal", not a rule on words.

## Next

1. You review both patches and the keys, and post the new SHA.
2. Then I run Gemini at `low` on all 23 scenarios, with cached tokens recorded, and the four private days again on the new input.
3. I suggest one judge for all models. It should see only the accepted reply.
