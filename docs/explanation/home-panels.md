<!-- prose:plain -->
<!-- describes: backend/pkg/extension/homecomponent.go backend/internal/compose/homecomponents.go backend/internal/compose/homecontent.go backend/internal/compose/homegrid.go backend/internal/compose/homelayout.go backend/internal/compose/homepanels.go backend/internal/compose/owedday.go backend/internal/compose/sellerday/comparison.go backend/internal/compose/sellerday/comparisonexport.go backend/internal/compose/sellerday/comparisonprogress.go backend/internal/compose/sellerday/comparisonwidgets.go -->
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

The caller supplies the deal, offer and version for a quote.
`QuoteRequested` tells a caller whether the panel tried to look up the offer.
`Unconfirmed` means the panel tried and could not check it.

The panel gets the price from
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

The directory checks the declarations for tasks, reviews, settings and cache
life. The host does not call the task and review hooks, store custom settings
or cache a result for the provider.

A handler reports counts through the runtime. The host checks each result
against the declared output. A failed attempt keeps the counts it reported
before it stopped. The report separates these counts from completed work.
A retry counts once even when it reports several outcomes. A delivery carries the event
identifier so the operator can trace repeated deliveries.

## Why the comparison stays apart from Home

The [comparison](../../backend/internal/compose/sellerday/comparison.go) of two
answers starts off. [Compare two answers for Home](../how-to/compare-two-home-answers.md)
has the steps. The test for
[one deal](../../backend/internal/compose/integration/jobfanout/homecomparison_integration_test.go)
runs both model calls with fixed answers.

The two calls use separate routers and a single job. The second router has no
tools, so it cannot open more records. It checks the subjects and its rate
before it sends the evidence. It refuses a tier the profile gives to another
model, because its rate would then price the wrong model.

The host prepares each line before calling the model. It saves the result under
a panel name for this run alone and reads the saved line back before scoring it.
A failed line cannot replace the answer on Home. A line cites the same documents
the model reads, so a long document history does not stop the run.

The reviewer sees both answers in a random order. Both sides show the same
fields, because a missing field would tell the reviewer which model wrote it.
The reviewer records the expected action for each fact before opening either
answer.

Each plan takes its full share of the spending limit once, so a second worker
cannot spend it again. The plan file has no customer text. A second file keeps
the last saved totals and scores, so a crash does not lose them. It has no
customer text and no notes from the reviewer. It cannot start the run again or
prove that the new Home is ready. A failed save stops the run, because later
costs would have no record.

The running process holds the examples and the pairs. An export writes them to a
case file in the private directory, with both answers named. That file is for a
local run on made-up records, so it keeps record text, and it leaves out the
notes of the reviewer. The test database keeps the panel versions.

The current Home can update its earlier answer, while the second model always
answers all the facts from nothing. So the report repeats its counts and
costs for the cases where the current Home had no earlier answer. Only those
cases put the two sides on the same work.
