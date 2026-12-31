<!-- prose:plain -->
<!-- describes: frontend/src/features/analytics/progress.tsx frontend/src/features/analytics/goals.tsx frontend/src/features/analytics/goals.editor.tsx frontend/src/features/analytics/progress.summary.tsx frontend/src/features/analytics/goals.proposal.tsx backend/internal/compose/goalproposal backend/internal/compose/salesprogress backend/internal/modules/reporting/goalplans.go backend/internal/modules/reporting/goalyears.go frontend/src/features/analytics/progress.tables.tsx backend/internal/modules/reporting/goalreading.go backend/internal/modules/reporting/evaluationgoals.go -->
# Progress and sales goals

## Where do I see my results against my goal?

Open **Insights → My progress**. A manager sees **Team progress** there instead. A rep sees their own progress, and no team picker. A manager can pick a team member or a team under **Team member or team**. The list holds only the teams whose records that manager may read. Pick **Monthly** or **Yearly**, then the month or the year.

The top panel shows **Sales won** for the period, up to the cutoff named beside the controls. It is the same figure Analytics shows. Sales won count for the deal owner of today, so a won deal that gets a new owner moves to that owner's progress. Below the figure is the goal for the period. When both are complete you also see:

- how much of the goal is reached, in %. The % number keeps going past 100%.
- the difference to the goal. A period that still runs says how much is left **to go**. A period that has ended says above the goal, below it in red, or **Goal met**.

A goal of zero shows only the difference, without a %.

A period with no published goal says so once, in the top panel. A reader who may set goals gets **Set sales goals** there; other readers are told who can.

The bar under the figure shows the sales won in their parts, with a line where the goal is. After the parts, a light box with a broken line shows the open pipeline that may still close. The readings below the bar carry the colour of their part.

Click **View won deals** to open the won deals behind the figure.

**Where the month may finish** shows for a running month with a set goal. It lists three cases, each with its difference to the goal:

- **Worst case** is the sales already won, as if nothing more closes.
- **Expected** is the forecast landing. It uses the **Projection basis** in the installation settings, the same as the Overview, and names it under the figure.
- **Best case** adds every open deal expected in the month, at its full value.

The cases come from the forecast for the same month and the same team member or team. In the month that runs today, a click on a case opens the forecast with its deals. A line under the cases says when the deals were read, and whether deals with no amount or no exchange rate are left out. The yearly view has no cases, because the forecast has no year.

Under the result, **Product sales** and **Services and projects** split the sales won by what each deal is for. The split comes from the products on the deal and the kind of each product. **Open pipeline closing in period** is the value of open deals expected to close in the period. It is not weighted by probability and never counts for the goal. **Unclassified** appears when some revenue has no place. For example, a deal has no lines, or its lines add up to more than the deal value.

A team view lists each team member in name order. Click a name to open the progress of that team member for the same period. Each row has a bar that shows how much of their goal that team member has reached.

The **Goal** panel beside the result names the goal, how many months of the period have one, and what counts. **Open in Analytics** opens Performance on the same period and the same team member or team.

When an AI model is set up, a **Summary** panel leads that side of the page. It says in a few sentences where the period stands against its goal and what is still open. Margince writes it only from the figures on the page, and you see only the figures you may read. A period with no goal gets no verdict against one. Click **Refresh summary** to have it written again. With no model set up, the panel does not show.

**Work in progress now** lists what is open today, whatever the period. **Leads** has a tab for each open status with its count.

**Deals** shows each open deal with its company, stage and planned amount. A label says what it sells: **Product**, **Service** or both. It says **Partly classified** or **Unclassified** when the lines do not place it all. A close date that has passed says **Overdue**. A date in another period says **Outside the period**, and a deal with no date says **No date**.

The next task shows its due date, and the name of the colleague it is for when that is not the deal owner. A deal or lead with no open task says **No next task**. So does one whose only open task comes from a private or hidden mail.

The months show as a chart of each goal with its sales won inside it, and as a table under it. A month that has not started says **Not started** and has no difference.

## Why is a goal not complete?

