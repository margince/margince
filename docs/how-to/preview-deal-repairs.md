# Preview deal repairs

`worker deal-repair-preview` lists deals that may hold a wrong value. It reads and
writes nothing. A row is a question for you, and it does not say that a value is wrong.

## Run it

The worker reads its database from `MARGINCE_DSN`, like any other worker run.
`--workspace` takes the workspace id of the installation. Read it from that database:

```
SELECT value->>'id' FROM installation_state WHERE key = 'installation_company';
```

```
worker deal-repair-preview --workspace <workspace-id>
```

The command reads every deal of the installation. Its output names deals, so treat it
like any other export.

## Read the win chance list

Each group is one deal whose win chance the same message lowered more than once.

| Line | Meaning |
| --- | --- |
| `Messages` | The ids of the messages that the reductions rest on. |
| `Later buyer messages` | Authenticated messages from the deal's stakeholders after the first reduction, not marked unrelated. Listed messages do not count. |
| `BEFORE`, `AFTER` | The win chance before and after the reduction. `(stage today)` means the change kept no earlier value. |
| `Undo available` | Nothing has changed these fields since. |
| `changed since` | A later write changed these fields, so Undo refuses. |
| `undone` | Someone took it back already. |

## Read the close date list

| `SWEEP WOULD` | Meaning |
| --- | --- |
| `repair_estimate` | The next nightly run replaces Margince's estimate with `NEW DATE`. |
| `ask_owner` | An estimate passed, and the next run asks the deal's owner. |
| `review` | Nothing changes the date. A user has to look at it. |

## Restore a value

Review the deal and its messages first. Margince has no bulk repair for these rows.

1. Open the deal and find the change by its date in the deal's history.
2. Choose **Undo** on that change. Undo takes back the newest change of a field only.
3. For an older change, type the right value on the deal. The `BEFORE` column of the
   oldest reduction shows where the win chance started.

For a close date, set the right date on the deal.

## Roll back a repair

A restore or a typed value is an ordinary edit, and the deal's history records it.
To roll it back, choose **Undo** on that entry, or type the earlier value again.

Margince does not lower or raise a win chance from one message twice. An Undo is not a
new message from the buyer, so the next night does not repeat the change you took back.
