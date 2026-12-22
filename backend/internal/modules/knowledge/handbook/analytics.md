<!-- prose:plain -->
<!-- describes: frontend/src/features/analytics backend/internal/modules/reporting backend/internal/modules/forecasting backend/internal/modules/assurance backend/internal/modules/deals/revenuefigures.go backend/internal/modules/deals/revenuespread.go backend/internal/compose/revenueseam.go backend/internal/compose/accountcoverage.go backend/internal/compose/individualperformance.go backend/internal/compose/individualperformancefloor.go -->
# Analytics and forecasting

**Analytics** in Margince is the reporting screen. It shows forecast, pipeline reports, sales performance, time in stage, your own outcomes, delivery and data coverage. It is in the sidebar under **Insights**. It answers two different kinds of question and keeps them apart: what the records say, and what somebody expects will happen.

## Common reporting tasks

### Where can I see my forecast?
1. Click **Analytics**, then **Forecast** under **Analytics sections**.
2. Choose the **Period**: **Quarter**, **Month** or **Week**.
3. Read the **Period forecast** and what it is made of: **Already won**, **Likely** and **Weighted**. The forecast gap sets the manager’s total against won sales plus Likely deals. Review **Checks before the call**; source details are under **Data and evidence checked**.

If Margince cannot confirm that a check still matches the records, it says so. Wait for an update or choose **Check again**. A manager records a call with **Update forecast**. Also called: sales forecast, projected revenue, quarter forecast, landing.

With **Show individual performance** off, the whole-company forecast is hidden if any part would show one colleague’s figures. This applies to admins too, even when several colleagues make up the total. Hiding only that part would let someone work it out from the total and the other parts. You can still read your own forecast.

### How do I see my team's pipeline?
To see your team's pipeline in Margince, open **Analytics** and pick the team in the **Record scope** picker above the numbers.
Every seat is offered **Whole company**, every live team and its own records; a seat whose scope is its teams also gets **My teams** first.
Totals are the same for everyone. You can read a team's totals without being in it, but only the owners you may measure show by name. A rep opens on their own records.

### How do I see my pipeline report?
1. Click **Analytics**, then the **Pipeline** tab.
2. Read the totals at the top. Then read **Open deals by stage**, **Open pipeline by close month**, **Forecast by probability** and **Open deals per company**.
3. Press **Explain this number** on any card to see the deals behind it.
The **Deals** board itself also shows each stage's total and weighted total at the top of its column. Also called: pipeline report, sales pipeline, deals by stage, funnel report.

### What analytics sections are there?
The Analytics tabs are **Overview**, **Performance**, **SDR outcomes**, **Leads**, **Partners**, **Stage conversion**, **Forecast**, **Pipeline**, **Company coverage**, **My outcomes** and **Delivery**. Beside the page name, **Reports** opens the saved reports and the **Setup** menu holds **Targets**, **Metric definitions** and **Data coverage**. Access decides which tabs and menu entries you get. When the row is too narrow, the last tabs move into a **More** menu at its end. The tab you have open stays on the row. The date range and pipeline you choose stay set when you change tabs.

The **Forecast** section is where this period will land. The **Pipeline** section holds the pipeline reports. When you can see no deal yet, Performance, Pipeline and Forecast say **No deals to report on yet** and offer **Open Deals**. The **Performance** section shows outcome totals, target progress when targets are set, trends and pipeline charts. It also shows a **Needs your attention** list when forecast checks, unpriced deals or unread data sources need you.

The list names up to five open forecast checks for the records you picked. Each shows the deal, what the check found, the owner and the money in question. High checks come first, then the largest amounts. **Review** opens the forecast review. When there are more checks, one line counts them all.

On **Sales review**, the selected filters also narrow checks about deals. Forecast figures and checks about other records cover the whole selected group. The Forecast page states this when those filters are set.

