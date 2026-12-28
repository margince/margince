<!-- prose:plain -->
<!-- describes: frontend/src/features/analytics frontend/src/features/settings/lossreasons.tsx backend/internal/modules/deals/lossreasonmapping.go backend/internal/modules/reporting backend/internal/modules/forecasting backend/internal/compose/analyticsquery backend/internal/compose/weekly backend/internal/compose/reportingstagecohort.go backend/internal/compose/reportingleadcohort.go -->
# Performance and saved sales reports

## Where do I start my sales review?

Open **Analytics → Performance** for sales won, pipeline stages, sales by salesperson and time in stage. The **SDR outcomes** tab shows meetings confirmed as held and accepted opportunities. Choose your record scope and time span. Stage charts need a single pipeline. A rep's own scope shows their own results; you need wider access to compare owners.

Sales won follows the close time span you picked and the deal owner of today. If a deal gets a new owner, its live sales and target results move to the new owner. Saved snapshots keep the owner and results from that time. Open pipeline and stage age show the pipeline as it is now, with the time window for expected closes printed next to the chart.

Above the figures, a few sentences sum up the position. They say what was won against the target, where the quarter should end, and what is still open. They are written from the figures below them, and a figure that was not measured is left out.

The row of figures at the top shows sales won, the closed win rate, qualified pipeline created and open pipeline. Open pipeline also gives the number of open deals and the date it was read. With the time span set to this quarter, it also shows **Forecast landing**. That is where the deal forecast expects this fiscal quarter to end, and it needs forecast access. Click a figure to open the records behind it. Click **Forecast landing** to open the **Forecast** section, where each part links to its deals.

The line under **Forecast landing** names what it counts, such as **Won + weighted open deals**. A report saved before this line existed says **Basis not recorded**.

A salesperson's target is for the month or the fiscal quarter that holds the end of the time span you picked. If the cutoff of today comes first, it is the month or quarter that holds that cutoff. It is compared with the real result for that month or quarter. Changing the time span does not turn today's pipeline into history.

The monthly targets of a seller can come from a published plan on **Sales goals**. Those months change only there; see [Progress and sales goals](progress-and-sales-goals.md).

With no target typed for a month or quarter, sales won are held against the published goals. A quarter adds up its three months, and a team adds up its members. When a month has no published goal for one of them, the figure gets no goal. Analytics calls a figure for sales won a goal, and a figure for anything else a target.

“This week”, “This month” and “This quarter” follow the calendar of your Margince and start again when that time span starts.

A week starts on Monday at 00:00. At that exact moment the week holds nothing yet, and Analytics says so instead of showing zeros. With “This week”, a monthly target still counts the whole month up to the cutoff.

The dates next to the numbers name the time span measured. A custom time span can be up to 12 months long. If the end date is today or later, real results stop at the reporting cutoff of today, shown above the charts. Future sales are not counted. A time span that is all in the future is refused; choose a start date before the cutoff.

Targets use the month or fiscal quarter that holds the real cutoff, even when the custom end date you asked for is later. A saved edition keeps its own cutoff.

Every chart can also be read as numbers. The round **i** button beside a chart's title opens its reporting details. Select a mark, with a click or the keys, to open the records behind it; press `Esc` to close the side panel. A record you may not see stays hidden. Stage age records stay inside the reporting scope you picked.

## How do I read one product's sales?

Open **Analytics → Reports** and pick the product under **Product sales**. Sales review opens for that product alone, with a **Product sales** chip above the figures. Nothing is set up and nothing is written. A product report is the company report read for one product.

On Sales review or Performance, open **Filters** and pick a **Product**, a **Country · company address**, an **Industry** and a **Value basis**. Each choice shows as a chip. The **×** on a chip removes that one filter. Every figure, chart, record list and export follows the same chips.

Checks about deals follow the selected filters too.
Forecast figures and checks about other records cover the whole selected group.
The Forecast page says so while these filters are set.

A deal counts for a product when the accepted offer has a line for it, or when someone set the deal's products by hand. **Sales won** for a product is the value of that product's lines on the accepted offers of the deals won in the period. It is converted the way the deal's own amount is. A won deal with no priced link to the product stays in the count and adds nothing to the value. Open pipeline for a product is the whole open deal, because an open deal has no accepted offer to split.