A yearly goal needs all 12 months. If some months have no goal, Progress shows the months that are set and their sum so far, without a % or a difference. In a team, a month counts as set only when every team member has a goal for it.

Other states you may see:

- **No goal set**: no month in the period has a goal. A missing goal is not a goal of zero.
- **In another currency**: the goal was set in a currency other than the reporting currency. It is never converted.
- **Changed outside the plan**: someone changed a published goal from another place. Months still compare; the year waits until a manager reviews the plan.

## How does a manager set sales goals?

Open **Insights → Sales goals** and pick the year. A manager picks a team member from the list beside the plan, or under it on a phone. Each row shows the published yearly goal, or the sum of a draft, and the state of the plan. The 12 months show as bars above the amounts when they differ. Reps can read their own goals here but cannot change them. A rep can also read a draft and the reason for each change.

A published plan opens as text, with the year so far against it and a link to Progress. Click **Change goals** to open the editor.

1. Type the yearly goal and click **Spread equally**, or type each month. **Spread equally** gives each month the same part of the year.
   If the year does not split evenly, the first months get one cent more each. In other currencies it is their smallest unit.
   Each field shows its amount to the cent. **Spread equally** needs a yearly goal over zero, and the field says when it is not.
2. Write a reason and click **Save draft**. A draft changes nothing in Progress until it is published.
3. Click **Publish**, confirm that the goals were agreed together, and publish. The months now count in Progress and in Analytics.

You can only publish a saved draft whose 12 months are all set and add up to more than zero. If the yearly goal field holds an amount, the months must add up to it. When you change published goals, that field starts with their total. **Discard draft** removes the draft and keeps what is published; it asks for no reason. **Withdraw** removes published goals; it asks for a reason. Every step is kept in the plan history with who did it and when.

Once a plan publishes the months of a team member, those months can only be changed through **Sales goals**.

## Can a year count the deals won before it starts?

Yes. A team often agrees the goals of next year late in the current year. It then wants the deals won from that day to count for the new year. In the editor, set **Won deals count from** to that day.

It is one day for the whole workspace, and it saves as soon as you pick it. Only members who may set sales goals for the whole workspace can change it. A manager of one team sees the day but cannot change it. Clear it to go back to **1 January**.

The day can be **1 January** of the year, or earlier, but not more than 12 months earlier. Any other day is refused with a message.

Each won deal counts for one year only. Say 2027 counts from **1 November 2026**. A deal won on **15 November 2026** then counts for 2027, and 2026 counts only what was won before **1 November 2026**.

The yearly view of 2027 then shows a **Before January** row above the first month. A team view also shows a **Before January** column. They hold the deals won from the set day to **31 December 2026**. That amount is part of **Sales won** for the year, for each team member and in total. It is also part of the year so far.

The monthly view does not change. The deal above still shows in **November 2026**. The 12 months of the plan stay as they are. The earlier deals count against the yearly goal, and no month has a goal for them.

The agent tools that read goals and progress return the same day and the same totals.

## Can Margince propose the months?

Yes, when an AI model is set up. In the editor, click **Propose months**. Margince reads the sales this team member won in each month of the plan's year and the year before. Months that were high stay high, and months that were quiet stay quiet.

A yearly goal you typed first is split over the months. With none, the proposal sets the year too. Read the reason, then click **Use these months** or **Dismiss**. A team member with no finished month of sales won in those two years gets no proposal. A month still running does not show a trend. While **Show individual performance** is off, you get a proposal only for your own plan.

A proposal saves nothing. You can change every month before you save, and the draft is marked **Suggested**, with an AI mark.

## Where else do published goals show?

Analytics holds sales won against the published goals when no target was typed for that team member or team and that period. A quarter adds up its three months, and a team adds up its members. A quarter with a month that has no goal gets no goal. **Insights → Analytics → Setup → Targets** lists each published plan as one row that opens it here. It shows the plans of this year and the next; pick a month to see the plans of that month's year.

A team lead sees the quarter goal at work in **Home → Team → Close the gap**. It ranks the deals that close the team's gap; see [Your day](your-day.md#for-a-team-lead).