A check is **Out of date** when a record it read changed after it ran. It reads deals with their offers, contracts and activities, buying signals with their company, stages and forecast calls. The verdict and findings stay as the check left them, with the mark beside them, and the verdict loses its colour. **Check again** reads the changes now, and the next nightly check reads them too. A check that could not read every source, the mailbox included, clears no mark. Until a check reads every source, the review says it cannot tell whether anything changed.

A change to one deal also starts a check of that deal alone. When it lands, it clears that deal's mark, and the screen does not wait for it. A manager forecast is checked against the pipeline it was recorded over. **Forecast call needs review** names the call and the deals that moved.

A deal moved if its amount changed or it entered or left the period. Age alone never flags a call. If the team, base currency or financial year changed since, the finding says the call cannot be compared. A call recorded before Margince kept what it was made against says that what moved since cannot be said.

The **Reports** section lists saved reports, and **New custom report** opens the report builder. Below them, **Prepared reports** offers ready reports to **Preview**, **Save a copy** of, or **Open** where they already live. **Product sales** and **Sales initiatives** sit beside them.

A seat that cannot read saved reports gets a **Custom reports** button there instead. A custom report on deals can also group and filter by a deal or company field. An admin turns such a field on under **In reports** in Settings → **Records and fields**. **Your saved questions**, under a new custom report, lists the custom reports you saved, newest first, each named by what it asks.

A company field shows as its name with "(company)", and groups each deal by its company's value. A deal whose company you cannot open is left out of that grouping. Under **Group by**, the report says how many of the deals you can read have a value in each such field. A grouping by a field few deals hold puts most deals in the empty group. If an admin turns the field off or retires it, a saved report that uses it says so instead of showing numbers. Ask again without the field, or ask an admin to turn it back on.

A custom answer keeps the base currency and rate reference date used when it ran. Changing the page's currency keeps the currency on that answer. When a field hidden by your role leaves records you can read out of the answer, the answer says how many.

A deal's own amount is in that deal's currency, and amounts in two currencies cannot be added. So a custom report that totals, averages, or takes the smallest, largest or middle deal amount must group by currency or filter to one currency. For one total across currencies, measure the amount in the base currency, which converts each deal at its own rate. A deal whose currency has no rate is left out of that total. A count of the base amount says how many deals it covers. A saved report that adds amounts across currencies says so when you open it, instead of showing a number.

The **My outcomes** section shows your own targets, open deals and meetings, for a rep only. The **Data coverage** section shows which sources the nightly check could read, for a seat allowed to see it. The **Delivery** section holds the project reports. Also called: reports, dashboards.

### How do I share a report view?
To share a forecast view in Margince, open **Analytics** → **Forecast** and press **Share view**. Choose **Live view** or **Snapshot**, press **Create link**, then **Copy link**. A link always shows the quarter, so on **Month** or **Week** the button asks you to choose **Quarter** first. The link is shown only once and stops working after 30 days. Whoever opens it must sign in, and sees only what their own access allows.

Only the Forecast section has **Share view**; Performance and saved sales reports offer CSV export. Opening a link shows the shared forecast under the current permissions of whoever opens it. The page names whose records it covers, the period and when it was read. A team member or team your access does not reach reads only as **Colleague** or **Team**. Also called: send a report, share dashboard, report link.

### How do I close a shared forecast link?
To close a forecast link in Margince before its 30 days run out, open **Analytics** → **Forecast** and press **Shared links** beside **Share view**, on any period.
1. **Your shared links** lists every link you issued that still opens: **Live view** or **Snapshot**, and the records it shows.
   It also shows when the link was created and when it expires.
2. Press **Close link** on the link's row, then **Close link** again in **Close this link?**.

The row leaves the list, and anyone who opens the link is refused. Only you see and close the links you issued. Right after **Create link**, **Close link** in the **Your link** dialog does the same. A link also stops on its own after 30 days, or when you lose forecast access. Leaving **Your link** without copying does not close the link; it cannot be shown again, and it stays open until one of these happens. Also called: revoke a share, cancel a report link, stop sharing, see my shared links.

