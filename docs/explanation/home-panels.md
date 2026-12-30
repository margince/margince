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

## How to compare two answers

Use a separate database with made-up records. Only the old Home can
change business records. A reader must have the same access for both answers. Before
the run, record the readers, roles, facts, spending limit, first and last
times, number of cases needed for each role and reasons to stop. Give
each reader a separate share of the spending limit. Do not turn on a paid
model without agreement on all of these.

The [comparison](../../backend/internal/compose/sellerday/comparison.go)
starts off. The test for
[one deal](../../backend/internal/compose/integration/jobfanout/homecomparison_integration_test.go)
runs both model calls with fixed answers. It uses separate routers and a
single job. The second router has no tools. It checks the subjects and its
rate before it sends the evidence.

The host prepares each line before
calling the model. It saves the result under a panel name for this run alone
and reads the saved line back before scoring it. A failed line cannot
replace the answer on Home.

Choose a reviewer who can read the sources and is separate from the reader.
The reviewer records the expected action for each fact before opening either
answer. An answer that leaves out a required fact counts as a miss.

Readers who can open the team board count as managers. Both groups
need the agreed number of cases before the owner can decide.

Keep one private directory for the run. Each plan takes its full share
once. A second worker cannot open the same plan. Stop the run on a missing
price, a loss of privacy, an action taken twice or a serious error. Keep
the directory if a worker stops. Starting again needs a new plan.

The plan file has no customer text. Keep the directory private (mode `0700`).
After each call and each score, read `*.progress.json` for the last saved
totals and scores. Each pair of scores lists current Home first. Only the
running process holds the examples and notes from the reviewer.

The test database keeps the panel versions. Run and case IDs can link to
call logs. The time for each candidate includes the first save before the
call. A failed save stops the comparison. Read the report for each reader
before exit to keep scores still in memory. Do not send the same score twice.

After a crash the last file can miss calls. Check the cost against the
records from the provider before asking for a new budget. A saved file
cannot start the run again or prove that the new Home is ready.

Keep the facts fixed while the reviewer checks each example. If the facts
change, the reader may lose access. Write down the right action and evidence
for each line before opening either answer. Check the action, who should
get it, the date and the evidence. Keep later changes to that first answer
separate. Count missed actions and made-up actions even when the rest of
the answer is right.

Report the number of cases left out and the number without a result before
giving a score. Compare the time to read and save the first answer with the
extra time the second one takes. They cover different work. Neither tells
us how fast the screen opens. Count the calls and cost of both, including
retries. Keep the current Home until the owner accepts the results.
