# Round 4: seven whole days

Code under test: the branch at `4c852921` with the patches in this folder. The patches here are for `d9a11b30`. Built there, all 18 requests are the same,
byte for byte, so the results hold for it. One difference: `d9a11b30` allows 13,000 output tokens, the runs had 16,384.

Every model ran the same 7 days, 3 times each. The judge of the reasons was the same for all (Claude Haiku 5.5).

| Model | Goal | Every action right | Right first item | Reason, median | Cost per run | Time, median |
| --- | --- | --- | --- | --- | --- | --- |
| Gemini 4 Hydrogen low | C | 21 of 21 | 21 | 82 | $0.081 | 25 s |
| Gemini 4 Hydrogen default | C | 20 of 21 | 20 | 81 | $0.079 | 25 s |
| Sonnet 5.5 | B | 21 of 21 | 21 | 86 | $0.123 | 56 s |
| Sonnet 5.5 | A | 19 of 21 | 19 | 86 | $0.126 | 53 s |
| Opus 5.5 | B | 19 of 21 | 19 | 88 | $0.191 | 41 s |
| Gemini 3.8 Flash default | B | 16 of 21 | 19 | 62 | $0.030 | 24 s |
| Gemini 3.8 Flash low | C | 14 of 21 | 17 | 62 | $0.028 | 15 s |
| Gemini 3.8 Flash low | B | 13 of 21 | 17 | 63 | $0.027 | 17 s |
| Gemini 3.8 Flash low | A | 2 of 21 | 18 | 62 | $0.031 | 25 s |

Goal A is the old text. B settles the five rules. C is B with two sentences made clearer (one action per person, a partner check stays
its own item). C is what the patch holds. Sonnet and Opus ran the seven days on B only.

## The partner case from the old scenarios, 6 runs each

Column A comes from round 3, on an earlier commit.

| Model | A | B | C |
| --- | --- | --- | --- |
| Sonnet 5.5 | 6 of 6 | 3 of 6 | 3 of 6 |
| Opus 5.5 | 12 of 12 | not run | 6 of 6 |
| Gemini 3.8 low | not run | 4 of 6 | 6 of 6 |
| Gemini 4 Hydrogen low | not run | not run | 6 of 6 |

Sonnet's three misses on C say the right thing: answer the buyer, settle it with the partner first. They put it on the deal and not on the
mail, and this old key accepts only the mail. The key was not changed, because the old scenarios are the baseline.

## Limits

- Two keys were made fairer after the first answers were read, for all models: on the first day the noon check with a colleague may lead too;
  on the outreach day a task on a lost deal is not judged, because the input never says that the deal is lost.
- The rubric of the two account owner days asks for a question about the start date. A question about the open price split is as good, and it
  got 40 to 60. So the reason scores of those days are too low, for all models.
- 3 runs per day are few. A gap of one or two runs is not a difference.

`grades.txt` has every run. `grade.py` is how the actions were graded from the traces.

The patch files carry a placeholder author. Commit them under your own identity.