### How do I see a win rate or export a report?
**Performance** offers a closed win rate with a smallest group size, and a CSV export under its rules; see [Performance and saved sales reports](sales-reporting.md).
To get deal rows out, open **Filters and views** → **New filter** → **Deals** and make a filter. Then press **Export CSV** or **Export JSON** beside the count of **Matching records**. Also called: conversion rate, download report, export to Excel.

## The reporting sections

When sales reporting is turned on, **Reports** and the **Setup** menu (**Targets** and **Metric definitions**) stand beside the page name. The Performance, SDR outcomes, Leads and Partners tabs lead with their figures, then a row of chart tabs over one chart. Saving, scheduling and comparisons of editions are in [Sales reporting](sales-reporting.md).

Two sections appear only for some seats. **My outcomes** is for a seat that sees only its own records, such as a rep. Under a wider view, this section counts one person’s own records. **Data coverage** is for a seat with permission to see it, even on a new installation where no check has run yet. The section is part of the address, so a link to one opens it.

**Company coverage** lists the companies at risk among the records you chose, in three views. **Single-contact deals** are open deals with a logged activity, where messages or meetings went both ways with at most one contact within 90 days. **Untouched in pipeline** are companies with an open deal and no exchange either way in the last 21 days. **Won but silent** are companies with a deal won in the last 180 days, no open deal and no exchange in the last 30 days. The line under the filters prints these limits, and an admin changes them under **Setup** → **Metric definitions**. A row opens a side panel with the facts behind the verdict, and a deal whose contacts you may not all see is not judged.

## Overview

Analytics opens on **Overview**, on the view that follows your work and the view you last chose. Its views sit beside the page name. Above the figures, **Date range** and **View** stand in one row, with the record scope where the view offers one. My prospecting has none. **View** holds the rest: on Sales review the pipeline, the **Expected close window** and **Filters**, each with what it holds now. Under them are **Save view**, **Report templates** and **Export CSV**.

**Sales review** opens with sales won in large type. With a goal, its share of the goal and one bar can follow. The bar shows sales won as part of the forecast, against the goal. Either is left out when a figure behind it cannot be shown, such as a deal without an exchange rate. The line under them holds the goal, what is still to win and **View records**.

Under them are the applicable forecast, the modeled range and pipeline due this quarter. Each has one short line, such as how far the forecast falls short of the goal. The small **i** beside it opens what it rests on. Sales won carries its goal when a matching target or published sales goals are available, with a link to **Progress**. When its basis is recorded, the forecast’s label names it, such as **Manager’s call**, **Won + Likely deals** or **Won + weighted open deals**. A manager call shows its date.

The modeled range is separate from that forecast. The chart shows sales won so far. When there is a target, it is a line across, and an even rate to it is a broken line. While the period is still running and the forecast can be shown, the chart carries it on to the period's end as a broken line. With it, the modeled range shows as a band that opens from today to its low and high ends, when both are set. Point at the chart to read a week's total beside that day's even rate.

A row of tabs over the chart chooses what it shows. The tabs are sales won through the period, the open pipeline by stage, sales by team member and any breakdown. Each tab names its figure beside a small chart. A chart with nothing to show gets no tab, and a single chart shows without the row. The foot of the sales chart offers **Open forecast** on this quarter. Pipeline due this quarter opens its records, and the forecast and modeled range open the **Forecast** section.

**Quarter outlook** sits beside sales won. **Needs your attention** and the decisions stand side by side under the chart. It leads with one sentence on where the quarter stands, followed by the rest of that paragraph; **Read the full outlook** opens the later paragraphs. It uses the figures and evidence for the selected view, and **View supporting records** opens its sources. Available actions stay usable while the text loads or cannot be written. Empty summaries and empty decision sections are left out.

