<!-- prose:plain -->
<!-- describes: frontend/src/features/deals frontend/src/design-system/dealcard.tsx backend/internal/modules/deals/deal_advance.go backend/internal/modules/deals/lossreason.go backend/internal/modules/deals/pipeline.go backend/internal/modules/deals/stages.go backend/internal/modules/deals/stagemoveverdict.go backend/internal/modules/deals/closedatesweep.go backend/internal/modules/deals/health.go -->
# The pipeline: how a deal moves

The pipeline in Margince is the ladder of stages every deal moves through. Deals live under **Deals** in the sidebar. That screen lists them as a **Table**, or shows them as a **Board** with one column per stage. The **Pipeline** picker on that screen names which ladder you are looking at. See [Deal billing](deal-billing.md) for start dates and payment months.

## Deal tasks

### How do I move a deal to the next stage?
To move a deal to another stage in Margince, open the deal from **Deals** and press its stage under its name. That opens its **Stage** ladder; click the stage you want. Or use the **…** menu on its card on the **Board** view, or drag the card to another column.
1. Open **Deals** in the sidebar and open the deal, or switch the list to **Board**.
2. Press the stage under the deal's name, and click the stage you want on the ladder that opens.
3. On the board, open the card's **…** menu. Choose **Move to** the next stage, or **Move to stage** and pick one. Or drag the card onto that stage's column, where a marked place shows where it lands. The card stays there while Margince saves the move. If it is refused, the card goes back. A move to Won or Lost may ask for a reason first, and cancelling sends the card back.
4. A move to a won or lost stage asks **Move to {stage}?**. Press **Confirm**, or **Cancel**.

The move is saved at once, with no save button. The note names the stage and the probability the deal now has ("Moved to Proposal · probability now 40%"). **Undo** on the note moves the deal back to the stage it came from. The menu works with the keyboard and on a touch screen. Also called: advance a deal, change deal stage, progress an opportunity.

### How do I move several deals to a stage at once?
To move many deals at once, tick them on the **Deals** list and pick a stage in the bar that appears.
1. On **Deals**, tick the box of each deal.
2. Pick an open stage under **Choose stage**, then choose **Move**.

This offers open stages only, and skips deals already on that stage. A note then says how many moved and how many were already there. When every ticked deal is already there, nothing moves and the ticks stay. You cannot win or lose many deals at once: close each one on its own page. Only open deals that are not archived have a box to tick. Also called: bulk edit, mass update deal stage.

### How do I mark a deal as won?
To mark a deal as won in Margince, move it to a stage whose **Stage type** is **Won**. In the pipeline you start with, that is the stage called Won. On the board, **Mark won** in the card's **…** menu does the same.
1. Open the deal, press its stage under its name, and click the Won stage on the **Stage** ladder. Or choose **Mark won** in the card's menu on **Board**, or drag the card to the Won column.
2. The dialog says "This closes the deal as won. Nothing changes until you confirm." If its project is still in Initiative or Pursuing, it adds "This also moves {project} to Delivering." Winning moves that project to Delivering, and its phase history names the won deal.
3. Without a signed contract, the dialog asks **How was it won?** on opening. **Confirm** waits for your answer. **Other** also needs **Details**.
   The dialog may also ask for **Work starts on**, **Contract length (months)** and **Billing**. Fill them in, or press **Skip for now** in place of **Confirm** ([Deal billing](deal-billing.md)).
4. Press **Confirm**. The deal closes.

Also called: close won, close a deal as won, win an opportunity.

### How do I mark a deal as lost?
When a customer or client says no, mark the deal as lost. Move it to a stage whose **Stage type** is **Lost** and say why. On the board, **Mark lost** in the card's **…** menu does the same.
1. Open the deal, press its stage under its name, and click the Lost stage on the **Stage** ladder. Or choose **Mark lost** in the card's menu on **Board**, or drag the card to the Lost column.
2. Pick a reason under **Why was it lost?**, and add a **Note** if it needs explaining. The note box has room for several lines, and Enter starts a new line. **Confirm** stays off until you pick a reason.
3. Press **Confirm**, or press Ctrl+Enter (⌘+Enter on a Mac) in the note.