**Country · company address** reads the checked address of the deal's company. **Industry** reads the company's industry. A lead with no company keeps the industry a rep typed.

**Commercial mix** splits the value of the deals won in the period by what each product is. The kinds are **Software**, **Implementation** and **Other**, set on the product under **Settings → Products and offers**. The part of a deal that no product line carries is **Unallocated**. A product with no kind shows as **Unclassified product**.

The split keeps the kind a product had when the deal was priced. A later change on the rate card does not rewrite a closed deal. **Value basis** narrows sales won to one kind. Open value has no such split and says so.

A figure that cannot follow a product, an address or an industry, such as meetings held, says so instead of answering for everything. With any of these filters chosen, no target is compared. A target is set for a whole scope.

## How far is this quarter from its goal?

With the time span set to this quarter, **This quarter against its goal** sits under the row of figures. It holds the forecast landing against the goal for sales won of the same scope and quarter:

- **Gap to goal** is the goal minus the forecast landing. A manager's call is the whole quarter, so it is not added to what is already won.
- **Left to win** is the goal minus sales won so far, and never below zero.
- **Coverage, deals closing this quarter** is the open value eligible to close this quarter, over what is left to win. It is not all open pipeline, which also holds deals expected later.

When nothing is left to win, the panel says **Goal reached** and shows no coverage. When it cannot compare, it says why:

- No sales goal is published and no sales won target is set for this scope, pipeline and quarter. A missing goal is not a goal of zero.
- A deal amount has no exchange rate, so the totals would be too low.
- You cannot see every deal in the scope, or the amount of one.
- **Show individual performance** is off, and one colleague besides you makes up the figures.
- The manager's call is below the sales already won.
- The time span is not this quarter, or the scope is several teams at once.
- One pipeline is picked, and the target covers all pipelines, or the landing is a manager's call.
- The target was set in a currency that is no longer the base currency.

When another time span, pipeline or team would compare, a button under the notice switches the page to it.

This comparison is not **Deal value needed** on the **Forecast** page. That figure holds the pipeline against a call or past quarters, never against a target.

## What does each graph mean?

- **Sales won:** won value added up over time, and the time span before it when the two can be compared. It also shows a target for the full time span. The target is for the whole time span; it does not ask for the same amount each day.
- **Pipeline stages:** open value of today for each stage in order, all measured the same way, with the number of priced deals in each stage.
- **Sales won by team member:** real result and goal for the same target time span. A missing target and a zero
  target are two different states; a missing target does not mean low results.
  The chart says whom it credits and how much of the target time span has passed.
- **Stage age:** the middle age and the age that 75% of open deals stay under, for open deals of today. Small groups
  are held back. These numbers describe the whole group; they do not warn you that one deal has stopped moving.
- **SDR outcomes:** meetings held and accepted opportunities for each week, counted
  apart. A held meeting keeps the host that was recorded when it was held, and the day it was held on. A meeting entered with only a date stays on that date when it is moved later. An older meeting with no such record, or only part of one, is given to its host of today.

  Some older meetings were saved before Margince kept whether a start had a time. One of those that starts at 12:00 UTC may count on the day next to it. The details for the number say when either happens. An accepted opportunity stays with
  the SDR who created it after the deal gets a new owner. These two lines do not
  show a rate of turning one into the other.
- **Leads:** new leads by origin and lead status changes by the new status. Leads qualified into a deal show out of all that came in. First response time is the middle wait from a lead's first message to your first reply, nights and days off included. Lead figures take no pipeline.
- **Partners:** pipeline created and sales won on deals that name a partner. Each is split by partner and by whether the partner sourced or influenced the deal. Commission earned is split by partner, and active partners are counted as things stand. A partner company you cannot open shows as "Partner you cannot see".
- **Sales and SDR summaries:** totals for the time span above their charts. Target progress
  shows only for given targets; an SDR without a target sees totals without a
  target column. Exact amounts, time zones and who gets credit stay in the
  reporting details.
- **Forecast:** **Forecast by probability** groups open deals by their win probability, from **90% or more** down to **0%**, beside won value. **Likely** and **Weighted** are its main amounts.
  The manager's forecast is a mark of its own. Movement uses stored captures with their
  real dates; a new view needs two captures before it can show movement.