**Needs your attention** names the three most urgent open forecast checks. Each says which deal to review and why, who owns it (or **Unassigned**), when it was found and how much money it puts in question. **Answer** opens that check on the forecast review, and a seat that may only read it gets **Open**. Below, all open checks are counted by kind, in checks and in deals, and **Show** lists one kind. The checks cover every pipeline and close date of the record scope. A data source the last check could not read shows as **Connection maintenance**, apart from the checks.

With **Show individual performance** off, the checks of a team or the company can be hidden. They are hidden when a count or amount in them holds the work of fewer than two colleagues besides you. Your own checks still show.

On its tab, **All open pipeline** and its count of deals head the stage chart; team members come in name order. Two colleagues who share a name show their email after it. With **Show individual performance** off, the team member chart shows no names. **Since the last capture** shows how the open pipeline moved and needs two captures before it can compare.

**My prospecting** counts **Accepted handoffs** this week when an SDR hands prospects on, and **Leads qualified** when nobody does. When Margince cannot read which applies, it says so and offers **Retry**. Your readings head the page. Under them, the figure stands beside your last six weeks, one column each, empty where a week has no reading. **Monthly targets** under the figure names its month.

The readings separate leads still waiting for a reply from those that came in during the selected period. They include **Meetings held**, **First response time** with the leads still waiting, and **Booked meetings** for 14 days. A qualification counts whether it joins an existing deal or opens a new one.

A zero, a hidden figure, a failed one and a day that cannot be read each say so in their own words. **Do next** sits beside your results and shows lead follow-ups, replies and meetings to prepare. Each item opens its record, where you complete it. **Handoffs waiting on others** names each recipient, how long the handoff has waited since it was last sent, and whether the recipient can still act. A handoff sent back to you shows the reason given; without SDR handoffs, **Meetings to prepare** lists your booked meetings instead.

**What happened to your handoffs** follows the ones you sent in the period, and under the meetings, **How your outcomes developed** opens more weekly history. **Save view** keeps the view as a report under **Reports** without changing Overview, and **Report templates** opens prepared reports such as **My prospecting progress**.

**Team prospecting** has the record scope, a **Date range** of this week or month or the last completed week, month, quarter or year, and **View**. Its readings lead with accepted handoffs where the company uses SDR handoffs, and with first qualifications where it does not. The readings and **Members** fill the page; the **Team prospecting outlook** and **Where the team stands** sit beside them. **Where the team stands** says how the rounds handed on in the period ended so far. Qualification totals count first qualifications in the selected period. A handoff share shows only when enough rounds are behind it.

Under it come what holds the team up: waiting handoffs, handoffs sent back or turned down, and leads waiting for a reply. Each opens its own list, and the reasons count the decisions made in the period. **Members** has one row per colleague you may measure, in name order, with the columns of the company’s way of working. With qualified leads as the main outcome, a row shows qualified leads, meetings held, leads waiting for a reply and the member’s own monthly target.

Qualification credit stays with the owner at the first qualification, and each lead counts once in the period when that happened. Qualifications whose earlier owner was not recorded count in the whole-company total. Owner and team readings show the attributed part with a partial-history notice. Existing targets for leads that came in keep their own label and meaning. The Leads report still follows the period when they came in.

A handoff counts for whoever handed it on, and the team is today’s team. The rows need not add up to the team: a lead with no owner is in no row, and a shared meeting is in each. A figure your role may not see is named under the table, never shown as zero, and with **Show individual performance** off no row shows. A total of one colleague’s work is held back, and a team of you and one colleague hides its readings and movement, with the reason. So does a team that would leave one colleague once another team's members are taken away.

Each view keeps its own record scope, pipeline, period, close window and dates. **All pipelines** on Sales review is still set when you come back from the other views. A link that names a view and its filters opens what it names and changes nothing you chose. What you chose is kept per account in this browser until you sign out. The links out of a view carry its filters, and Back returns to the same filters, place and card. Forecast covers every pipeline, so it says so first when the figure you came from counts one pipeline of several.

