<!-- prose:plain -->
<!-- describes: frontend/src/components/listquery.tsx frontend/src/design-system/listviewmenu.tsx frontend/src/design-system/listtoolbar.tsx frontend/src/design-system/listsearch.tsx frontend/src/components/listqueryviews.ts frontend/src/components/bulkverbs.tsx frontend/src/features/lists frontend/src/components/savedviews.tsx frontend/src/components/savedviews.manage.tsx frontend/src/components/savedviews.state.ts frontend/src/lib/savedviews.queries.ts frontend/src/lib/viewnamerefusal.ts backend/internal/modules/collections backend/internal/modules/search/queryvocab.go backend/internal/compose/datatask_machineaddress.go frontend/src/features/contacts/contacts.tsx backend/internal/platform/auth/sharedwith.go frontend/src/components/recordlists.tsx frontend/src/components/filtervalue.tsx frontend/src/components/filtervalue.money.tsx frontend/src/components/filtervalue.number.tsx frontend/src/components/filtervalue.radius.tsx frontend/src/components/filtervalue.records.tsx frontend/src/components/filtersentence.ts frontend/src/components/filtersentence.names.ts frontend/src/components/filtersentence.values.ts frontend/src/components/listexplain.tsx frontend/src/components/listkindbadge.tsx frontend/src/lib/tagadmin.queries.ts frontend/src/components/addtoshortlist.tsx frontend/src/features/companies/companyrail.tsx frontend/src/features/companies/companies.list.tsx frontend/src/features/companies/companies.columns.tsx frontend/src/components/recordlist.tsx frontend/src/design-system/listgrid.marks.tsx frontend/src/components/rowsignal.tsx frontend/src/features/contacts/contactrail.tsx frontend/src/features/deals/dealaside.tsx frontend/src/features/deals/deals.listtools.tsx frontend/src/features/deals/deals.rangefilters.tsx frontend/src/features/deals/deal360/dealfilterchips.ts frontend/src/features/leads/leaddetails.tsx -->
# Lists, filters and views

The list screens in Margince are **Contacts**, **Companies**, **Leads**, **Deals** and **Projects** in the sidebar. How to create and edit a single record is in [Contacts, companies, leads, deals and projects](records.md) and [Leads, deals and projects](leads-deals-and-projects.md).

## How a list screen looks
Every Margince list screen has the same three rows. The header row holds the view tabs (**All**, **Mine**), the count ("200 contacts") and the create button; on a phone, drag the tabs. The toolbar row holds the **Search** box and one **View** button, and the rows sit under it. On **Deals** with several pipelines, a button before the search names the pipeline you see; press it to pick another. A table ends with the pages, **Previous**, **Next** and **Rows per page**; a board has **Load more** in each **Deals** column and one below **Leads**. Click a row to open the record.

A field with no value is never left blank in a list. A short line means the field is empty, and a grey bar means the value is still loading. A sign with a line through it means your role may not see the value. Hold the mouse over it to read "Hidden for your role". On **Companies**, that sign and small round pictures before a **Contacts** count mean colleagues hold contacts there that you cannot see. Press them to see who, and ask one of them for an introduction.

