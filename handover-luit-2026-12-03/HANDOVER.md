# Handover for Luit: Joschua's unlanded work (3 Dec 2026)

Joschua's GitHub account is suspended and he is away for 4 to 5 days. This folder holds the work from the last week and a half that exists only on his laptop or in PRs GitHub no longer shows.

Every item is rebuilt on today's public `main`, commit `5cc57017de` ("fix(api)!: an archived record answers one way on every kind (#13442)", 2 Dec). Fetch main first so the bundles find their base:

```bash
git fetch origin main
```

Each item comes two ways. They hold the same change, so use one:

- `<item>.bundle`: a one-commit git bundle with branch `handover/<item>`.
- `<item>.patch`: the same commit as a `git am` patch.

Commits are authored as Joschua with the Claude co-author line. Nothing was pushed, and no issue or PR exists for the new branches.

## Already done, nothing to hand over

- **Website forms as one table** (PR #13673) and **company Tasks tab as one list** (issue #13702, PR #13719): you already rescued both into main in #14129 (#14046 and #14047).
- **Home Horizon**: you already have it.

## 1. A task's Email button opens the composer

- **What:** the Email button on a task (and every email address link) used to hand the reader a `mailto:` link whenever they had no connected mailbox. Now the shell hosts the composer for every reader. Without a mailbox, the composer says "No mailbox is connected", links to Connections and holds Send. `mailto:` stays only where nothing hosts a composer, such as stories and tests. The check is removed in both places it lived: `lib/writeto.tsx` and the contact page's `writetohost.tsx`.
- **Issue / PR / artifact:** none. Joschua reported it with screenshots on 30 Nov.
- **State:** finished. It was staged but never committed (a stale git lock file blocked the commit). It is committed here on today's main with no conflicts. `tsc -b` is clean, and the 4 touched test files (82 tests) pass.
- **Left to do:** `make check`, an issue and a PR.
- **Files:** 9 in `frontend/src` (`contactlink`, `contactpage.drawers`, `leads.record.test`, `writetohost` and its stories and tests, `lib/writeto.tsx`).

```bash
git fetch handover-luit-2026-12-03/task-email-composer.bundle handover/task-email-composer:handover/task-email-composer
```

## 2. Analytics plate labels start on one line (PR #13718)

- **What:** on the Analytics Overview plates, a reading's name that wraps (such as "Modelled quarter finish") used to rise above its neighbours. Now every name starts at the top of the row and the figures stay level. It is one CSS rule in `frontend/src/features/analytics/analytics.board.css`.
- **Issue / PR:** PR #13718 passed CI but was never merged. Its other commits (putting the Overview header and layout back) are already on main, so only this rule is left.
- **Context:** the same thread made mockups for a redesign of every Analytics tab, still waiting for Joschua's pick: [Analytics: one page per question](https://claude.ai/artifact/3iraAxLa6jgZmj13uhDhpM). No code exists for that.
- **State:** applies to today's main with no conflicts, and `tsc -b` is clean. There is no test for this rule.
- **Left to do:** a look at the Overview plates, then merge. You can also reopen #13718 if GitHub still shows it.

```bash
git fetch handover-luit-2026-12-03/analytics-labels.bundle handover/analytics-labels:handover/analytics-labels
```

## Applying

From the repository root, with this folder next to it, use the patch instead of the bundle:

```bash
git switch -c fix/task-email-opens-composer origin/main
git am handover-luit-2026-12-03/task-email-composer.patch
```

If main has moved past `5cc57017de`, use `git am -3` so git can merge small conflicts itself.

## Left out on purpose

- **Worklist filters B** (the calmer filter head in Home's Worklist drawer): Joschua keeps this one for when he is back.
- **The AI orb "ready for you" branch** (`claude/project-thread-a4bu8z`, 13 Nov): too old for this handover, and main has reworked the agent panel since.
- Older local work from before 21 Nov: the WhatsApp import history, the dev-trial switch, seat-count docs, the held-contact scan, the task-why context, and old stashes from July and August. All of it is stale or already superseded on main.