A link to figures you may not see says **This link names figures you cannot open** instead of showing other figures.

## Which records a number covers

Every Analytics reading covers a set of records, and the screen always says which. Where you have more than one to choose from, it is a picker labelled **Record scope**. Where you have only one, which is the usual case for a rep, it is a plain label instead: **"Scope · {scope}"**

Every seat is offered **Whole company**, every live team and its own records.
Totals for won, pipeline, forecast and meetings are the same for everyone. A seat whose scope is its teams also gets **My teams** first. Archived teams are never offered. A rep still opens on their own records.

A total counts the whole scope you picked. An owner chart, ranking or list shows only the owners you may measure, and the answer says so. A scope with no deals says so instead of showing zeros, and points you to **Whole company** if you own none. The scope picker rules Performance, Forecast, Pipeline and Custom reports, so these sections count the same records. Delivery does not follow the picker: it covers every project you can read, and says so on the page.

A report that counts every record still checks a named owner. Filtering one to
somebody you may not measure is refused. Grouping one by owner counts only
the owners you may measure, and the answer says so. With **Show individual performance** off, grouping or filtering by a colleague is refused. So is a figure holding only one colleague's work besides yours, or one that another team's total leaves to one colleague. See [Can we stop Margince from showing each colleague's performance?](compliance.md#can-we-stop-margince-from-showing-each-colleagues-performance).

## Under every report

Every Analytics report shows **"As of `{asOf}` · {zone}"**: the moment the
figures describe, and the time zone they were cut in. On Pipeline and Delivery
the line stands once above the reports; a report cut at another moment shows
its own under it. If either value is missing, this line is not shown.

It names no currency, because one report can show deals in their own currency
beside totals turned into yours.

Activity reports count meetings and tasks, never email. Messages, calls and notes are not counted either. An activity report or custom question that asks for one of those kinds is refused, and the refusal names the kinds you can use.

A custom report can group or filter by **Year**, **Quarter** or **Month**. Won and lost deals count in the period they closed. Meetings and tasks count in the period they happened, and one logged with only a date counts on that date. Periods follow the company's time zone, so a deal won late on the last evening of the year counts in that year. Year and quarter follow the financial year: in a year that opens in April, March is in the fourth quarter. A month is the same month whatever the financial year.

## Explain this number

Every Analytics report card carries **Explain this number**. It opens **How this
number is built** and gives you three things:

1. **The definition** of the filter, the grouping and the total, in words.
   Each field has the name the question builder gives it.
2. **Source rows**: the records behind the number, limited to what the report
   covered. Amounts are shown as money. The record ID, the amounts, the stage, the owner and the pipeline have headings of their own. Every other column shows under its name in the question builder. A column with neither is hidden.
3. **A warning where the figures may be old.** If the link did
   not say when the number was worked out, the figures were worked out again
   right now. The panel says so: "If an exchange rate changed since, they may
   not match the number you clicked."

Record IDs are hidden only when *every* row carries a name. If some rows
have no name, the IDs stay, so a record you may not open can still be
picked out.

Weighting is rounded per deal and then added up, here and on the board. So the
rows you open add up to the same number, with no rounding gap.

The Forecast section has no Explain control, because it is not built from
report cards.

## Deals

The **Pipeline** section of Analytics holds the pipeline reports, under totals for the whole open pipeline. **Open deals by stage** and **Open pipeline by close month** stand on the left, with **Forecast by probability** beside them. **Open deals per company** runs across the page under them.

**Open deals by stage**: one row per stage, in pipeline order. It shows the stage, how many deals, and the value without and with weighting. Every figure is turned into one base currency, so a stage is one row with no currency column. A deal with no exchange rate or no value is left out of a total. Such a figure carries a star (\*), and one note under the table says how many deals are left out and why.

**Forecast by probability**: a tile per band (0%, 1 to 29%, 30 to 59%, 60 to 89%, 90% or more). Each shows the raw total as the value and the weighted total under it, each under its own label.

A tile with nothing in it says **"No deals"**, never an empty mark.

**Open pipeline by close month**: deals, value and weighted value per expected close month, in calendar order. **No close date** comes last.

**Open deals per company**: company, currency, open deals, value without weighting, and share of open pipeline. These rows stay in their own currency and are grouped by company *and* currency. So two currencies on one company are two rows.

The share is of the open pipeline in the same currency. It shows only when the list holds every row and no deal is hidden from you.

## Performance

**Performance** leads with its figures: sales won, target progress when targets are set, and trends. Under them, one row of tabs names each chart with its figure, and the chart you pick opens below. The **Filters** chip holds **Product**, **Sales initiative**, **Country · company address**, **Industry** and **Value basis**, and opens by itself when one of them is set. **View records**, at the foot of each chart with data, opens its evidence, and each chart offers a table of numbers. Small groups are held back rather than shown as zero, and **All metrics** closes the page. See [Performance and saved sales reports](sales-reporting.md).

The default **SDR outcomes** tab follows your workflow: first qualifications without handoffs, or accepted handoffs when used. It also shows held meetings, first response time and leads still waiting for a reply. The period’s count includes only leads that came in during that period. Saved reports keep their chosen figures.

**Leads** shows new leads, status changes and the same three lead figures. **Partners** shows partner pipeline, sales won, commission and active partners. It also counts introductions made and meetings booked for colleagues, as [Sales reporting](sales-reporting.md) explains. A tab is not offered when your role cannot read its figures.

## My outcomes

The **My outcomes** section of Analytics shows your own work, in up to six panels.

**My targets**: each figure that can take a target, against your own target for this month or this fiscal quarter. A card reads "10 of 15", with the dates the target covers and "67% of target" under it. A figure with no target shows the month so far, with **No target set for this month** under it. Sales won against your published sales goals read as a goal, and the card opens **My progress**. Only targets on your own name for all pipelines show here; team, company and single-pipeline targets are listed under **Targets**. **My open deals**: deals and value, both opening the Deals section.

**My meetings**: meetings *you host*, counted by where each stands today. The states are **Booked, Held, No-show, Canceled.** The line under it states the rule that readers often get wrong: "A held meeting no longer counts as booked." The count has no date filter; use **Analytics → SDR outcomes** for period totals.

**My leads this month**: leads qualified, first reply time for answered leads only, and the leads still waiting for a first reply. The definition of leads qualified is shown above the figures. Where the workspace is not set up for SDR handoffs, the panel also shows **Meetings coming up**.

**Handoffs waiting on others** appears only when Analytics is set up for SDR teams. It counts the handoffs you sent that nobody has decided, the longest wait, those in the shared queue and those returned to you. A handoff returned and sent again waits from the new sending. One whose recipient can no longer act is counted as blocked, and a manager must reassign it. A prospect you cannot open is listed without its name. Only the age is shown, because no handoff target time is set.

**Waiting on you**: the first items of your Worklist, in its order. When a source could not be read, the panel says the list may be missing items and never says that nothing needs you.

## Delivery

The **Delivery** section of Analytics holds the project reports. **Open project tasks** leads, with **Projects inactive for 30 days** beside it, and **Projects by phase** runs across the page under them.

**Projects by phase**: phase, projects, open deal value, won deal value. **Open project tasks**: project, phase, open tasks, overdue tasks. **Projects inactive for 30 days**: project, phase, quiet since.

When there is nothing, the page says which nothing it means: "No projects yet. Create one under Projects with New project. A won deal moves its project to Delivering." or "No project in delivery has gone quiet."

## Data coverage

The **Data coverage** section of Analytics shows how much could be looked at,
not what was found. It says "Sources the nightly check could read, and how far. A read
source with no activity counts as checked; an unread source shows why."

It has three columns: source, state, checked through. The six sources are the
mailbox, the calendar, documents, contracts, offers and the old system you
moved from.

Five states:

| State | What it means |
|---|---|
| **Checked** | Read, and to a date |
| **Stale, nothing read recently** | Can be reached, but nothing recent came back |
| **Unavailable, the check could not read it** | It tried and failed |
| **Access needs renewal** | A permission ran out |
| **Not connected** | Never connected: nothing to fix, something to decide |

"Checked through" carries a date only for a checked source. A date on an
unread one would read as "checked up to then" when nothing was read at all.

A source missing from the list is one the run did not try. That is different
from one it tried and could not read.

Before the first check, the page links to **Forecast**, where you choose **Start checking**.

Problems with single records are shown in the review of the Forecast section.

## Forecast

The **Forecast** section of Analytics answers one question (where will this period land?) and keeps three kinds of claim apart. The forecast leads, with **Checks before the call** beside it. Under them, one row of tabs holds **Where the period lands** and the quarter’s charts, and the tab you pick opens below. The deals, **Forecast accuracy** and **Data and evidence checked** close the page.

| Reading | What kind of claim it is |
|---|---|
| **Manager forecast** | Somebody's view. No forecast reads "No manager forecast submitted". A reader who may not see it is told nothing about one |
| **Likely** | Open deals at 90% or more with a confirmed expected close date in the period, counted in full |
| **Weighted** | Each open deal's value times its probability |
| **Already won** | Value of deals that closed won in the period |

Which deals count:

- **Won** counts by the day a deal closed, never the day it was expected to.
- **Open** means not won, carrying an expected close date, and that date falls
  in the period.
- **Likely** means open, not provisional, and at or above the **Likely
  threshold** setting (90% unless an administrator changed it).
- A **provisional** close date is a guess: in the open pipeline, out of Likely.

When your scope holds deals but none is due to close in the period, the
forecast says so under its figure. An open deal with no expected close date is
in no period.

The manager forecast is a total for the full period. Its gap sets it against
sales already won plus Likely deals. That
is in the same currency and period, and never against the open deals alone.
What the forecast is made of is not guaranteed revenue.

Where not every deal is priced, a box titled **Not every deal is priced**
says what that costs: "{priced} of {eligible} deals are priced. Unpriced deals
add nothing to the totals above."

### How do I see revenue by billing month?
Open **Analytics** and choose **Revenue by month**. Forecast also links to this report. Choose the first and last month, or keep the next 12 months. Each deal has a row and each month has a column, with totals below. The report follows Forecast's owner and team choice and your permission to read amounts.

Won deals count in full. Open deals use their stage's probability. A recurring line bills on its agreed payment dates. A one-time line bills in its **Billed in month**, or month 1 when empty.

An open deal without a work start uses its expected close month and says **Start not set, close date used**. Deals without lines, a start or complete billing appear under **Cannot be spread**. No amount is guessed into a month. The table uses the base currency and the same currency conversion rules as Forecast. Choose **Download CSV** for the table and its **Cannot be spread** rows.

### The window

The forecast **Period** is **Quarter**, **Month** or **Week**. Quarter and
month follow your financial year. So in a year that opens in April, the first
quarter runs April to June. **Week** is the working week, Monday to Sunday, and is not a
part of the financial year. Asking for a week gets a week or a refusal, never a
quarter in its place. The two pipeline cards under the deals always show the quarter, and say so on a month or a week.

### Recording a call

**"A call is the amount you expect to close. It records your number and changes
no deal."**

To record a call, press **Update forecast**. Fill **Expected total for this period** (in the base currency) and a **Supporting note**, then press **Save forecast**. The call is filed against the period *and* the records you are looking at. **Save forecast** stays off until you type an amount. To call nothing, type 0.

Each new call is kept beside the ones before it. None is written over, and the first call of a period is recorded the same way.

Who may record one: not a rep. The manager forecast is a claim about a team or
the whole company. So a seat that sees only its own records does not get the
editor at all. Nor does **My teams**: a forecast names one team or the whole
company, and **My teams** covers several. Margince does not guess which team.

A call for records you have no authority over answers **not found** rather
than "forbidden", so it does not confirm that they exist.

### Projected landing

The **Landing** card is won plus what is still to come. What "still to come"
means is the **Projection basis** installation setting, and the card names it:

- **Likely**: deals at the Likely threshold or above, with confirmed close dates. The strictest.
- **Weighted**: every open deal at its probability ([how it is set](forecast-learning.md)).
- **Manager’s call**: the recorded number *replaces* the projection rather than adding to what is already won. **From the deal records** shows won plus Likely beside it, never added.

With no basis chosen, the card uses Likely. No deal is counted in both parts.

The card tells you about two caveats under **Landing has a caveat**:

- "No call recorded for this period, so this shows the Likely deals."
- "The call is below the amount already won. It is shown as recorded, not corrected."

### Deal value needed

The **Deal value needed** card shows how much open pipeline it would take to
reach the reference. It shows this as a number out of 100, with a bar under it.

The reference comes from outside the current pipeline. A manager call comes
first. Without one, it takes the amounts won in the last four finished periods
of the same kind. It sorts them and takes the average of the two middle ones. Measuring open deals against a figure worked out from those same
deals would always look like enough.

This figure is not a target. Targets are set on their own under **Analytics →
Performance → Targets**; see [Performance and saved sales reports](sales-reporting.md).

Where it cannot be worked out, it says **No coverage figure for this period**
and why. It shows no figures at all, because a zero here would read as a
pipeline with all it needs:

- No call is recorded, and not yet four periods of the same kind have
  finished.
- "Too few closed deals for a conversion rate."

Neither the landing nor this figure is shown under **My teams**. A total of
teams that made their own calls would describe none of them.

Margince closes a deal whose customer stopped answering, whatever its close
date: see [Deals the customer still supports](deals-the-customer-supports.md).

### The receipt

**Data and evidence checked**, the forecast receipt, shows four counts. The last
two are kept apart:

| Count | What it means |
|---|---|
| **Eligible deals** | Everything the reading looked at |
| **Priced** | Of those, how many carry an amount at all |
| **Close date confirmed** | Has an expected close date, and it is not provisional |
| **Exchange rate missing** | Priced, but no rate could turn it into the base currency |

An unpriced deal has no amount. A priced deal that no rate could turn has one,
and still adds nothing. Counting them together would hide part of the problem.

The review, **Checks before the call**, comes first and the receipt after it.
A manager with 10 minutes reads what needs doing; the receipt is what they
open when a number looks wrong.

## Sharing a view

To share an Analytics view, press **Share view** under the deals on the
**Forecast** section. **Share this view** asks **What the link shows** (**Live
view** or **Snapshot**). Then **Create link** creates it and **Copy link**
copies it. **Snapshot** is offered when the chosen scope has a stored
capture. A link covers the quarter, so **Share view** waits for **Quarter**.

A share lets more colleagues know a link exists; it never changes what anybody
is allowed to read. Whoever opens it must sign in with their own account, and the
numbers are worked out under *their* permissions. Two colleagues opening one
link can rightly see different figures. A live view shows the manager forecast as the **Forecast** section would show it to you. A snapshot uses the forecast for where the period lands, but does not show it.

The link is shown once ("The link is shown only once. Copy it now; it cannot be
retrieved later.") and stops working after 30 days.

**Shared links**, beside **Share view**, opens **Your shared links**. It lists
every link you issued that still opens, with its kind and the records it shows.
It also shows when each was created and when it expires. **Close link** on a
row ends that link at any time, after **Close this link?** asks. Only you can
see and close your own links. The list never shows a link's address, so a lost
link cannot be copied from it.

A link also stops when it expires or when you lose forecast access. A seat
without permission to share sees neither button. A link that no longer works shows **not found**, no matter the reason. An agent can make and open one for its user. What a link shows is worked out for whoever opens it, with their own rights.