Other actions, such as **Import vCards** on **Contacts**, wait under **⋯** before the create button, which joins them on a narrow screen. After four saved views, the rest wait under **Views** at the end of the tabs. Except on a narrow screen, **Deals** and **Leads** have a **Board** / **Table** switch before **View**. On **Leads** and **Companies**, [quick filters](#what-are-quick-filters) sit under the toolbar. **Deals** keeps its filters on the toolbar instead: **Owner**, then **Filters**, which opens a panel with every filter, its quick filters at the top. The first filter you applied shows beside them, and **Clear** takes off every filter and the search.

**View** opens a panel: a small window on a computer, a sheet from the bottom on a phone. On a narrow screen, the **Board** / **Table** switch is at the top of it. Then comes one row for each setting: **Filters**, **Sort** and **Columns**. Each row shows its value now, and a dot when it differs from how the list opens (never for **Default order**). Press a row to open its step, and press the step's name at the top to go back. Next come **Show archived** and, except on a phone, **Compact**, which are On or Off.

**Save view** and **Manage views** are at the bottom. Each change applies at once. The address keeps the search, **Table** or **Board**, **Pipeline**, the filters, the sort and **Show archived**, so a copied link opens the same list. **Columns** and **Compact** stay out of the address.

The button shows how many filters apply, such as "2 filters". It shows a dot when the list no longer matches the view tab you picked. Filters you applied show as chips in one row under the search. Press a chip to change it, or press its **⋮** button and choose **Delete filter**. You add a filter in **View** → **Filters**, which lists every filter. A filter already applied opens on its value and ends with **Delete filter**.

| List | Search | Filters | Tabs | Table and board | Bulk actions |
|---|---|---|---|---|---|
| **Contacts** | name or job title, or exact email | Owner, Team, Tag | All, Mine, Shared with me | table only | Assign owner, Add or Remove tag, Create task, Add to Shortlist, Archive |
| **Companies** | name, legal name or industry, or exact domain | Owner, Team, **Company size**, Partner kinds, Relationship stage and Stage meaning (if you may see partners), Tag, Lifecycle, Relationship type, Activity | All, Mine, Customers, Prospects | table only | Assign owner, Add or Remove tag, Create task, Add to Shortlist, Archive |
| **Leads** | name, company name or job title, or exact email or LinkedIn URL | Status, Score, Response, Origin, Owner, Team, Tag, **Industry**, **Country**, **Company size** | Mine, All, Unassigned, and Overdue while a first-answer target is on | both | Assign, Disqualify |
| **Deals** | name or description | Owner, Team, Stage, Company, Tag, Close date, Total we bill over the whole contract, Currency, **Country**, Status, Stalled, Partner-sourced, Probability, Motion, Priority, Linked as, Source, Partner | All, Mine | both, opens on Board | Assign owner, Choose stage and Move, Add or Remove tag, Create task, Add to Shortlist, Archive |
| **Projects** | name or project key | Owner, Team, Phase | All, Delivering | table only | none |

**Response** on Leads shows only while a target for the first answer is turned on, and so does the **Overdue** tab. **Industry**, **Country** and **Company size** on Leads read the company the lead is linked to. A lead counts under its own typed **Industry** in three cases. It has no linked company, that company has no industry, or you cannot open that company. They show only if you may open companies. On Deals, **Total we bill over the whole contract** needs a main currency set, and **Linked as**, **Source** and **Partner** need something to pick.
## Searching and filtering a list
### How do I search a list?
To search a list in Margince, open the list in the sidebar (**Contacts**, **Companies**, **Leads**, **Deals** or **Projects**). Type in the **Search** box at the left of the toolbar.
1. Type part of a name. The list gets shorter as you type.
2. Or type a whole word of a job title (Contacts, Leads), company name (Leads), legal name or industry (Companies). A whole email address (Contacts, Leads), domain (Companies), LinkedIn URL (Leads) or project key (Projects) finds its record too.
3. Clear the box to see everything again.

Search also offers filters from the list’s filter options. Choose one to apply it and clear the text. It stays in the address and saved view, like a filter chosen through **View**. Arrow keys and Enter choose a filter. Enter with no choice keeps the text search; Escape closes the choices.

### How do I find a contact by email address?
To find a contact by email address in Margince, open **Contacts** in the sidebar and paste the whole address into the **Search** box. It matches the exact address, in capitals or not.
1. Type or paste the full address, such as `anna@example.com`. Part of an address does not match.
2. For a lead, do the same on **Leads**; for a company, type its domain on **Companies**.
The command palette (`⌘K` or `Ctrl+K`) finds a contact by its whole address too, and a company by its domain.
Also called: look up by email, search by email, who is this address, find a sender.

### How do I filter a list?
To filter a list in Margince, open the list and press **View** → **Filters**. Pick what to filter by, then pick the value. On **Deals**, press **Filters** on the toolbar instead: every step below happens in its panel, and **Owner** has its own button.
1. Press **View**, then **Filters**; **Search attributes** makes the list of choices shorter.
2. Pick a field, such as **Owner** or **Tag**, then a value, such as **You**.
3. The filter stands under the search as a chip ("Owner is You"). Add another from **View** → **Filters**.
4. Press the chip to change its value. Its **⋮** button, then **Delete filter**, takes it off.
A row must match every filter, and each filter holds one value.
Also called: narrow down, refine, facet, filter by.

### What are quick filters?
Quick filters are buttons in one row under the toolbar. Press one to apply its filters, and press it again to take them off. A pressed one shows a tick and has no chips, but **View** → **Filters** (on **Deals**, **Filters**) still lists its filters. On **Deals** they are **Closing this month**, **Overdue** (open, with an expected close before today) and **Stalled**, at the top of the **Filters** panel. On **Leads** they are **Hot** (a score of 80 or more), **New** and **Due soon**, and on **Companies** **Dormant**, **Partners** and **Unassigned**.
Also called: one-click filters, filter buttons.

### How do I clear all the filters on a list?
To clear the filters on a Margince list, delete each filter chip with its **⋮** button → **Delete filter**, and press each pressed quick filter again. Or press **All** in the view tabs. When nothing matches, the list says "No contacts match these filters." (or companies, leads, deals). It shows a **Clear filters** button, which removes every filter at once.
On the **Mine** tab, an empty list says "No contacts owned by you." with **Show all**, which removes only the owner filter.
When only a search narrows the list, it says "No contacts match “acme”." with **Clear search**.

A list with nothing in it yet says "No contacts yet." with a link that opens the form for the first one. The link is missing if your role cannot create that record. When a list cannot load, it says "Contacts did not load." with a reference for your administrator and a **Retry** button. If your role cannot read a list, it says "Your role cannot read contacts. An administrator can grant access." and shows no search, tabs or count.
Also called: reset filters, show everything again, remove filter.

### How do I see only my records, or the records I own?
To see only the records you own in Margince, open **Contacts**, **Companies** or **Leads** and press the **Mine** tab in the header row. **Deals** has it too. On **Projects**, press **View** → **Filters** → **Owner** → **You**.
1. The **Owner** filter lists **You**, then every active colleague by name, then **Unassigned**.
2. **Leads** opens on **Mine** for a user who sees only their own leads. It opens on **All** for one who can see the team's or everyone's.
Also called: my contacts, my deals, my accounts, assigned to me, owned by me.

### How do I see the contacts shared with me?
Open **Contacts** in the sidebar and press the **Shared with me** tab. It lists the contacts a colleague owns and shared with you or with a team you are in. A contact you own is never on it. A contact you keep access to after a merge is on it too. When there are none, the list says "No contacts shared with you."
Also called: contacts others shared, shared contacts, contacts I can see but do not own.

### How do I filter by a colleague's name?
To filter a list by one colleague in Margince, press **View** → **Filters** → **Owner** and pick the colleague; on **Deals**, press **Owner** on the toolbar. Every list with an owner has this filter: **Contacts**, **Companies**, **Leads**, **Deals** and **Projects**.
1. Type part of a name in the box at the top of the **Owner** values to make the list shorter.
2. For more than one colleague at once, use **Filters and views**: **New filter**, **Add condition**, **Owner**, then **is any of**.
Also called: records owned by a teammate, another user's deals, filter by sales rep.

### How do I filter by team?
To see the records owned by anyone on a team in Margince, press **View** → **Filters** → **Team** (on **Deals**, **Filters** → **Team**) and pick the team. It lists every team in your company, not only yours.
1. A team owns no record. **Team** shows the records whose owner is a member of that team.
2. **Team** and **Owner** do not combine. Picking a team takes the owner filter off, and picking an owner takes the team off.
3. Neither filter shows you a record you could not see before. They only make the list shorter.
4. On the **Deals** board, the stage totals cannot count by team or by **Unassigned**. While either filter is on, a column shows the total of the deals loaded so far.
Also called: my team's deals, accounts of a sales team, records owned by a team.

### How do I filter deals by company or stage?
To filter deals by company or stage in Margince, open **Deals**, press **Filters**, and pick **Company** or **Stage**. The filters there come in groups: **Pipeline**, **Ownership**, **Account** and **Origin**, and on the board **Activity** (Home's state and next action of each deal).
1. For **Company**, type part of the company's name and pick it.
2. For **Stage**, pick a stage of the pipeline shown. The pipeline button before the search decides which stages you can pick. Changing the pipeline clears the stage filter.
3. **Stalled** shows open deals with no activity for more than 60 days.
4. **Total we bill over the whole contract** takes a lowest or a highest amount, or both, in your main currency. An open deal in another currency counts at today's rate. A won or lost deal counts at the rate of the day it closed. A deal with no value, or with no rate for its currency, is left out.
5. **Currency** shows deals priced in one currency. **Country** shows deals whose company has its address there; a deal with no company is left out.
A company's own **Deals and projects** tab lists open deals first. Won deals follow, each with its closing day. Lost deals are not listed; the **Lost** figure links to them.
Also called: deals for a customer, deals for an account, deals in a stage.

### How do I filter contacts by company?
The **Contacts** list in Margince has no company filter. To see the contacts who work at a company, open the company from **Companies** and choose its **Contacts** tab.
You can sort the **Company** column on **Contacts**, so sorting by it groups contacts by their employer.
Also called: contacts at an account, everyone at a customer, staff of a client.

### How do I filter a list by tag?
To filter a list by tag in Margince, open **Contacts**, **Companies** or **Deals**, press **View** → **Filters** → **Tag** (on **Deals**, **Filters** → **Tag**), and pick the tag. One tag at a time: a second tag takes the place of the first. **Any tag** takes the filter off. To see every record with a tag across all record types, open the tag's own page. A record shows its tags under **Tags**; see [Tags](records.md#tags).
Also called: filter by label, show tagged records, segment by tag.

### Why are some contacts tagged `machine-address`?
Margince does not make a contact from an address that belongs to a sending system, such as `noreply@`, `receipts@` or `@bcc.hubspot.com`. A background task cleans up contacts made before that. A contact whose every address is technical is archived, even if someone edited it, and Undo brings it back. A contact that also has a real address stays and loses only the technical one. A contact on legal hold, or with a phone number or chat identity, is tagged `machine-address` for you to review.
Also called: contacts made from notification mail, automatic senders.

### How do I filter by date?
On **Deals**, use **Filters** → **Close date**, shown in the next question. The list screens have no other date filter, so sort them by date, or build a filter on **Filters and views**. Its date fields are **Created** (every type), **Last activity** (contacts, companies and deals), **Expected close** (deals) and date custom fields.
1. Press **New filter**, pick the record type, press **Add condition** and pick a date field.
2. Pick **is after**, **is on or after**, **is before** or **is on or before**. Give the value **On a date**, or as **Days ago** to count back from today.
Last activity is the date of the newest email, chat message, meeting, call or note. Notes an AI assistant wrote, tasks and newsletters do not change that date.
Also called: created this month, filter by created date, date range.

### How do I find deals closing this month?
To find deals closing in a time in Margince, open **Deals** and press **Filters** → **Close date**.
1. Pick **This fiscal quarter**, or type a **From** and a **Through** date and press **Apply**. One of the two dates is enough.
2. An open deal counts by its expected close, and a won or lost deal by the day it closed.
3. A view saved on **This fiscal quarter** moves on to the next quarter by itself.
To see the deals that close soonest, switch to **Table** and sort by **Expected close**. To see what a month or quarter will bring in, open **Analytics** → **Forecast** and pick the **Period**.
Also called: closing this quarter, filter by close date, deals due to close, expected close date.

## Sorting a list and choosing columns
### How do I sort a list, such as deals by value?
To sort deals by value in Margince, open **Deals**, switch to **Table**, and click the **Contract total** heading. Or press **View** → **Sort** and pick **Total we bill over the whole contract**. The biggest deal comes first. Deals in other currencies are compared in your base currency: a closed deal at the rate it closed at, an open one at today's rate. A deal whose currency has no rate yet comes last. Every list sorts the same way.
1. Click a column heading, or press **View** → **Sort** and pick it in the **Sort** step.
2. Click it again to switch between ascending and descending order.
3. The **Sort** row then names it, for example "Value", and the count line adds "sorted by Value". With the keyboard, the arrow keys move between the column headings and Enter sorts.
4. **Default order**, first in the **Sort** step, goes back to the order the list has when no sort is picked. The count line always says the order. **Contacts** and **Companies** open "newest first", and **Leads** opens "most urgent first". A list sorted by a column no row fills, such as **Last activity** on new projects, says "newest first" too.
Also called: order by, biggest deals first, sort by amount, sort A to Z, newest first.

### Which columns can I sort by?
The columns you can sort on each Margince list are:
- **Contacts**: Name, Email, Company, Signal, Owner, Created.
- **Companies**: Company, Contacts, Open deals, Signal, Owner, Lifecycle (from **Unknown** to **Disqualified**), Description, Website, Created.
- **Leads**: Name, Score, Status, Signal, Last activity, Origin, Owner, Created.
- **Deals**: Name, Company, Stage, Value, Expected close, Signal, Owner, **Referring partner**, Status.
- **Projects**: Project name, Company, Phase, Owner, Last activity.
**Owner** sorts by the owner's name, with unassigned records last. **Signal** sorts by the last activity, and on **Leads** by the day the next step is due. You cannot sort by **Phone**, **Tags**, **Relationship type**, **Industry**, **Employees** or **Last email**. You can still pick a hidden column under **View** → **Sort**.
Also called: sort options, order by column.

### How do I switch between the table and the board?
To switch between table and board in Margince, open **Deals** or **Leads** and press **Board** or **Table** before **View**. On a phone, press **View** and pick it at the top of the panel.
- **Deals** opens on **Board** on a computer: one column for each stage of the pipeline shown. On a phone it opens on **Table**. You drag a card to move the deal, or open its **…** menu and choose where it goes. See [The pipeline](the-pipeline.md).
- **Leads** opens on **Table**. Its **Board** has a column for each status, and you drag a card between New, Contacted and Engaged.
Filters and search still work on the board. When every match of a search is in a column off screen, the board names those columns and moves to the first one. Ticking many rows, **Columns**, **Compact** and **Save view** are on the table only.
Also called: kanban, pipeline view, list view, card view.

### How do I hide columns or make the table more compact?
To choose columns or row size in a Margince list, press **View** → **Columns**, or press **View** and then **Compact** (not on a phone). On record lists with two-line rows on a phone, **Columns** is offered on a computer only. See [What does a list show on a phone?](what-margince-is.md#what-does-a-list-show-on-a-phone).
1. Under **Columns**, untick a column to hide it; the name column always stays. On **Filters and views**, every field of the record type is here. Only the first six start ticked. On **Contacts**, **Tags** and **Created** start unticked, and on **Deals**, **Tags**, **Referring partner**, **Last email** and **Status** do. On **Companies**, **Lifecycle**, **Relationship type**, **Description**, **Tags**, **Website** and **Created** do. On **Leads**, **Last activity**, **Origin**, **Referred by partner** and **Tags** do.
2. Press **View**, then **Compact**, to turn smaller rows On or Off.
3. Drag the side of a column heading to make it wider or narrower. To move a column, drag the handle beside its name under **Columns**. With the keyboard, press ↑ or ↓ on the handle.
4. On a narrow table, **Created**, a deal's **Probability** and then **Owner** start unticked, so the table fits. Tick them to bring them back.
For each list, your browser keeps how wide each column is, their order, which are hidden and **Compact**. Hidden columns and **Compact** are not saved in a view. On **Mine** there is no **Owner** column, because every row is yours, nor on a list of unassigned records.
Also called: add column, remove column, reorder columns, change table layout.

### How do I show more rows per page?
To show more rows on a Margince list, pick **25 per page**, **50 per page** or **100 per page** under **Rows per page** at the bottom.
Use **Previous** and **Next**, or a page number, to move through the pages. The count at the top says how many there are ("200 contacts"), and the one by the page numbers says which rows show ("1-25 of 200"). The page numbers end with the last page, and a screen narrower than a computer's shows fewer of them, with arrows for **Previous** and **Next**. Where Margince does not have the full count, the count says "loaded" and the page numbers end with "…" until the last page is read.
Also called: page size, see all records, load more.

## Archived records on a list
### How do I see archived records?
To see archived records in Margince, open the list (**Contacts**, **Companies**, **Leads**, **Deals** or **Projects**) and press **View** → **Show archived**. Archived rows show with the live ones, with an **Archived** mark and an **Archived shown** chip under the search, until you press **Show archived** again. On **Leads**, disqualified and qualified leads are the archived ones, and the **Status** filter set to **Qualified** or **Disqualified** lists them without **Show archived**. An archived record opens read-only, and **Undo** on its archive entry in its history brings back a contact, company or deal. See [Contacts, companies, leads, deals and projects](records.md).
Also called: show deleted, find an archived contact, closed records, inactive.

## Views
A view in Margince is a tab in a list's header row that sets the list's filters and order in one press. Each list has its own views, such as **All** and **Mine**, and you can add your own with **Save view**. A saved view keeps the search text, the filters, the sort, **Show archived** and the rows per page. It does not keep hidden columns or **Compact**. A filter that the view tab you picked already names has no chip, and a search does not change the tab.

**Saved views are yours.** A view you save is private: colleagues do not see it, and you cannot see theirs. To give colleagues the same set of records, build the filter on **Filters and views** and save it as a **Live List**. You share that with a team or with everyone. See [Live Lists and Shortlists](#live-lists-and-shortlists).

### How do I save a view?
To save a view of a list in Margince, set the list up as you want it. Press **View**, then **Save view** at the bottom of the panel. Give it a **Name** and press **Save**.
1. Search, filter, sort or press **Show archived**. **Save view** shows once one of these differs from how the list opened.
2. Press **View** → **Save view** and, in **Save this view**, type a **Name**.
3. Press **Save**. The view becomes a new tab next to the others, and "View saved" shows.
On **Deals**, **Save view** is on the **Table** only, and the view also keeps the pipeline. Two views of one list cannot have the same name: Margince asks for another one. While the list is the same as one of your saved views, the panel offers no **Save view**.
Also called: save a filter, save a search, bookmark a list, smart list, saved list.

### How do I change a saved view?
To change a saved view in Margince, press its tab and change the search, the filters, the sort or **Show archived**. Then press **View** → **Update “{name}”** at the bottom of the panel, and the view opens with the changed list from then on. To keep the old view as well, press **Save as new view** beside it instead. If the view changed somewhere else since the list loaded, Margince saves nothing and says so. Open the list again and make the change again.
Also called: edit a saved view, update a view, replace a view.

### How do I open a saved view?
To open a saved view in Margince, open the list it was saved on. Press its tab in the header row, next to **All** and **Mine**. The list takes the saved filters, search, sort and **Show archived** at once. Every saved view also opens from its name on **Filters and views**. A view with conditions from **Filters and views** has a tab with an arrow on its list, and the tab opens it back there.
Also called: use my saved list, go back to my filter.

### How do I rename or delete a saved view?
To rename or delete a saved view in Margince, open its list and press **View** → **Manage views**. **Saved views** lists each view.
1. To rename one, choose **Rename** on its row, change the **Name** and press **Save**.
2. To delete one, choose **Delete** on its row, then **Delete view**. Its tab goes; the records it listed do not change.
**Manage views** shows once you have saved a view for that list.

You can also press **⋯** on the view's row on **Filters and views**. A view built there also has **⋯** next to its name once it is open. Choose **Rename**, or **Delete view** and then **Delete view** again to confirm. A name that another view of the same list has is refused, as in **Manage views**.
Also called: remove a saved view, edit a view, change a view's name.

### Can I share a saved view with my team?
Not the view itself: a saved view in Margince stays private to whoever saved it. To share the same filter, save it as a Live List.
1. On **Filters and views**, open your saved view and choose **Save as Live List** under **⋯** next to its name. For a new filter, press **Save** and choose **Live List** under **Keep it as**.
2. Give it a **Name**, and under **Who can find it** pick **A team** or **Everyone**.
3. Press **Save list**. Your colleagues find it in the library under **Shared with me**.
Each colleague sees only the records they could already see. Sharing a single record is not the same: see [Seats, roles and who can see what](seats-roles-and-access.md).
Also called: team view, shared list, share a filter, share a segment.

## Filters and views: detailed filters
**Filters and views** in the sidebar (under **Work**) is the Margince screen for a filter that a list's toolbar cannot build. That means many rules, "any of" instead of "all of", groups inside groups, custom fields, and a colleague other than you. Its filters cover **Contacts**, **Companies**, **Deals** and **Leads**. A filter runs again every time you look, so it always shows the matches of today.

The screen opens on the library of every saved view and list you can use, which you can narrow by search and by record type. A view saved on a list, **Projects** included, opens that list and says which, such as "Saved on the Contacts list". **Mine** holds your saved views and every list you own, whoever can find it. **Shared with me** holds the lists that someone else owns or that have no owner. With Lists off, one group, **Saved views**, holds your views. Each row shows its record type, **Kind** and **Who can find it**, and **Show archived** adds archived lists.

### How do I build a filter?
To build a detailed filter in Margince, open **Filters and views** in the sidebar. Press **New filter** and pick **Contacts**, **Companies**, **Deals** or **Leads**. With nothing saved yet, the record types show on the screen itself.
1. The new filter opens with two ways to start. Under **Build it condition by condition**, press **Add condition**.
2. Pick a field under **Select field**. Then pick how to compare (**is**, **is not**, **is any of**, **contains**…) and the value. A typed value ignores capitals, blanks before or after it, and marks such as the one in "Müller". So **is** "cto" finds "CTO", and **contains** "Muller" finds "Müller", as **Search** does.
3. Press **Add condition** for more. The **and** between conditions means all of them must match.
4. Press an **and** to switch that one word to **or**. Each word between two conditions switches by itself. **and** comes before **or**. So "A and B or C" matches A and B together, or C alone. Conditions joined by **and** sit in a box headed **All of these**.
5. **Add a group**, next to **Add condition**, puts a group inside the filter. At the top of a group, press **All of these** or **Any of these** to choose how its conditions match. Groups go at most 4 levels down.
6. Once a condition is full, the count ("12 contacts match") and **Matching records** show. They update as you go. Click a row to open the record, or press **Next** for more matches.
To change the record type, press **Contacts**, **Companies**, **Deals** or **Leads** at the top. With conditions in place it asks first, because a switch clears them.
Also called: advanced search, segment, query builder.

### How do I build a filter by describing it in plain words?
To build a filter from a sentence in Margince, open **Filters and views**, press **New filter** and pick the record type. Type the records you want under **Describe the contacts you want** (or companies, deals, leads). Then press **Propose conditions**.
1. The new conditions show in the builder as rows marked **Suggested**, and the count includes them.
2. Each is an ordinary condition: change its field, way to compare or value and it becomes yours.
3. Above them, **Keep all** makes every suggested row yours. **Replace my conditions** keeps only the proposal, when you had conditions of your own. **Undo** puts the filter back.
4. Anything the fields cannot say, such as "likely to buy", is listed under **Could not use** with the reason.
5. Check the match count, then save. Suggested rows are saved as plain conditions. Nothing is saved until you press **Save**.

Once the filter has conditions, the box folds under **Describe changes in plain words**.

This needs an AI model set up under **Settings** → **AI models**. The AI never gets your CRM records. It gets your sentence, the record type, the date of today, your language, and the fields you can filter on. That means names, types, ways to compare and picklist choices, with the custom field labels you may read. If you can read companies, it also gets what your own company sells and to whom, so it can read words like "our target market".
Also called: natural-language filter, AI filter, describe a segment.

### What can I filter on in Filters and views?
The fields on **Filters and views** in Margince are:
- **Contacts**: **Owner**, **Owner team**, **Tag** and custom fields.
- **Companies** add **Industry** (picked from the list of industries), **Size**, **Lifecycle**, **Relationship type**, **Domain**, and what the company runs (**Mail system**, **Hosting**, **Operated service**, **Technology**). The **Customers** tab on **Companies** shows companies at **Onboarding**, **Live** or **Customer**, as does the **Customers** choice of the **Lifecycle** filter. It and **Prospects** keep the sort you picked.
- **Deals** add **Pipeline**, **Stage**, **Company**, **Partner**, **Project**, **Status**, **Win probability**, **Company industry**, **Company size** and **Company lifecycle**.
Custom fields have a **Custom field** mark. Your own company is never in a company filter.
Also called: filter fields, which attributes can I filter.

### How do I save a filter from Filters and views?
To save a filter built on **Filters and views**, fill at least one condition and press **Save** at the bottom. **Save this filter** opens.
1. Type a **Name**. Under **Keep it as**, choose **Saved view** (only you can find it) or **Live List** (see [Live Lists and Shortlists](#live-lists-and-shortlists)).
2. Press **Save view** or **Save list**. A saved view opens as its own page, and a Live List opens the list's page.

To use a saved view again, press its name in the library. It opens and shows its conditions as a sentence. Press **Edit conditions**, change them, then press **Save changes**, or **Save as new view** to keep both. If the view changed somewhere else since you opened it, Margince saves nothing and offers **Reload view**. A view with conditions from here shows as a tab on its list, with an arrow, and that tab opens it here.
Also called: save a segment, keep an advanced search.

## Selecting several records
### How do I select several records at once?
To select many records in Margince, open **Contacts**, **Companies**, **Leads** or **Deals** as a **Table**. Tick the box at the start of each row. A bar saying "{count} selected" then takes the toolbar's place, with the actions for that list. A role that may only read a list sees no boxes. Archived rows, closed deals, and qualified and disqualified leads have no box, and pointing at its empty place says why. **Projects** have no way to tick many rows: change those one at a time.

The box in the name column's heading ticks every row on the page that has a box. Once one row is ticked, the bar ends with **Select all**, which ticks every record that matches the list. One change takes at most 500 records, so **Select all** stops at 500 and says so. On a long list it takes a moment, and the bar says how far it is, for example "Selecting 150 of 500…". **Esc** or the bar's **✕** unticks them all.
Also called: multi-select, bulk edit, mass update, select all.

### How do I reassign several contacts, companies or deals to a colleague?
To give many records a new owner at once in Margince, tick them on the **Contacts**, **Companies** or **Deals** table. Choose a colleague under **Choose owner** in the bar for many rows, and press **Assign owner**, which you can press once a colleague is chosen.
1. A window shows how many records will change and up to three examples. It names each record left as it is, with its reason. For example "No permission to change" or "Changed since the list loaded".
2. Press **Change owner**. A message says how many changed and how many were left as they were.
On **Leads**, pick the colleague, or **Unassigned**, under **Choose owner** and press **Assign owner**.
Also called: bulk reassign, hand over accounts, transfer deals, a colleague left, reassign all their contacts.

### What can I do to several records at once?
The bar for many rows on **Contacts**, **Companies** and **Deals** offers **Assign owner**. Under **More** are **Add tag**, **Remove tag**, **Create task**, **Add to Shortlist** and **Archive**. On **Deals** it also offers a stage move: pick an open stage under **Choose stage** and press **Move**. On **Leads** it offers **Assign owner**, and **Disqualify** under **More**, which asks for a **Reason** in its window. **Add to Shortlist** shows only when there is a Shortlist of that record type you may change. Every change first shows what it will do, and your own company is never archived.

A change of more than 10 records shows a "Large change" warning. On **Leads**, **Assign owner** and **Disqualify** ask first and name how many leads change, with the same warning above 10. You cannot win or lose many deals at once or change custom fields on many records at once. After a change, the message that says how many changed has an **Undo** button, which opens a window where **Undo change** puts it back. **Disqualify** has no bulk **Undo**. **Move** lists the deals it leaves alone first, and its **Undo** moves each deal back as a new move in the stage history.

Also called: bulk actions, mass archive, bulk disqualify.

### Can I tag several records at once?
Yes. To tag many records in Margince, tick them on the **Contacts**, **Companies** or **Deals** table. In the bar for many rows, press **More** → **Add tag** or **Remove tag**, and pick the tag.
1. A window shows how many records will change, and each record left as it is with its reason. For example "Already has this tag" or "No permission to change".
2. Press **Add tag** or **Remove tag** to confirm. **Undo** in the message takes the tag off only the records it just tagged.
To work with the tagged records after that, use **View** → **Filters** → **Tag** on the list.
Also called: bulk tag, mass tag, tag many contacts, label several deals at once.

### Can I create a task for several records at once?
Yes. Tick the records on the **Contacts**, **Companies** or **Deals** table and press **More** → **Create task** in the bar for many rows.
1. Fill in **What has to be done**, and if you want a **Due date** and an **Assignee**. Without an assignee the tasks are yours.
2. Press **Preview**, check the window, and press **Create tasks**. Each record gets its own task.
The message says how many were created, such as "5 tasks created.", and its **Undo** archives them. A task someone has completed or edited since is left as it is.
Also called: bulk task, follow up with many, mass follow-up.

## Live Lists and Shortlists
A list in Margince is a named set of one kind of record (contacts, companies, deals or leads) that you and your colleagues work from. There are two kinds. A **Live List** is a saved filter: its members are whatever matches the filter now. So records join it and leave it on their own as they change. A **Shortlist** is picked by hand: a record is on it because someone put it there, and it stays until someone takes it off.

Lists live on **Filters and views**. A list you own is under **Mine**, also when you share it. A list someone else owns is under **Shared with me**. It shows its kind, record type, how many members you can see and who can find it. A private list can be found by its owner and its steward. So its row reads **Only me**, **You and its steward**, **Its owner**, **Its steward** or **Its owner and steward**.

### How do I make a Live List?
To make a Live List in Margince, build its filter on **Filters and views** → **New filter**. Press **Save** and choose **Live List** under **Keep it as**.
1. Pick the record type and add conditions until **Matching records** shows the records you want.
2. Press **Save**, type a **Name**, choose **Live List** and choose **Who can find it**. **Purpose (optional)** says what it is for.
3. Press **Save list**. The list's own page opens.
Also called: dynamic list, smart list, saved segment, audience.

### How do I start a Shortlist?
To start a Shortlist in Margince, open **Filters and views** and press **New Shortlist** next to **New filter**.
1. Type a **Name**, pick the **Record type**, and if you like say **What it is for**. **Who can find it** starts on **A team**; pick **Only me** to keep it to yourself. If you are in no team, it starts on **Only me**, and you cannot pick **A team**.
2. Press **Create list**.
3. Add records from a record's page: press **Add to Shortlist** and pick the Shortlist (or **A new Shortlist…**).
Add a note under **Why (optional)** and press **Add**, and the message says "Added to" with the Shortlist's name. To add many records at once, tick them on the list screen. Pick the Shortlist under **Add to Shortlist** in the bar for many rows. On a contact, company, deal or lead page, **Lists** also holds **Add to Shortlist** and **All lists**.
Also called: static list, hand-picked list, target list, account list.

### Who can find a list?
Each list in Margince says **Who can find it**: **Only me**, **A team** (one of your teams, or all of the owner's teams) or **Everyone**. Change it with **Edit list** under **⋯** on the list's page. While you are in no team, a team list you own that names no team reaches only you and its steward. It then says **Only me**, or **You and its steward** if someone else looks after it.

Sharing a list shows nobody a record they could not already see. Each reader sees only the members they may see, and **Records** on the list's page says how many that is ("12 companies"). So two colleagues can see different numbers on the same list. A contact, company, deal or lead page shows the lists that record is on under **Lists**, again only those you can find.
Also called: share a list, list permissions, private list, team list.

### What is a list's steward?
The steward looks after a list. It is whoever made it, unless it was given to someone else. The steward can edit, archive and restore the list and change a Shortlist's members. So can anyone whose role sees every record, such as an admin. Everyone else who can find the list can read it.

When the steward leaves, the library shows **Needs a steward** on the list's row, and the list's page says "Nobody looks after this list". Someone whose role sees every record can press **Look after it** to become its steward.
Also called: list owner, who manages this list.

### Why is this record on the list, or not on it?
A Margince list's page shows why each member is there, in its own columns.
- On a Live List, each field the filter uses is a column with the member's value of today, such as "52 days ago". The first four are shown; **View** → **Columns** offers the rest. A value you may not see shows as **Hidden**.
- On a Shortlist, **Added by**, **Added on** and **Note** say who picked the record, when, and why.
To see why a contact or deal is not on a Live List, open its page. On a contact, open the **Research** tab; on a deal, press **Edit details**. In the **Lists** card there, pick the list in **Check a Live List**. It shows each clause of the filter as **Met**, **Not met** or **No value to judge**, with the record's value of today. A value you may not see shows as "Value hidden from you".

To take a contact or deal off a Shortlist, open the same **Lists** card and press **Take off the Shortlist** next to the list. It comes off at once. The toast "Taken off {name}" offers **Undo**. **Undo** puts the record back with its **Added by**, **Added on** and **Note**. To take many off, tick them on the list's page and use the bar for many rows.
Also called: why is this contact here, why is this record missing, list membership reason.

### How often does a Live List update?
A Live List's members are worked out again every time you open it, so the list itself is always up to date. Apart from that, Margince checks every Live List every 15 minutes and records who joined and who left. That record is what **What changed** and "since your last visit" show.
- **What changed** on the list's page says **Last checked** with the time of the last check. A new list says "Not checked yet" until its first check.
- The check takes the lists checked longest ago first, so with many lists one can wait longer than 15 minutes.
- A record that joins and leaves between two checks is not recorded.
- A Live List that matches more than 50,000 records is too large to compare. It still shows its members, but **What changed** says "It matched too many records to record who joined and left."
Also called: refresh a list, list sync, when does my list update.

### What changed on a list since my last visit?
Margince keeps a note of when you last opened each list. In the **Filters and views** library, a Live List that changed since then shows "+3 / −1": three joined, one left. On a Live List's page, "Since your visit on" and the date give the same counts. They name the newest three records that joined and that left as links ("+2 more" for the rest), and say how often the filter changed. Each member that joined since your visit has a **New** mark.

**What changed**, at the bottom of the list's page, is the full history, and each entry names its record as a link. It shows who was added or taken off: by hand, in a change to many rows, by an automation, or by archive or restore. A change to the list says what changed, and a changed filter shows before and after. **Joined** and **Left** entries are by **The 15-minute check**, and an agent, a connector or a system task is named as such. You see only the records you may see.
Also called: list history, list activity, who joined, who left, new members.

### How do I act on a list's members?
To change many members of a list at once in Margince, open the list. Tick the members you want, or tick one and press **Select all** in the bar under **Members**, and use that bar.
1. The bar offers **Assign owner**, **Add tag**, **Remove tag**, **Create task**, **Add to Shortlist** and, except for leads, **Archive**. On a Shortlist you may change, it also offers **Remove from this Shortlist**.
2. Every change shows a preview first: how many records will change and some examples. It names each record left as it is, with its reason. A change of more than 10 records shows a "Large change" warning you confirm.
3. The message after that has an **Undo** button.
One change takes at most 500 records, so **Select all** stops at 500 and says so. Act on them, then select the rest. **Export CSV** beside the list's name downloads the members you can see. **Exported** on the list's page says how many times the list was exported, and when.
Also called: bulk edit a list, reassign everyone on a list, export a list.

### What does "Uses a retired field" mean on a list?
A Live List's row in the library shows **Uses a retired field** when its filter names a custom field that has been archived. Its page says "This filter uses a retired field". The list still works on the values already stored, but nothing new is recorded in that field. Its steward should change the clause with **Edit filter** on the notice. Before you archive a custom field, Margince names the Live Lists that filter on it.

In the library, **Filter no longer works** means a field the filter names has changed, so the filter cannot run. The list's page says "This filter no longer works". Its steward fixes it the same way, with **Edit filter**. **Records unavailable** means the extension that added the list's records was removed. The list shows no members and cannot be exported, and its page says "These records are unavailable". It works again once the extension is back.

Also called: broken list, list warning, archived custom field, removed extension.

### How do I change a Live List's filter?
To change which records a Margince Live List holds, open the list and press **Edit filter**. Or press the edit button on its row in the library, which is named **Edit filter** with the list's name. Its conditions open with a notice that names the list.
1. Change, add or delete conditions; the match count updates as you go. **Discard changes** puts the list's filter back.
2. Press **Save to** and the list's name. The box names any automations that use the list. They act on the new filter from the next check. Press **Save filter**; the list's page opens.
3. From then on records join and leave by the new filter, and **What changed** records the edit.
If someone changed the list after you opened it, Margince says so and saves nothing. Open the list again and make the edit again. To keep a copy instead, press **Save as new view** at the bottom. Only whoever may change the list (see [What is a list's steward?](#what-is-a-lists-steward)) sees **Edit filter**; a Shortlist has no filter.
Also called: edit a list's criteria, change a segment, update a smart list.

### How do I rename, archive or restore a list?
To change a list in Margince, open it, press **⋯** beside its name and choose **Edit list**. Change the **Name**, **What it is for** and **Who can find it**, then press **Save**, and "List saved" shows. Only whoever may change the list (see [What is a list's steward?](#what-is-a-lists-steward)) sees **⋯**.
- **Archive list**, last under the same **⋯**, makes the list read-only at once, and the message offers **Undo**. Its members and history are kept, and **Restore** on the list's page brings it back.
- If an automation uses the list, archiving it names the automations first and offers no **Undo**. They pause, and restoring the list does not start them again.
Also called: delete a list, rename a list, change who can see a list.

### Can an automation act on a Live List?
Yes. **Settings** → **Automations** has these rules that watch a Live List:
- **Create a task when someone joins this list**: a task with your title for the colleague you choose.
- **Tell me when this list changes**: a notice to the colleague named under **Authorized by**.
- **Save matching records to a list**.
1. Pick the Live List to watch, and choose whether the rule acts when a record joins, leaves, or either. For the Shortlist rule, pick a Shortlist of the same record type. A record already on it stays as it is. The follow-up task is due in 2 days unless you change it.
2. The rule acts after the 15-minute check, once for each record you can see that joined or left.
3. When one check moves more than 100 records, the rule acts on none of them and pauses itself.

It also pauses when the list is archived, when its filter stops working, or when you can no longer find the list. A paused rule says why and stays paused until its owner starts it again. Restoring or fixing the list does not start it again. A rule cannot start again while its list is archived or its filter is broken. A follow-up task never names the list, because the list may be private.

The first check of a Live List sets its starting members and makes no work. The first check after a filter change also makes no work. New rules skip records changed by an import. To include them, choose **Also act on records changed by imports**. A rule set up before this choice was added keeps its old setting until you review it.
Also called: list trigger, when someone joins a list, list workflow.

### Why can I not find Lists?
If Margince says "Lists are switched off for this installation.", whoever runs your Margince has turned Lists off in its setup. Nothing is deleted: when Lists are turned back on, every list, member and history entry is there as before. Live Lists are not checked while Lists are off. So the first check after that records at once everyone who joined or left in the time between. Saved views and **Filters and views** keep working all the while.
Also called: lists missing, Live Lists not available.

## Exporting a list
### How do I export a list to CSV or Excel?
To export records from Margince, build a filter on **Filters and views**. Press **Export CSV** or **Export JSON** beside the count of **Matching records**. A Live List or Shortlist exports with **Export CSV** beside its name. The **Contacts**, **Companies**, **Deals** and **Leads** screens have no export button.
1. Open **Filters and views**, press **New filter** and pick **Contacts**, **Companies**, **Deals** or **Leads**.
2. Press **Add condition** and fill at least one condition. **Matching records** then shows, with **Export CSV** and **Export JSON** beside its count.
3. Press **Export CSV** (opens in Excel) or **Export JSON**. An opened saved view shows them in the same place.
Only records you can see are exported, each export is logged, and Data import takes the CSV back. See [What is kept, what is destroyed](retention-exports-and-deletion.md). To export a Live List or a Shortlist, open it and press **Export CSV** beside its name.
Also called: download a list, export to spreadsheet, extract contacts.
