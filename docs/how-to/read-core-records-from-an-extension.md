# Read core records from an extension

An extension can read deals, companies, signals, activities and the custom-field list through `tx.Core()`. Each read answers what the user who made the call may see, never more. This page is for an extension author. It assumes you already hold a transaction as in [add-an-extension.md](add-an-extension.md).

## The verbs

| Door | Verbs | Filters on `List` |
|---|---|---|
| `tx.Core().Deals()` | `Get`, `List` | `Search`, `StageID`, `OwnerID`, `CompanyID`, `Status`, `SourceSystem` + `SourceID`, `CustomFields`, `IncludeArchived` |
| `tx.Core().Companies()` | `Get`, `List` | `Search`, `OwnerID`, `Domain`, `Lifecycle`, `SourceSystem` + `SourceID`, `CustomFields`, `IncludeArchived` |
| `tx.Core().Signals()` | `Get`, `List` | `Kind`, `Status`, `ResolutionState`, `CompanyID`, `IncludeArchived` |
| `tx.Core().Activities()` | `Get`, `List` (and `Create`) | `Kind`, `Search`, `EntityType` + `EntityID`, `CustomFields`, `IncludeArchived` |
| `tx.Core().CustomFields()` | `List(ctx, object)` for `deal`, `company` or `activity` | none |

The query types and the page type are in `backend/pkg/extension/coreread.go`. The record shapes come from `backend/pkg/extension/crm`, the same ones the REST API documents. A date is the text `2026-01-31`.

A custom-field value comes back on the record in `AdditionalProperties`, keyed by column name such as `cf_region`. To filter on one, put the same name in `CustomFields`. A name that is not an active field answers `ErrInvalid`. `CustomFields().List` tells you which names exist.

Signal and activity filters cover the columns above. A filter on the details inside a signal's evidence is not built, because that data has no structured, indexed form yet.

## List the threads of a Teams channel

`tx.Core().ChatThreads().List` lists the threads of a Teams channel. Set `Unlinked: true` to get only those no record follows yet, so a unit can bind each with the `linkChannel` route; without it, linked threads are listed too. It reads the channel's messages and returns their text, and stores nothing.

| Field | Meaning |
|---|---|
| Query `Provider`, `Channel` | `teams`, and a channel the installation's bot is in and the installation approved. Any other channel answers `ErrNotFound`. |
| Query `Since` | Keeps threads with activity after it. |
| Query `ExactReplies` | Reads the remaining reply pages of a thread with `MoreReplies`, so `Replies` and `UpdatedAt` are exact. Each extra provider call spends the read allowance, and one list makes at most 20 extra calls. When either runs out the thread keeps its lower bound and `MoreReplies`. Off by default. |
| Query `Unlinked` | Keeps threads no active channel link bound to that thread (by `root_id`) follows. A link to the whole channel does not hide a thread. |
| `RootID`, `Subject` | The thread's id for `linkChannel`, and the subject the poster typed, empty when none. |
| `Text` | The first `extension.ChatThreadTextCharacters` characters of the first message. |
| `Replies`, `MoreReplies`, `UpdatedAt` | The reply count and the latest post, edit or deletion. When `MoreReplies` is set, the Teams page held only some replies: both are lower bounds, and `Since` cannot drop the thread. |

A thread whose first message was deleted is left out. Paging, the tick refusal and the export entry are the rules below, and the caller needs the read grant on `activity`, the grant to file chat history, since the door shows the text of a chat. The call's own read pays for its first Teams page, each further page spends one more, and a call reads at most ten. A page may hold fewer than `Limit` threads and still carry a `NextCursor`, because one call reads a bounded number of Teams pages. Teams orders threads by their latest reply, so a reply that lands between two calls can move a thread across the cursor: page again from the start to catch one that was missed.

## What the core does with a read

```mermaid
flowchart TD
    A[Core read] --> B{Job tick or bus delivery?}
    B -- yes --> X[ErrForbidden]
    B -- no --> C{Unit over its reads this minute?}
    C -- yes --> Y[ErrRateLimited]
    C -- no --> D{Caller holds read on the object?}
    D -- no --> X
    D -- yes --> E[Read in your transaction under the caller's row scope]
    E --> F{List?}
    F -- yes --> G[Queue one export entry, return the page]
    F -- no --> H[Return the record]
```

| Rule | What you see |
|---|---|
| No caller, no read | A job tick or a bus delivery has nobody to check against, so every verb answers `ErrForbidden`. A tick reads through `Extension.SystemReads` instead. |
| The caller's rights | The same object grant, row scope and field masks as the product's own list. A caller without the grant gets `ErrForbidden`. |
| A record the caller cannot see | `Get` answers `ErrNotFound`, the same as a missing id. A `List` leaves it out. Deals and companies are shared across the workspace by the product's own rule, so what stays hidden is what the product hides: a company a colleague's mailbox captured and nobody has promoted, and the signals and activities the product's own scope hides from that caller. |
| One page at a time | `Limit` is 50 when you leave it at zero, and is cut to `extension.MaxReadPage`, which is 100. A negative `Limit` answers `ErrInvalid`. Continue with `NextCursor`. |
| A rate per unit | A unit may make 600 core reads a minute across all its calls. The next one answers `ErrRateLimited`, and the same call works in the next minute. |
| Your transaction | A read runs on the transaction you hold, including the custom-field list. It never takes a second connection. |

## A list is audited as an export

Each `List` writes one `export` entry to the system log. It names the unit, the table, the number of rows returned and the names of the filters used. It never records filter values, because a search term can be personal data. The acting user is the caller. A `Get` writes nothing.

The core writes the entry after your transaction ends, in a transaction of its own. If your transaction rolls back, the entry stays, because you have already read the records. If the core cannot write it, the call answers that error.

## Check your own reads

The integration tests in `backend/internal/compose/extcoreread_integration_test.go` run each verb on a pool with one connection, so a read that reaches for a second connection hangs and fails. The unit tests in `backend/internal/compose/extcoreread_test.go` cover the tick refusal, the rate cap and the page cap. Run one with `make test-it DIR=backend/internal/compose RUN=<Test>`.
