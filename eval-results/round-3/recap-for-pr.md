# Home reviewer: recap of rounds 1 to 3, for your report and the PR

Use this in place of the model results in `home-round-3.md`. Part A may go into the PR body as it is. Part B must stay out of it.

## Part A. Ready for the PR body (invented data only)

### Does the reviewer choose the right action?

23 scenarios, 3 runs each, 69 runs per model, with the 10 fixes of `home-fixes.patch`.

| Model | Right action, current keys | Right action, stricter keys | Cost per review, normal / full day | Time, normal / full day |
|---|---|---|---|---|
| Sonnet 5.5 | 68 | **66** | $0.059 / $0.175 | 24 s / 51 s |
| Opus 5.5 | 65 | **65** | $0.081 / $0.297 | 17 s / 54 s |
| Gemini 3.8 Flash | 69 | **59** | $0.022 / $0.054 | 7 s / 18 s |

- Action comes first, because it decides what the seller does. Sonnet and Opus are level, and Sonnet costs less. Gemini is the cheapest and fastest, but lets more work rest.
- The current keys let some misses pass, so 69 of 69 for Gemini is too good. The stricter keys are a second reading of the same replies. They are not in the corpus.
- Three of Opus's four misses leave out one deal that a task already covers.
- Thinking level: the model's default. Gemini at `low` is not tested.
- Cost is the full input price without a cache discount. "Normal" is the new scenarios without the full day. Gemini's replies were recorded before two of the fixes, so its cost is lower now.

### What did the fixes change?

12 new scenarios, 36 runs per model.

| | Before (`bd021b70`) | With the fixes |
|---|---|---|
| Right action, Sonnet | 25 | **35** |
| Right action, Gemini | 28 | **36** |
| Whole review refused, Sonnet / Gemini | 6 / 8 | **0 / 0** |
| Deciding words reach the model | 10 of 12 scenarios | **12 of 12** |

These use the current keys on both sides. Opus did not run on the old version.

### Known limits

- Three runs per case. A difference of one or two is noise.
- Reason scores are not comparable between models, because different judges scored them. Do not rank models by them.
- The second patch (cut texts, full day) is measured on the requests only. No model has run on it.

## Part B. Keep out of the PR

The repository is public, and its rules forbid numbers measured on an install. Please leave out every number from the **four private days**: must-do items, key sentences, wrong statements, request sizes, items sent and cost per seller. The PR can say "also checked on private data, with the same direction". The full-day and other scenarios are invented, so they are safe.

## What changed in our conclusions

| We said | Correct now |
|---|---|
| Gemini is best on action, 69 of 69 | It is behind: 59 of 69 with stricter keys |
| Opus is weaker on action | It is level with Sonnet: 65 against 66 |
| Gemini's reasons are far behind | Still the weakest, but part of the gap came from the judge |
| Move the goal before the marker to save cache cost | Dropped. No gain on Gemini, small on Claude |
| Cache state unknown | Calls inside one run are cache-friendly. Sellers share too little text for a real saving |
| The fixes were meant to save tokens, but tokens went up | The old request was small because it lost content. The shortening still saves a lot against sending everything |

## State

| Item | State | Who |
|---|---|---|
| `home-fixes.patch`, 10 fixes | applied by you as `686c3f98` | you push |
| `home-fixes-2.patch`, 5 fixes | posted, made for `bd021b70` plus the first patch | I rebase it on your SHA, then you review |
| 6 stricter or wider answer keys, 1 rubric | proposed | you decide |
| 5 goal rules that pull against each other | proposed | you decide |
| A colleague's internal mail counts as our last mail to the buyer | open bug | you |
| Token estimate is about 1.65 times too low for Claude | open | you, with the maintainer |
| Next run: Gemini at `low` on 23 scenarios, then the four private days | **on hold** | I start when your SHA has both patches |

## What I need from you before the next run

1. The pushed SHA with the first patch. I rebase the second patch on it.
2. Your answer on the second patch, the keys and the goal rules, so all of it goes into one run.
3. Any bug you find. It goes into the same run.