Open **Definitions** to see how each number is worked out, the rules for credit, the required fields and what the numbers cover. A value that is not there, only in part, or held back is not a measured zero. Qualified pipeline needs an admin to set up the qualifying stages first; they count only from then on.

## Why were deals lost?

Ask a question about won and lost deals, and group it by **Loss reason from the list**. Group by **How the loss reason was set** to see where each answer came from:

- **Picked at close**: the reason was picked when the deal was closed.
- **Mapped from a note**: an administrator matched the deal's older note to a reason.
- **Note not mapped**: the deal has only a note, and nobody has matched it yet.

A reason given on too few deals is hidden, together with enough other groups that it cannot be worked out from the rest. The answer then says how many deals a group needs, for example "A group shows from 5 records". When the report covers only your own deals, nothing is hidden, because you can open each of them. A colleague's or a team's deals keep the rule.

Deals lost before the list existed have only a note. Under **Settings → Deals → Loss reasons**, **Older loss notes** lists each note once, with how many deals carry it. An administrator picks the reason each note counts as and presses **Apply to deals**. Margince updates those deals in the background, for the decisions on the page. Each note stays as it was written, and a reason picked at close is never replaced. A decided note stays on the list, so you can change its reason and apply it again.

## Where do deals and leads stop moving?

Open **Analytics → Stage conversion** and choose one pipeline. Each row is a stage. It counts the deals that entered that stage in your time span, each deal once. It says what each did next: a later stage, won, lost, back to an earlier stage, or another pipeline. A deal that left a stage back to it again shows under **Back in this stage**. A deal that came back from a won or lost close shows under **Reopened after a close**.

**Still open** deals have not left the stage yet. They never count as lost, and the rate leaves them out. **Moved on** is the share of deals that went to a later stage or were won, out of those that left the stage. A stage shows no rate until 5 deals have left it.

Whether a move went forward or back is read from the stage order on the day of the move. If an admin puts the stages in a new order later, old moves keep the way they went. Moves saved before Margince kept the stage order show as **Next move imported, synced or unknown**, and the rate leaves them out too.

Moves that an import brought in are left out, and so are moves that an extension synced in from another CRM. Such a move shows what happened in the other system, not how your team sells. So an imported or synced move never starts an entry. A deal whose next move was imported or synced shows as **Next move imported, synced or unknown**. Margince did not always keep whether an import brought a move in. Moves saved before then still count, and the figure is marked as partial, because some of them may be imports.

Each deal counts for the team member who owned it when it entered the stage, also after it gets a new owner. The days next to an outcome are the middle time a deal spent in the stage before it. The days next to **Still open** are the middle time in the stage so far.

On **Analytics → Leads**, **What became of new leads** does the same for the leads that came in during your time span. It counts how many had a handoff accepted, were qualified or disqualified, or are still open. Each lead counts for the team member who owned it when it came in. Leads that came in before Margince kept that owner count for the whole workspace, but for no team member or team.

## How do I create a custom report?
To create a custom report in Margince, open **Reports** and choose **New custom report**. Set the **Reporting selection** and the **Charts and order**, check it with **Preview report**, then choose **Save report**. **Customize report**, under ⋯ beside **Save report** on a sales review, opens the same window with what you are reading.
Also called: build a report, report builder, new report, make my own report.

## How do I save or share a report?

To build a report of your own, open **Reports** and choose **New custom report**. **Customize report** on a sales review opens the same window with what you are reading. The window holds the report name and the question it answers. Below come **Reporting selection**, **Charts and order** with **Include the assessment**, and a **Custom question** over the open deals. **Preview report** shows the report before it is saved. There, **Customize report** returns to the window and **Save report** keeps the report under **Reports**.

The **Assessment** card writes the report's figures up in a few sentences. It names only figures the report measured.

Choose **Save report**, name it and choose **Visible to**. A **Purpose** tells readers what the report is for and shows under its name. Use **Customize report** to change numbers and graphs. Under **Charts and order**, put graphs into titled sections, each graph taking a whole row or half of one. Drag a graph by its handle to change its place, or press Tab to reach the handle and use the arrow keys. **Preview** shows a graph with this report's figures before you add it.

**Add question** places a saved custom report with no filters, answered for each reader. Pick one of yours from the list, or paste the link to anyone's. An edition keeps the answer its sender was given, if a retention rule for editions exists. A reader of the edition sees only the rows whose records they may open.

