<!-- prose:plain -->
<!-- describes: backend/pkg/extension/homecomponent.go backend/internal/compose/homecomponents.go backend/internal/compose/homecontent.go backend/internal/compose/homegrid.go backend/internal/compose/homelayout.go backend/internal/compose/homepanels.go backend/internal/compose/owedday.go -->
# How Home panels get their content

A panel can point to a task in the reader's Worklist. Closing the task changes
the next read even when the panel stays hidden. The current screen still uses
its own order. The services below are for testing before the new screen ships.

## What a reader can save

The [panel service](../../backend/internal/compose/homelayout.go) starts
with the sections the reader may read. It offers a choice when several roles
apply. Each save names the version the reader opened. A second device with
an old version must read again before it can save.

Saving an empty list keeps it empty. Returning to the default changes the
version. Neither operation changes mail processing. When a provider goes
away, its space stays in the saved list. The reader gets only the space until
the provider returns and the reader can use it again. Keep the table when
rolling back to an older binary or the reader will lose those choices.

## Where the facts come from

The lead panel reads the same cards and scores as the lead list. A lead
without a buyer message has no reply deadline. The deal panel reads the
whole list so a refresh keeps the rank, mail coverage and colleague activity.
A task supplies instructions only when the link points to that task.

A quote names the deal, offer and version. The panel gets the price from
that offer and keeps its status. A draft can show a price without claiming
the buyer has seen it. Missing proof leaves the task in place. A price on
the deal cannot fill in for a missing price on the offer.

The briefing reads the Worklist with its saved scores and snoozes. A failed
booking check leaves other tasks in the queue and marks the source as missing.
The morning email limits how many deals it shows after it selects eligible
deals. Completed work stays in its own history.

## What an extension can add

A unit can list [Home components](../../backend/pkg/extension/homecomponent.go)
without drawing a screen. A content provider receives the reader after the host
checks access. The provider filters its own rows for that reader.

The [directory](../../backend/internal/compose/homecomponents.go) joins a component
to a job or subscription that the same unit already runs. Each input names a
producer and matches the scope, version and unit of its output. An optional
input must say what to leave out. A chain of inputs cannot lead back to itself.

A handler reports counts through the runtime. The host checks each result
against the declared output and records counts only when the work finishes
without error. A job carries its attempt number. A delivery carries the event
identifier so the operator can trace repeated deliveries.