The reason and the note are kept on the deal. If the customer comes back later, reopen the deal instead of creating a new one. Pressing **Cancel** or Escape, or clicking outside, clears what you picked and typed.
Also called: close lost, lose a deal, mark an opportunity lost, the customer said no.
Also called: the client declined, we lost the deal, the prospect said no.

### How do I reopen a closed deal?
To reopen a won or lost deal in Margince, open it and choose **More actions** → **Reopen**, then pick the open stage it goes back to.
1. Open the closed deal and press its stage under its name. The ladder is grey: "This deal is closed. Reopen it to move it to another stage."
2. Choose **More actions** → **Reopen**.
3. Under **Move this deal back to an open stage**, pick a stage and press **Reopen**.

On **Board**, dragging a won or lost card onto an open column opens the same dialog, with that column's stage picked. Nothing moves until you press **Reopen**. A closed card dropped on the other closed column stays where it is. Reopening clears the close date and the exchange rate fixed at close, and the dialog does not say so. It needs permission to change the deal, and you cannot reopen an archived deal. Also called: undo a close, reopen a lost deal.

### How do I bring back a deal that went cold?
A deal that went cold is still open unless someone closed it. Margince marks an open deal **stalled** after more than 60 days with no activity, and real activity brings it back. A meeting booked for later keeps the deal off stalled until it starts or is called off, if it [counts for the deal](deals-the-customer-supports.md#when-a-meeting-counts-for-a-deal).
1. On **Deals**, open **Filters** and press the **Stalled** quick filter to find them.
2. Open the deal and send a mail, or use **Log activity** for a call, meeting or note.
3. If the buyer asked you to wait, edit the deal and set **Wait until** to a later date. The mark stays hidden until then.

Any real activity clears the mark; opening the record does not. If the deal was closed as lost, reopen it instead. Also called: revive, re-engage, stale deal.

### How do I change the pipeline stages?
To add, rename, reorder or remove stages, open the account menu → **Settings** → **Deals** (in the **Sales** group). With more than one pipeline, choose it under **All pipelines**.
1. To add a stage, choose **New stage**. Fill in **Name**, **Stage type** (Open, Won or Lost) and **Win probability** (0 to 100). An open stage needs a win probability.
2. A new open stage goes after the other open stages.
3. To change a stage, open the **…** menu on its row and choose **Edit stage**. **Name in English**, **Name in German** and **Name in Vietnamese** give the stage a name per language. A colleague whose Margince is in that language sees it on deals and reports. The others see **Name**, and the row lists the names given.
4. To reorder, drag an open stage by its handle, or select the handle and press the up or down arrow.
5. The order is saved when you let go, and **Undo** in the confirmation puts it back. Won and Lost always stay last.
6. A pipeline keeps one Won and one Lost stage. Add another of a type before you change the last one.
7. To delete a stage, open the **…** menu on its row and choose **Remove** → **Remove stage**. Move its deals off it first. While it holds deals you can see, **Remove** cannot be chosen and says how many.
8. To see what a deal must show to leave a stage, press the arrow at the end of its row. It opens the stage's **Exit criteria** under the row. **Add criterion** adds one, here or in the **…** menu. You name it with a label; Margince makes its internal key. A condition of the kind **Legal approved** holds a deal at the stage until legal approves it; see [Legal review](legal-review.md).

### Why does Margince not move deals forward on its own?
Margince moves a deal out of an open stage only when that stage has one or more required criteria it can check. **Settings** → **Deals** names the stages that do not, above the stage list. Each row with a later open stage reads **Auto moves ready**, **Auto moves blocked** or **Auto moves off**.
1. Open the stage's row with the arrow at its end. It says why. There may be no criteria, only optional ones, or one that needs its own record, such as a signed document.
2. For a stage with no required criteria, choose **Review suggested criteria**. It lists the suggestions and how many deals stand in the stage.
3. Choose **Add as required** to save them. You can edit or remove them like any other. Saving moves no deal. If you change the label or kind of one, evidence recorded before the change no longer counts for it.

A new installation's first pipeline starts with criteria. A pipeline you already have is never changed for you. On the deal, **To leave {stage}** shows each of the criteria as **Met**, **Missing** or **Optional**, with what would meet it. Also called: stage autopilot, deals stuck in a stage, automatic stage moves.

A stage whose win probability is lower than the stage above it is marked, but the order is still saved. A role that cannot edit pipelines sees "Read-only settings" at the top of the page. To change what Margince calls the deals it opens, see [Deal names](deal-names.md).

An agent acting for someone who may edit pipelines can do the same. It cannot add a won or lost stage or change what a stage means. While a move runs by itself on the pipeline, it cannot change the stages or **Exit criteria** either. Also called: deal stages, sales process, customise the pipeline, reorder stages.

### How do I create another pipeline?
To add a pipeline, open **Settings** → **Deals** and choose **New pipeline**. Give it a **Name** and choose **Default** or **Not default**. It starts with a Won and a Lost stage, so add its open stages with **New stage**. Once there are two, **All pipelines** at the top lists each one with its count of open stages. Drag one by its handle to change the order pipelines are offered in. Choose **Make default** on a pipeline to make new deals go there.

New deals need a default pipeline. To stop using a pipeline, choose **Retire**. It leaves the pickers and the forms for new deals, its deals keep their stage and history, and **Restore** brings it back. You cannot retire the default pipeline until another one is the default, and Margince does not delete pipelines. A deal on a retired pipeline shows that pipeline's stages and takes no move until you restore it. Also called: second sales process, separate pipeline.

### How is the weighted pipeline value calculated?
The weighted value of a deal in Margince is its value times its **Probability**, rounded for each deal. A deal's probability is its stage's **Win probability** until the deal has its own. With **Let the forecast correct itself** on, a stage's probability is the one the forecast learned instead. A risk the forecast has learned from can then move one deal's probability ([How the forecast learns](forecast-learning.md)). A column's or report's weighted total is the sum of those rounded numbers. So a column's total can differ from its stage's **Win probability** times its open value.

So a 10,000 EUR deal on a stage at 50 counts as 5,000. A Won stage counts at 100 and a Lost stage at 0. Because each deal is rounded before the sum, **Explain this number** always adds up to the total. The Analytics reports turn all money into your base currency first. Also called: weighted forecast, probability-weighted pipeline, expected value.

## Pipelines and stages

A **pipeline** is a ladder of stages with a name. You can have more than one, and at most one of them is the default. If you clear the default on the only pipeline that has it, the installation has none. Margince allows that, and nothing warns you.

A **stage** carries four things:

- a **name**, which you choose
- a **place** in the ladder
- a **stage type**, one of **Open**, **Won** or **Lost**
- a **win probability**, a whole number from 0 to 100

The stage type is the only fixed choice. The names are all yours.

### The pipeline you start with

A new company in Margince starts with one pipeline, called **Sales**, with six stages: Qualified, Discovery, Proposal, Negotiation, Won and Lost.

| Stage | Stage type | Win probability |
|---|---|---|
| Qualified | Open | 10 |
| Discovery | Open | 25 |
| Proposal | Open | 50 |
| Negotiation | Open | 75 |
| Won | Won | 100 |
| Lost | Lost | 0 |

Rename them, reorder them, add your own. Two rules you cannot change: a won stage is always 100 and a lost stage is always 0.

You edit pipelines and stages at **Settings → Deals**, in the Sales group. An agent acting for you can edit them too. What a stage means stays with you, and so do the stages while a move runs by itself: automatic moves are judged on them.

Removing a stage tells you what happens. The stages after it move up, and past
stage changes still read well. Deals still on it have to move first.

## Moving a deal

A deal moves four ways. Drag it on the board, or click a stage on the ladder on
the deal page. Or open the card's **…** menu on the board. Or select several and
use **Move to stage**. Margince saves the move at once and says so
("Moved to Discovery"), with no save button.

The card menu is the way to move a deal with the keyboard or a touch screen. It
offers **Move to** the next stage and **Move to stage**, which lets you search
for any stage of the pipeline. **Mark won** and **Mark lost** show only when the
pipeline has one stage of that type, and the deal is not on it. They ask the same
confirmation a drop asks.

After the moves come **Change close date** and **Change owner**. **Change close
date** opens a one-field dialog with the deal's expected close date, and only an
open deal offers it. **Change owner** opens a searchable list of colleagues, and
the pick saves at once. Any deal that is not archived offers it.

On a won or lost deal the move items are grey: "This deal is closed. Reopen it
on its page to move it." Someone who may not change the deal sees none of the
move items, **Change close date**, **Change owner** or **Archive deal**. The menu
also holds **Deal summary**, **Write email**, **Add task**, **Copy link**,
**Add to Shortlist** and **Archive deal**. On an archived deal it holds only
**Deal summary** and **Copy link**.

If two colleagues move the same deal at once, the second is refused, so it does
not write over the first. A deal can only move to a stage in its own pipeline,
and you close deals one at a time.

## Closing a deal

Closing a deal is a real event, and Margince handles it as one. Moving to a won
or lost stage asks first:

> **Move to Lost?** This closes the deal as lost. Nothing changes until you
> confirm.

If the deal has open tasks, the dialog lists them under the question, each with its due date or **No due date**. It lists at most five, then says how many more there are, if any. **Confirm** waits until you pick **Complete all** or **Keep**. **Complete all** marks them done once the deal has closed, and the note that says so offers **Undo**. Tasks filed on the deal's company or contact are not listed.

### Losing

**A lost deal needs a reason** from **Why was it lost?**, which an administrator keeps under **Settings → Deals → Loss reasons**. The **Note** is optional.
The card at the top of the deal's **Overview** shows the reason beside the day the deal closed, with the note under it. A long note shows its first two lines, and **Show more** opens the rest.
Reopening clears the reason, and the deal's history keeps every time it was lost.

### Winning

> **Won asks what is behind the win.** Margince takes a won deal two ways. It
> refuses only a win that says nothing at all.

**Either** there is a signed contract on the deal. Then you press Confirm and it
closes with no more questions. "Signed contract" asks more than it sounds. The
contract must not be archived, must be past draft, and must carry a signed date.
It must also have a file attached that is not archived, filed under Contract or
Legal, in the Current or Final state. A contract record with no file on it, or
only archived files, is not enough.

**Or** there is not. The dialog checks the deal when it opens, and with no
signed contract it shows a question and holds **Confirm** until you answer it:

> **How was it won?** No signed contract is attached. Record how the deal was
> won; the answer is kept on the deal and counted in reports.

The **How was it won?** list offers these answers:

- On a purchase order
- Verbally, in person or by phone
- Renewed by email
- Imported from another system
- Other, which then needs **Details**, because "other" says nothing on its own

This lets you answer "how many of our wins have no paper, and why". A win with a
contract carries no reason at all, so your reports can tell the two apart.
The top card on the deal's **Overview** shows the reason beside the day the
deal closed, with what you typed for Other under it.

One thing missing today: the contract form has no deal field. So attaching a contract to
the deal you are winning takes a step the form does not offer. Many wins go
through the reason instead.

### The outcome review

A closed deal in Margince carries an **Outcome review** panel. It holds why the
deal went the way it did, written down while you still know the reasons. You do
not have to fill it in. Closing never waits on it, and a deal with no review says "No
review written yet." An open deal has no outcome to review, so it has no panel.

Margince also offers you the review the moment you close, in a dialog that opens
with the close dialog's own reason already filled in. If you say no there, the
panel keeps waiting on the deal.

An administrator writes the questions at **Settings → Deals → Outcome reviews**. Each set of questions is a template, for won deals or for lost deals. Each question has its answer type, whether an answer must be given, and its choices if it offers any. Writing a review is logging an activity, so it needs the same permission as logging one.

A closed deal is asked the active template for its outcome. **Add template** writes a new one, asked from the next close on. Adding a template, or turning one on with its switch, turns off the one asked before. With no active template, that outcome asks no review.

Rules worth knowing:

- Editing the questions changes later reviews only. A review already written keeps the questions it was asked and the answers given. A template turned off stays listed as **Retired**, so its reviews still read well. There is no delete.
- A review is for one closing of the deal. Close, reopen and close again, and there is a new outcome to review. The older review still reads well, marked "From an earlier close", so nobody takes a deal lost in March for a deal won in June.
- A deal closed before Margince recorded closings takes no new review. The reviews it already has still read well.

The outcome review is separate from the "How was it won?" answer. That one is
asked in the close dialog, and only when there is no signed contract.

### Currency at close

When a deal closes in a currency other than your base currency, the exchange rate
is **fixed onto the deal** at that moment. So the numbers of past months do not
move when rates change.

## Reopening

Reopening a closed deal is how a won or lost deal goes back into the pipeline.
On a closed deal the stage ladder does nothing, and every stage is grey.
**Reopen** sits in the header's **More actions** menu, and only on a won or
lost deal. It asks which open stage to go back to. On the way it **clears
the close date and the exchange rate fixed at close**, and the dialog does not
tell you.

Margince handles reopening the same way as closing, because it takes
money back out of a time that was already reported.

Reopening a won deal does not delete a partner's commission on it. Margince adds
a row that takes it back instead, as [Partners and commission](partners.md)
explains.

## Stalled deals

A deal in Margince is stalled when it is open and nothing has touched it for more than 60 days. The deal card then carries a **stalled** badge. "Touched" means real activity (a mail, a note, or a [meeting that counts](deals-the-customer-supports.md#when-a-meeting-counts-for-a-deal)). Opening the record does not count. Nor does mail on a thread Margince holds as personal, or a row marked **Not about this deal**. At 60 days a deal is not yet stalled; past 60 it is.

Business mail limited to its participants still moves the deal's last activity date, even when you cannot open it. A conversation marked personal does not. **How it stands** explains this rule. Its date can differ from the newest message you can read in **History**.

The board and list count activity ages by calendar days in the installation time zone, as the deal page does. Within today, they show hours or minutes. A day-only email shows its stated date.

A **wait until** date that is still to come hides the stalled mark, and the mark
comes back on its own after that date. It does not hide a close date that has
passed, which is a different thing and stays in view.

The **Going cold** mark on the deal page shows after 30 days with no activity. A wait until date still to come hides it as it hides the stalled mark. So does a [meeting that counts](deals-the-customer-supports.md#when-a-meeting-counts-for-a-deal) booked for later. The overnight list of deals at risk leaves such a deal out too, unless something else is wrong with it.

Mail with a contact on the deal also keeps the deal off stalled, quiet and going cold. So does a call that reached them, or a [meeting that counts](deals-the-customer-supports.md#when-a-meeting-counts-for-a-deal). This holds even on that contact but on no deal, as when they are on two open deals. Mail limited to its participants counts only when filed on the deal, by its date. A row marked **Not about this deal** does not count, nor does one the AI check was not sure belongs to this deal. When the row sits only on the contact, the deal's own last activity date stays where it was.

There is a second, shorter time: **19 days** with no activity makes a deal
*quiet*. The morning screens notice that well before the deal reaches the 60
days for stalled. "Quiet" and "stalled" say different things about the same
deal, and the text beside a deal always names the time it used. The Worklist's
**Deals at risk** work runs on the 19 days instead of the stalled mark.

Say you pressed **Dismiss** on a deal in the Worklist. It stays out of later
lists until a new activity is linked to it after you dismissed it. Then it comes back,
and says why. Nothing else (a stage move, an offer running out) brings a
dismissed deal back.

## Where a deal came from

A deal carries an **acquisition source**: the business channel it came from. It
is a different field from a lead origin. A lead origin records where a lead
came from; an acquisition source records which channel won the business.

The list is for an administrator, at **Settings → Deals**, on the
**Acquisition sources** tab. A name
you add makes a key that never changes after that, so renaming it later keeps
the reports behind it whole. You can retire a source instead of deleting it.
Deals that already name it still read "(retired)" instead of going empty. A deal
that names none reads "Not set".

## Win probability

A deal's **Probability**, from 0 to 100%, starts as its stage's. Set the deal's
own when you edit it; it then reads "set by you", with the stage's value beside
it. A colleague's reads "set by" and their name. Empty the field to use the
stage's again.

A stage move sets it back to the new stage's and says so:
"Moved to Negotiating · probability now 75%". A won deal is at 100%, a lost one at 0%. The forecast weights each open deal by
it, and one at 90% or more (the **Likely threshold** setting) with a confirmed
close date counts as **Likely**.

An open deal's card on the board shows its probability beside its value, with a small round mark that fills to match it. A closed deal's card shows none. It shows the day it closed, not the expected one, with the year if not this year.

## Close dates Margince sets

Each night, Margince gives a new close date to an open deal whose expected close is missing or past. It keeps a future date, even one it set on an earlier night. A stalled deal keeps its date, and its owner is asked whether it is still real. A quiet deal keeps its stored probability. [The forecast](forecast-learning.md) lowers it instead, by what your own closed deals show.

The new date is today plus the usual days per stage on won deals, times the stages still open. It is rounded up to whole weeks and is at least 7 days away. It is never further away than the setting `deals.silent_close_days`, which is 120 days unless an admin changed it. Stage moves that an import brought in or another CRM synced in are left out. With fewer than 20 won deals, Margince leaves the date as it is.

A date Margince set is a guess, marked "Close date unconfirmed" ("Unconfirmed" at the top of the deal), and reports count it as not confirmed. It asks you to confirm or change the forecast; it is not a customer promise. Each change shows under **Done for you** on **Home** with its **Undo**; see [Your day](your-day.md#done-for-you). To stop these changes on your deals, see [Approvals](approvals.md).

## Reading the numbers

The deals board is one panel, with a line between stages. Each stage column loads 25 deals at a time. Click **Load more** under a column's cards to see more in that column only. Each column header carries the stage name, how many deals are in it and the stage's usual win probability, such as **40% chance**. That is the stage's **Win probability**; each deal can have its own. A Won or Lost stage shows none.

Under the header, a band shows **Open value**: the stage total in whole units. Under it is the **expected** amount: each deal's value times its win probability, added up (see weighted value above). While the **Stalled** quick filter is on, the band reads **Needs attention** and counts only the stalled deals. A Won or Lost stage's band reads **Won** or **Lost**, with how many deals it holds.

When some deals in a stage have no price or no exchange rate, a last line in the band says how many. Every band then has that line, so all the bands line up. When a deal is in another currency, a line under the board gives the rate date, unless a filter holds the totals back. Point at a stage total, or move to it with Tab, to see the rate date. On an open stage it also shows the exact amounts and what expected means. An expected amount that is unknown shows as a line, not an amount.

The totals at the top of each column count every matching deal, the ones not loaded yet too. While the totals are still loading, or if they fail to load, a column shows the count of its loaded cards instead. A column that is still loading shows no count. If a column fails to load, it shows its own error and **Retry**, and the other columns stay as they are. If a later page fails, the cards already loaded stay, an error shows, and **Load more** tries that page again. The **Table** view loads one list.

If every column fails to load, the board says so once, with the reference and **Retry**, and hides the deal count. A link to a stage the pipeline no longer has shows no deals, and the board says that filter cannot be used.

The totals count every deal you may see, which are the deals the board shows as cards. They are held back when the board includes archived deals. They are also held back when you narrow the board by stage, tag, search, team or unassigned deals. A range such as close date or value holds them back too. A tag filter, for example, shows "Loaded deals only. No total while a tag filter is on."

They are held back too when the owner filter names someone whose numbers you may not measure ("Loaded deals only. Only an administrator can let you measure this owner’s totals."). You may measure yourself, the members of teams you lead, and anyone if your access covers the whole company. Where totals are held back, the count at the top of the board covers only the loaded cards and says so.

Every deal report has an **Explain this number** control that shows the rows the
number was built from. If a number looks wrong, open it.

The deal reports are **Open deals by stage**, **Forecast by probability**, **Open
deals per company**, and the sales and time-in-stage reports in **Performance**. They
live under **Analytics**; see [Analytics and forecasting](analytics.md).

## Stage moves Margince makes

Margince may move an open deal to a later stage when the customer's own words meet what the stage asks for. It tells you after, and you can undo the move. See [Deals the customer supports](deals-the-customer-supports.md#when-the-deal-reached-a-later-stage). A sent proposal asks you instead: see [When a proposal goes out](offers-and-products.md#when-a-proposal-goes-out). Also called: stage automation, automatic stage moves.

## Deals Margince opens and reopens

A customer may ask for an offer at a company with no open deal. Margince then opens a deal for the company's owner at the first stage. One clear request for a quotation or a proposal from a contact at the company is enough. When the company's last closed deal was lost, Margince reopens that deal instead, for its owner. It counts only messages that reached Margince after the deal was lost.

Margince fills a new deal from the request. The amount is the budget the email states, and the close date is the day the customer decides. **What this deal is** says what the customer asked for. Margince marks each of these until someone edits it. A budget with no currency is read in the base currency and marked **Currency assumed, check it**.

Private email counts too. Email private only because of a mailbox setting counts in full while **Share quotation requests from private mail** is on. The deal then shows what the customer asked for. Email someone protected still opens the deal, but the deal shows nothing from it.

Both show on **Home** and on the deal page with **Undo**. Undo of a reopen closes the deal as lost again, with its earlier reason. See [Deals the customer supports](deals-the-customer-supports.md#when-a-lost-deals-customer-comes-back). Also called: revive a lost deal, automatic new deal.

## Badges on a deal card

A deal card on the board can carry five badges:

- **stalled**: nothing for 60 days
- **overdue**: past its close date and not stalled
- **archived**
- **single-threaded**: you know one contact at this company
- **staged**: the AI suggested something on this deal that nobody has accepted

Today the board shows only **stalled**, **overdue** and **archived**.

A deal is single-threaded when you have exchanged messages with only one contact at the company. Contacts listed on the deal do not count: a deal can list many of them and still be single-threaded.

## What a deal card shows

A deal card leads with the deal's name, with the company's name under it, then the owner's picture and the **…** menu. The picture is left out when every deal on the board has one owner, as on **Mine**. Next comes the deal's value with its win probability. A value or company you may not see shows a sign with a line through it, as a list does. Hold the mouse over it to read "Hidden for your role".

At the end of that line is one warning, or the close date. A stalled deal shows the days since its last activity, such as "Stalled, idle 64 days". Else a deal past its close date shows the days since that date, such as "Overdue 5 days". Else the card shows the day the deal is expected to close. An open deal with no close date shows nothing there.

A line of flags follows only when something needs you: **single-threaded**, and when mail last moved. Last, under a line, comes the one contact to reach. It shows the name, **+N** for more contacts on the deal, their buying role, and a button to write an email. The contact is the deal's champion first, then the economic buyer, then other roles; you see only contacts you may see. **Deal summary** and **Add task** are in the **…** menu.

The mail on a card says when mail last moved on the deal, and which way. An envelope means a message they sent, and an arrow one you sent. Rest the mouse on it to see the last few subjects without opening the deal. **View all activity** opens the deal's own timeline. It counts the mail everybody in the company can read, the same way the stalled badge does. A message shared only with the humans on it does not move it, so two colleagues always read the same date off the same card.

## Archiving a deal

Archiving a deal is different from closing it. A closed deal is a finished part of your business; an archived deal has left your lists.

To archive a deal, open it and choose **More actions** → **Archive deal**, or
tick several on the list and use **Archive**. A Team lead, Management, Ops or
Admin may archive a deal, and so may its owner if they created it or were given it.
Archived deals leave every list and report. **Show archived** lets you see one,
read-only, with **Archived** beside its status.

To bring one back (Team lead, Management, Ops or Admin), open it with **Show
archived** and choose **More actions** → **Restore deal**. Pressing **Undo** on
the archive entry in its history does the same. A closed or archived deal has no
box to tick for acting on many at once.

### Can I merge two duplicate deals?
No. Margince has no merge for deals: merging covers contacts, companies, and leads from a duplicate pair in the Worklist. When one deal was entered twice, keep the best one and archive the other with **More actions** → **Archive deal**. Archiving carries nothing over, so move what you need first. Link its emails to the deal you keep with **Relink**, and note anything else on that deal. Also called: duplicate deal, combine two opportunities.

## Partners on a deal

A deal in Margince can name the partner that found it, under **Referring partner**.
Under **Partner attribution** it says whether the partner **Sourced the deal** or
only **Influenced an existing deal**. Commission builds up only on a sourced deal
that is won. Setting up partners, naming one on a deal, and approving their
commission or paying it are on [Partners and commission](partners.md).