The saved report keeps its graphs and their layout, scope, pipeline and time span rules. Open it from **Reports** to see its values of today. Copy a report to keep a setup of its own; editing creates a new version.

To change a shared report without readers seeing it half done, choose **Save as draft** in **Edit report**. Readers keep the published report. Use **Preview draft** to see it, then **Publish draft** or **Discard draft**. While a draft is open, edits go into it. An admin can choose **Preview as** to read the report as a role would, limited to what the admin may read.

A new report that an agent prepares for you is private, and nothing on it is published yet. It opens on its draft, and it can't be scheduled or saved as a snapshot until you choose **Publish draft**.

Under **History and schedules**, **Versions** lists who saved each version and when. **Restore version** publishes an earlier version again as the newest one. Snapshots and schedules keep the version they were made from. Only someone who may edit the report sees drafts and versions.

To read a report, a user needs access to the report and access to the numbers under it. A shared report does not give access to records.

A forecast link can share a live view or a stored capture. The user who gets it still signs in and is checked against the permissions of today.

## How do I read the sales review?

**Sales review** opens with sales won, the forecast, its modeled range and pipeline due this quarter. The forecast names its basis. A manager call keeps its date, and the target comparison uses the same scope and period.

**Quarter outlook** explains the measured figures in connected paragraphs. **View supporting records** opens the evidence, and **Refresh assessment** asks again. A suggested decision can fill in the deal and owner when you choose **Record decision**.

Amounts in Analytics use grouped whole currency units. The ≈ mark means the value was rounded. An amount below one unit keeps its sign and shows <1. Exports keep the exact amount.

The figures and actions remain available without AI text. Actions for quarter deals without amounts or exchange rates open those deals. **My prospecting** puts work and booked meetings before the text. **Team prospecting** puts team results and work before the text. See [Analytics](analytics.md) for qualification credit and the team readings.

## How do I set up a sales initiative or campaign?
To set up a sales initiative, which tracks a campaign or a group of deals, open **Reports** and choose **New sales initiative** under **Sales initiatives**. Fill in the **Goal**: **Initiative name**, **Primary objective**, **Target**, **Owner** and **Deadline**; an empty **Target** means **Tracking only**. Then **Choose included records**, by conditions or with **Pick deals** and **Pick leads**, and choose **Launch sales initiative**. Pick it under **Sales initiative** in **Filters** to narrow Analytics to its records.
Also called: campaign, sales push, sales effort, target account program, track a group of deals.

## When does a sales initiative count a deal as sourced?

A deal counts as **Sourced by the initiative** when the lead it came from was in the initiative when the lead was promoted. A lead you pick after its promotion belongs to the initiative, but its deal shows as **Added after launch** or **Created after launch**.

Margince records when each lead and deal joins and leaves a live initiative. A pick, or a record you take out, is recorded when you save it. A record that starts or stops matching a rule is recorded when Margince sees it, within 15 minutes. A lead is also checked at the moment it is promoted, so a lead that matched a rule only minutes before its promotion still counts. Nothing is recorded for a draft: the record starts when the initiative goes live.

An initiative that was already live before this record started is dated once by a background task, and those dates are estimates. A pick counts from when it was last saved. A rule match counts from the last of three days: the day the initiative went live, its last rule change, and the record's first day.

## Can I describe a report or an initiative in words?

Yes. In the custom report window, write under **What would you like to understand?** and choose **Suggest filters and charts**. In a new initiative, write under **Describe the initiative** and choose **Suggest the goal**. Margince reads your words against what you may choose: a product, an industry, a company address, a date range, the figures and the graphs.

The proposal shows the words each value came from. It lists the questions your words leave open, and the parts it could not use. **Use proposal** puts the proposed values into the fields, over what you had chosen; a name you typed stays. Nothing is saved until you save. Without an AI model, the button says so and you choose by hand.

## How do I record a decision from a review?

Under **Decisions from the last review** on the sales review, choose **Record decision**. Name the decision, the deal, the owner and the review date, and say what result you expect. Confirming writes a task on the deal for that owner. Recording the same open decision on the same deal again returns that task. **Review decisions** under **More** shows the same list.

When the work is done, choose **Record outcome** and say what was completed. The task closes with that note. The deal does not change: completed work is not a sale.

## How do I keep a weekly or monthly edition?

