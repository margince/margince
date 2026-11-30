<!-- prose:plain -->
# React to company and deal lifecycle events

Two events tell an extension that two records were merged: `company.merged` and `deal.merged`. This page is for an extension author who keeps a copy of a core id. Such an extension must point it at the record that stays. Core has no company erase or deal erase, so it declares and sends no erase event. Both merge events are sent when a merge commits.

## The events

| Event | When | What it carries |
|---|---|---|
| `company.merged` | Two companies become one. | `merged_from_id`, the company that was removed, and `merged_into_id`, the company that stays. |
| `deal.merged` | Two deals become one. | `merged_from_id`, the deal that was removed, and `merged_into_id`, the deal that stays. |

The full payload tables are in [webhook-events.md](../reference/webhook-events.md).

## What an event never carries

An event holds ids only. A merge event has no name, no price and no other field of the record. Read the kept record by `merged_into_id` if you need its data.

The shape a read of an erased id will answer is declared as `Tombstone` in `backend/pkg/extension/coreread.go`. It has two fields, `id` and `kind`, and no others. No read returns it yet, because core has no erase operation. Until then, a read of an erased id answers `ErrNotFound`, as a missing id does.

## When the event is sent

A store writes the event in the same transaction as the change, through the outbox. The bus sends it only after that transaction commits. A change that rolls back sends nothing.

```mermaid
flowchart LR
    A[Core merges] --> B[One transaction: record, audit entry, outbox row]
    B -->|commit| C[Relay sends the event]
    C --> D[Your handler]
    B -->|rollback| E[No event]
```

## Won, lost and relink

These need no new event. A won or lost deal is already a `deal.stage_changed`. Moving an activity to another record is already an `activity.updated`.

## Check your handler

The bus can send an event twice, so key your handler on the delivery's `EventID`. To see the payload shapes, run `cd backend && go test ./internal/modules/deals -run TestMergeEventCarriesReferencesOnly`.