Open a saved report and choose **Save snapshot**, or set up a weekly or monthly schedule with a time zone, day and time. **Activate schedule** starts it; **Save paused** keeps it stopped. A scheduled snapshot covers the last full time span and shows in the report; it is not sent by email.

To schedule a report, it needs a retention rule for editions and a fixed scope you may see. Ask an admin if either is missing. The schedule keeps the version of the report you picked. Editing the live report does not change that schedule behind your back. When their settings differ, choose **Use current report settings** to update the schedule.

Open **History and schedules** for past runs. It tells apart runs that are waiting, running, complete, partial, failed, skipped and suspended. Use the reason shown to fix a failed run and try it again. A schedule stops when its owner loses the access it needs. Fix the access, then start the schedule again. A paused schedule stays paused until someone starts it again.

**Archive report** under **Report actions** pauses the report's schedules and takes it off the list. Its saved snapshots stay: choose **Archived** on **Analytics → Reports** to find it again. An archived report says when it was archived, and it takes no new snapshots or schedules.

Select an edition in the history to see the values, targets, graphs and records it held at that time. Later edits to the records do not work it out again. Privacy erasure and retention can remove records or end the edition; those states stay in view. Compare two complete editions that come one after the other to see their values side by side. When the two cannot be compared, no difference is shown. That happens when definitions changed, the group counted changed, records were held back or a time span is not complete.

## How do I set targets or export figures?

Open **Targets** and choose a figure that takes a target. Sales won, qualified pipeline created, meetings held, accepted opportunities and leads qualified take one. So do partner pipeline, introductions made and meetings booked for colleagues. Select the owner or team, and month or fiscal quarter. A sales or partner pipeline figure can also be held to one pipeline. Every other figure counts every pipeline.

Two of these figures count work done for colleagues:

- **Introductions made**: the introductions a colleague made between another colleague and a contact. An asked introduction counts on the day it was completed. One recorded afterwards counts on the day it was recorded, not on the date it names. Permission to mention a name does not count.
- **Meetings booked for colleagues**: the meetings a colleague booked, or had an agent book, for another colleague to host. They count for the colleague who booked them, on the day of booking. A meeting you host yourself does not count. Neither does a meeting entered after it took place, an imported one, or one from a transcript, a calendar sync or a public booking page. A booking canceled later still counts.

An introduction someone asked for is visible only to the two colleagues in it. For anyone else it is left out of these figures.

Choose a year and a first month; only months that can start a fiscal quarter are offered. Each new version needs a reason. Filter the list by active or retired status and by first month. The team target stays apart from the targets of each member; the difference shows as **Unallocated** or **Overallocated**. A member with no target of their own counts with their published sales goals.

Published sales goals show in the list as one row per team member. **Open sales goals** opens the plan, which is the only place its months change.

A team lead, management or an admin sets targets. Every other seat with access to **Targets** sees its own targets, the targets of its teams and the company targets. It sees no button to add one. When none is set yet, the list says who sets them. Your own progress shows under **Analytics** → **My outcomes**.

Use **Export CSV**, under ⋯ beside **Save report**, for the report's numbers of today. Export a fixed edition for the numbers and question answers it stored. The `label` column names each figure as the screen does, in your language. The `metric` column keeps a fixed id that stays the same in every language. Amounts are in whole currency units with the currency beside them, such as `17100.55` and `EUR`. The file is named for the scope, period and day, such as `reporting-team-this-quarter-2026-11-18.csv`.

An edition with the **Assessment** card has one row for it, with `assessment` in the `metric` column and `not_exported` as its coverage. The file holds the figures the summary is written from, and the summary itself is on the page.

An export follows the same permissions and the same limits as the screen. For a report you build yourself, open **Reports** → **New custom report** or ask your connected AI to report through Margince.

Any user who reads a report can see the definitions of its numbers. Admins open **Reporting setup** on its own to set up qualifying stages and the daily history of the pipeline.

## Why can Weekly figures differ?

Weekly sales and totals of held customer meetings use the same numbers as Analytics. The lead funnel counts recorded status changes for the rep’s leads in the week. It counts a different group, on a different date, from meetings held in the week. Older status changes with parts missing are left out of that funnel.

Saved reports keep the number definitions they were made with, and Weekly compares numbers only when their definitions match.
