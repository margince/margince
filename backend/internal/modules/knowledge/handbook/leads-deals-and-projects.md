<!-- prose:plain -->
<!-- describes: frontend/src/components/relationships.tsx frontend/src/lib/relationshipcandidates.ts frontend/src/design-system/editablevalue.tsx frontend/src/design-system/fieldeditdialog.tsx frontend/src/components/railfield.tsx backend/internal/compose/leadworktasks.go frontend/src/features/leads frontend/src/features/deals frontend/src/features/projects backend/internal/modules/contacts/promoteexistingdeal.go backend/internal/compose/leadqualifydeal.go backend/internal/modules/contacts/leadstatus.go backend/internal/modules/contacts/leadreopen.go backend/internal/modules/contacts/leaddisqualify.go backend/internal/compose/csvundo.go backend/internal/modules/contacts/leadscore.go backend/internal/modules/contacts/leadcompanyfacts.go backend/internal/modules/deals/deal_create.go backend/internal/modules/deals/deal_update.go backend/internal/modules/deals/winbilling.go backend/internal/modules/deals/pipelinebilling.go backend/internal/modules/projects -->
# Leads, deals and projects

A lead is someone you may sell to. A deal is one opportunity with one company, and a project is work a deal may belong to. See [Records](records.md) for contacts, companies, archiving, undo, custom fields and tags.

## Leads

> "Leads are kept apart from Contacts. A lead becomes a contact only when you qualify it."

A lead needs no origin. Email and LinkedIn address are the fields used to find copies of one lead; a second live lead with the same email is refused.

### How do I create a lead?
To create a lead in Margince, open **Leads** in the sidebar and choose **New lead**.
1. Enter the **Full name** (required).
2. You may fill **Email**, **LinkedIn URL**, **Title**, **Company** and **Industry**. The company is free text.
3. Pick the **Owner** (required; **Unassigned** is one of the choices).
4. Pick the **Origin** if you know it: where the lead came from, such as a referral or an event. You may add an **Origin note**, such as the event name. Only the origin counts for the score, and a lead with none gets no points for it.
5. Pick **Referred by partner** if a partner sent the lead. The choice shows once a company is a partner, and only to a role that may see companies and partners.
6. Fill any custom fields, then choose **Create**.
Many leads at once come in through Settings → **Data import**.

### What if someone is already a contact?
Someone is either a lead or a contact, never both. Open a deal when an existing contact has a new opportunity.

When a new lead carries an email or LinkedIn profile already held by a contact, Margince creates no lead. When you enter it by hand, the form refuses it and offers **View existing record**, which opens the contact. The form says "A contact already has this email address or LinkedIn profile." If someone else owns the contact, that owner gets a task on it to review what arrived. A contact with no owner, or one you own, gets none.
### The ladder

An import over 60 days old with no activity can show **Dormant** without changing stage. New activity brings it back. Open **Dormant**, select leads and choose **More** → **Review archive**. Check the names and choose a reason. **Disqualify and archive** closes them and removes tags and shortlist memberships. Margince skips changed leads.

| What the screen says | What it means |
|---|---|
| **New** | Nothing has happened yet |
| **Contacted** | We reached out |
| **Engaged** | They answered, or a meeting is booked or held |
| **Qualified** | A contact now exists for this lead |
| **Disqualified** | Closed, with a reason |

Messages about failed delivery and out-of-office replies stay on the timeline. They earn no reply points. Home shows a failed delivery so you can check the address. An automatic reply leaves your own tasks in place.

Captured activity sets Contacted and Engaged automatically. An imported reply already older than 30 days, or a meeting the lead declined, does not set Engaged. You can also set them by hand; the record tells you which. You may move an open lead to any open step, forward or back, on its **Lead status** ladder. Press the status under the lead's name to open it. Margince itself only ever moves it forward.

**Overview** shows the next step, first touch, score, source and company. **Details** shows fit and engagement, and **History** opens the timeline. An **Engaged** lead with no reply or meeting reads **Not confirmed**. Your review shows whether the writer is a buyer or wants to sell or apply for a job. Choose **Review for a deal** to check a buyer’s request and decide whether to create a deal. The **Leads** table's **Assessment** column names what an open lead needs, such as **Review** or **Delivery failed**, and gives way first on a narrow window.

On the leads board, the **Qualified** and **Disqualified** columns follow the board's filters, both their counts and their cards. When a filter cannot be counted, such as a search or tags, the count is withheld and the column says why. An open column lists a page of matching leads, and **Load more** at its foot adds the next page. If the owner filter names someone whose figures you may not see, it says "No count for this owner’s leads. Only an administrator can let you measure them." If the counts or the leads fail to load, the board offers **Retry**.

### How do I qualify a lead or convert it into a deal?
To qualify a lead in Margince, open the lead and choose **Qualify**. The dialog offers deal choices.
1. Check the **Contact** preview: "Qualifying creates a new contact." or "Qualifying merges into the existing contact". A lead linked to a company you can open gives that contact a job link there. If that company has no industry, it gets the **Industry** typed on the lead. A company the qualifying creates gets that **Industry** too, and a new contact gets the lead's **LinkedIn URL**.
2. Pick **Add to an existing deal** to join an open deal at the employer. Pick **Open a new deal** for a new one. A new deal asks for **Pipeline**, **Stage**, **Deal name** and, if you like, **Amount**.
3. Read **Why** and add an **Evidence note (optional)**.
4. Choose **Qualify**, **Qualify and add to deal**, or **Qualify and open deal**.
**Qualify** is turned off until the lead has an email address and an open status.

Qualifying a lead records what started it: a reply that came in, a meeting booked, a meeting held, or your own call. A synced meeting nobody marked counts as booked. A reply or meeting counts only within the last 30 days, or the shorter time your team's reply speed sets. The **Why** line in the dialog is filled from that activity, or reads "Reason: qualified by you." when there is none. Mail you sent that had no reply **does not count**. A lead qualifies when they engage with you; importing it or writing to it is not enough.

Then one of two things happens, in a single step:
- If the lead's email matches a contact that exists, it **merges** into that
  contact. No copy is created.
- If not, a new contact is created.

Either way the lead's history and activities come with it, and the lead is marked qualified and archived. You can preview which of the two will happen before you confirm. The contact's company comes from the lead. Without a company link, the lead's work email domain decides, as for captured mail. The company holding that domain is linked, or a new one is created under the typed company name.

A personal address such as Gmail names no company. The dialog then offers **Add … as the employer**, which links or creates the company with the typed name. Left unticked, the contact gets no job link, and its page offers the typed name to link or create.

Margince does not qualify a lead on its own. Mail and chat stay on the lead, and a booking is filed there too.
A current reply, booking or held meeting gives the lead's owner a task to review qualification.
A lead keeps at most one open qualification task until you qualify or disqualify them.

This advice has no automatic deadline. Old imported mail creates no new task. A reply you already answered creates no new task. An open qualification task remains after you answer its source mail.

When you add or edit a contact with an email or LinkedIn profile held by a live lead, Margince asks whether to convert the lead. Nothing is written until you choose. An automatic import or enrichment does not make the second record.

A warning on that preview: the matching contact may be one you are not allowed to see. The preview then says "Qualifying merges into an existing contact you cannot see." and does not show you the contact. **No contact shown does not mean no match.**

The only open deal you can change at the employer starts selected. Choose **Qualify without a deal** to create no deal. When you pick one, the contact joins its team and the lead links to it. A deal that closes or moves to another company before you confirm is refused.

A deal opened in the same step takes the lead's owner and the contact's employer, when one exists. The amount is a whole number in the base currency of your installation.

### How do I reverse a qualification?
To reverse a lead qualification in Margince, open the qualified lead, choose **More**, then **Reverse qualification**.
1. Enter a **Reason (recorded in the audit trail)**. Without one the dialog says "Enter a reason first."
2. Choose **Reverse**.

The lead returns to **Engaged**. Activities since qualification stay on the contact’s timeline. Margince archives the contact it created unless other records depend on it. In that case it removes only the link to the lead.

You cannot reverse a merge into an existing contact or reverse a qualification while the contact is a stakeholder on a live deal. An existing contact keeps its history and values.

### How do I disqualify a lead?
To disqualify a lead in Margince, open the lead, choose **More actions**, then **Disqualify**.
1. In **Disqualify {name}?**, pick a **Reason** (required; without one it says "Choose a reason first.").
2. You may add a **Note (optional)**.
3. Choose **Disqualify**.
To disqualify several, tick them on the **Leads** list and choose **More** → **Disqualify** in the bulk bar. Pick a **Reason** in the window that opens, then press **Disqualify**. A message then says how many leads were disqualified, and the bar names any lead that was not. Leads have no archive action; disqualifying is how you close one.

Disqualifying archives the lead. It records a reason, from a list that administrators manage, and a note if you add one. You can still open the lead, but it becomes read-only: "Disqualified. This lead is read-only." Its overview says "Closed: {reason}. The record is kept as history." with your note under it.

### How do I reopen a disqualified lead?
To reopen a disqualified lead in Margince, open the lead, choose **More actions**, then **Reopen**, then **Reopen lead** in the **Reopen this lead?** dialog.
The lead goes back to the status it held before it was disqualified, and the reason is cleared. History and score are kept.

Its tags and Shortlists come back too. A tag or Shortlist archived since then stays off. The lead’s history then says how many, such as "Put back. 2 items could not come back with it." A lead disqualified on an older version of Margince may come back without them. If an import undo disqualified the lead, the **Tag for this import** does not come back.

Leads disqualified in bulk have no one-step undo: reopen them one at a time. Reopening needs the rights to edit and to close leads.
Also called: restore a lead, undo a disqualification.

### How do I edit a lead?
To edit a lead in Margince, open it from **Leads** and press **Edit** in a section of the details under its name. The sections are **About**, **Reach**, **People** and **More details**. Each **Edit** opens a dialog with only the fields of its section. On a phone, if the sections are closed, press **All details**, the arrow beside the name. There, **People** and **More details** are under **Details**.
1. Press **Edit** in the section, change the fields in the dialog, and press **Save**. Nothing in the dialog is stored until **Save**; **Cancel** or Esc closes without saving. To rename the lead, press the name at the top. Pressing the **Email** address starts a message.
2. **About** holds **Company**, **Title**, **Industry**, **Project** and **Product**, and **Full name** while the lead has none. **Reach** holds **Email** and **Phone**. **More details** holds **Salutation**, **Origin**, **Origin note**, **Referred by partner**, **Company routing key** and **Tags**. In the dialog, **Change Project**, **Change Product** and **Change Tags** close it and open a list of their own. A pick there saves at once.
3. The owner has its own control; see [How do I change a lead's owner?](#how-do-i-change-a-leads-owner). **Added by** shows how the row came into Margince, and Margince writes it.

On a lead with a linked company, **More details** holds that company's facts under **From {company}** and the lead's own under **Registration**. While none of those fields holds a value, **About** offers them instead. **LinkedIn URL** shows in **Reach** and cannot be changed on a lead. Status moves on the **Lead status** ladder; score moves with **Override score** and a reason. A closed lead is read-only.
Also called: update a lead, rename a lead, correct a prospect.

**Referred by partner** shows once a company is a partner, to a role that may see companies and partners. On a lead that names a partner, a role that may change partners then sees **Accept for partner**; see [Partners and commission](partners.md#what-does-activated-mean). The **Leads** table then offers a **Referred by partner** column under **View** → **Columns**. A lead that no one has accepted for its partner yet says **Awaiting acceptance** there.

### How do I change a lead's owner?
To change or set the owner of a lead in Margince, open the lead. Press **Edit** in the **People** section of its details. Search under **Search colleagues** and pick a colleague. The pick saves at once, with no **Save** button, and confirms "Assigned to {name}". Pick **Unassigned**, first in that list, to put the lead back in the queue.

To take an open lead with no owner, press **Keep it myself** at the top of its page. To hand it on, press **Assign to a colleague** beside it and pick one. Both show when your role may edit leads. If a colleague was first, the page says who has it now. The current owner is marked; picking them changes nothing.

For many leads, tick them on the **Leads** table and use **Choose owner** → **Assign owner**. The list starts with **Unassigned**, then you, then every colleague by name. A message says how many leads went to the new owner, or back to the queue. The new owner must be "an active colleague you may assign work to".
Also called: assign a lead, reassign a prospect, take a lead, claim a lead.

### How do I set which product a lead wants?
To name a lead's product in Margince, open the lead, press **Edit** in the **About** section, then **Change Product**. Pick it under **Search products**. The same list changes it later, and **Clear the product** there removes it. Product reports count the lead under that product.
Also called: lead product, the product a lead asks about.

### How do I see why a lead has its score?
Point at **Potential** on **Home** or in **Leads** to see the score out of 100 and its main reason. A title counts once. Only the strongest signal counts. Open **Score** and choose **{count} activities** to see what counted. Zero with **No signals** means no factor has counted yet.
Also called: lead score explained, why is this lead hot.

### Scoring
In **Leads**, choose `Inbound` for forms and referrals or `Outbound` for leads you wrote to first. An import with no origin or first message stays `Unclassified`. **My leads** follows the lead order on Home unless you choose a sort. There, a message or meeting you can see raises a quiet lead for 60 days. Buyer evidence you confirm raises it until you clear it.

`Inbound` shows the newest message first unless you choose a sort. When the same lead sends a form again, the lead moves back to the top. The date beside the name shows when they wrote or, if no message is visible, when the lead was added. Open the message to read it in your language when translation is available. In Worklist, a form with no task opens its details, with a link to the lead.

**Potential** shows the score from 0 to 100. You can override it by hand, but a reason is required. The override stops the score being updated until you clear it.

A title alone stays below 20. Fit and a message from the lead can bring the score up to 39. Messages both ways start at 40, a booked meeting at 50 and a meeting that took place at 55. More messages do not add points. The score stays put as time passes. Home uses dates to show what needs a reply.

Under **What did the buyer confirm?**, choose what you can show, give the reason and choose **Verified**. A request to talk starts at 60, a clear need at 80 and a decision to purchase with a next step agreed at 95. Fit can take that last score to 100. Clear the answer if it no longer holds.

An optional first-response target, **off by default**, runs 15 minutes to 7 days. When on, a lead that wrote to you by email or a website form shows as **On time**, **Due soon** or **Overdue**. That includes a lead you typed in, once such a message is linked to it. A lead without one, or one from a data import, gets no deadline. Mail from a data import does not count.

The time runs from the first message, and giving the lead to a colleague does not start it again. **Count business hours only** leaves out nights and days off, by the working hours of whoever hands the lead out, else of its owner. A day your company is closed for still counts. When the time is up, one reminder goes to the lead's owner. For a lead nobody has, it goes to everyone who hands it out and the **Backup for leads nobody has**. The lead stays **Overdue** until somebody replies.

## Deals

### What does Home tell me about a deal?

Home reviews your open deals and the deals at companies you own. A note about a colleague’s deal can explain what the buyer is waiting for. Check with the owner before you write to the buyer. Your own tasks stay on Home even when the deal is on hold.

Open the forecast beside a deal to see where it came from at the last review. The deal page shows the current forecast. A later edit can change it.

A deal is created on **Deals**, on a company page, on a project page, from the
command palette, or by qualifying a lead. How a deal then moves through stages, closes and reopens is on [The pipeline: how a deal moves](the-pipeline.md).

### How do I review a possible deal?
A deal suggestion names the buyer's company and shows the dated evidence behind it. Read the source before accepting it. A meeting, an invitation or a proposal you sent does not establish that someone wants your services.

Choose **Link to existing deal** when the request belongs to a deal already at that company. For a new deal, check the proposed details before creating a deal. Dismiss a suggestion with a reason when it should not become a deal.

Buying evidence without a proposal appears in **Input checks**. Open **Answer** to read the source, check who is buying, and choose a deal. You can create a deal there when you have permission, then save the answer to file the source on it. **Not relevant** and **Remind later** record your choice.

Old buying evidence carries its source date and a warning to check whether the buyer still wants it. The mailbox history date can exclude old promises from automatic work while leaving this evidence available for review.

### How do I create a deal?
To create a deal in Margince, open **Deals** in the sidebar and choose **New deal**.
1. Enter a **Deal name** (required).
2. Pick a **Currency** (required) and press a **Stage** (required; only open stages are offered).
   The form opens on your base currency. Type a code or a name, such as "dong", to find another. Each stage shows its usual win rate. The line under the stages says what that rate makes of the amount you typed.
3. You may fill **Company**, **Total we bill over the whole contract** and **Project** (offered once a company is chosen).
   For **Expected close**, pick a date. Or press **End of this month**, **End of next month** or **End of next quarter**.
   The **Owner** is you, marked "(you)", until you pick a colleague. **Acquisition source**, partner details and **Work starts on** wait under **More details**.
4. Choose **Create**. If a required field is empty, Create says so under it and takes you to the first one.
The currency is saved only when you also enter a value.
Also called: new opportunity, add a deal, open a deal.

### Where else can I start a new deal?
Apart from **Deals** → **New deal**, a new deal in Margince can be started from three other places.
- The command palette (⌘K or Ctrl+K): its **New deal** action opens the form.
- A company page: **New deal** on the **Deals and projects** tab. The company is filled in; **Deal name**, **Currency** and **Stage** are required.
- A project page: **New deal** on its deals card, which files the deal under that project and its company.
On a company or project page, the button is hidden when the pipeline has no open stage or the record is archived. A lead can also open a deal as it is qualified.
Also called: opportunity.

### How do I edit a deal?
To edit a deal in Margince, open it from **Deals** and press **Edit** in a section of the details under its name. The sections are **About**, **People** and **More details**. Each **Edit** opens a dialog with only the fields of its section. **More actions** → **Edit details** opens every field in one place. On a phone, if the sections are closed, press **All details**, the arrow beside the name. There, **People** and **More details** are under **Details**.
1. **More details** is folded, and its **Edit** is on its head. When it holds more than one group, open it and use that group's **Edit**.
2. Press **Edit** in the section, change the fields in the dialog, and press **Save**. Nothing in the dialog is stored until **Save**; **Cancel** or Esc closes without saving. To rename the deal, press the name at the top.

**About** holds **Total we bill over the whole contract**, **Currency**, **Expected close**, **Probability**, **Priority**, **Commercial motion**, **Wait until** and **Work starts on**. A closed deal offers neither **Expected close** nor **Probability**. **People** holds **Owner**, **Referring partner** and **Partner attribution**; **More details** holds **Acquisition source**, **Expected ARR** and **Tags**. In the dialog, **Change Tags** closes it and opens the tags in a panel of their own, where a change saves at once. **Company**, **Project** and custom fields change only in **Edit details**, where you press a value; the stage moves on the **Stage** ladder.
Also called: update an opportunity, rename a deal, change deal details.

### How do I change a deal's value or currency?
The **Total we bill over the whole contract** is our revenue before tax. For a referral, enter only our share. The client’s full cost can go in the description. **Work starts on** records the first day of the work. See [When billing is asked](deal-billing.md#when-does-margince-ask-for-a-deals-billing).

To change a deal's value or currency, press **Edit** in the **About** section of the deal's details, change them and choose **Save**.
Value and currency go together: a value with no currency is refused, and so is a currency with no value. A new currency keeps the figures as typed and converts nothing; to remove an open deal's price, empty **Total we bill over the whole contract**.
The recurring value may come from an accepted offer. Then the row reads **Expected ARR**, "comes from the accepted offer and is not edited here"; accepting another offer replaces it.
Also called: change the amount, update deal size, switch to dollars.

### How do I change a deal's expected close date?
To change when a deal is expected to close, open the deal and press **Edit** in the **About** section of its details. Pick the date under **Expected close** and press **Save**. On a closed deal, use **More actions** → **Edit details** and press **Expected close**. On the **Board** view, an open deal's card has **Change close date** in its **…** menu.

An open deal cannot get a date in the past: "an open deal cannot claim a close date in the past; pick today or later". A closed deal keeps its dates open to edits, past ones included.
To hold a deal until a date without moving its close date, set **Wait until** instead. The card at the top of the deal's **Overview** reads **On hold** until that day, and **Follow-up overdue** from that day on.
Also called: push the close date, change closing date, slip a deal.

### Why did Margince change or question a close date?
Each night Margince may estimate a missing or overdue date from how long won deals spent in each stage. An estimate is marked as not confirmed, and it stays out of **Likely** until you press **Save** on a date.
Margince never shortens a date that you typed or the buyer named, however far ahead it is. It changes only its own estimate, when that estimate lies further ahead than the days a silent deal may stay open (120 unless your company changed it). **Undo** puts the old date back, and Margince does not make that change again.
When an estimate runs out and the customer has not written, called or met you since, or has since said no, Margince does not estimate a second date. It asks the deal's owner once, and a new owner once more, naming the date that passed. Set the date the customer agreed to, or close the deal.
Also called: estimated close date, unconfirmed date, close date in 2029, missed estimate.

### How do I change a deal's company or project?
To change the company or project of a deal in Margince, open the deal and choose **More actions** → **Edit details**, then press **Company**. Pick the **Company**, then a **Project** of that company, and choose **Save**.
A deal and its project must belong to the same company. The **Project** field offers only that company's projects, and empties when you change the company.

**New project…** creates one on the chosen company; without a company it says "Select the deal’s company first. A project belongs to a company."
Margince refuses to move a deal to another company while contracts filed on it name the old company. Move or end those contracts first, then change the company.
Also called: move a deal to another account, attach a deal to a project.

### How do I change the owner of a deal?
To reassign a deal to a colleague in Margince, open the deal and press **Edit** in the **People** section of its details. Pick the colleague in the dialog and press **Save**. On the **Board** view, open the card's **…** menu, choose **Change owner** and pick the colleague; that pick saves at once.

To reassign many, switch **Deals** to **Table** and tick them. Use **Choose owner** → **Assign owner** in the bulk bar, then **Change owner**.
The new owner must be "an active colleague you may assign work to". That is any active colleague on a full seat, not an agent, even one whose records you cannot change. You may reassign only a deal you may change, or one with no owner.
Also called: hand over a deal, change deal owner, transfer an opportunity.

### Can I edit a closed or archived deal?
A won or lost deal in Margince can still be edited: only its **Stage** ladder and its **Probability** are locked until you reopen it. Changing a closed deal's value or currency fixes its exchange rate again, and its price stays until you reopen it.
An archived deal cannot be edited: "This deal is archived and takes no changes." Without edit rights you see "You can log activity and add tasks. Changing this deal needs its owner to share it."
Also called: change a won deal, fix a lost deal.

### How do I add a contact to a deal?
To add a contact to a deal in Margince as a stakeholder, open the deal. Choose **Add stakeholder** in its **Committee** card on the **Contacts** tab.
1. Open **Contact** to see people at the deal's company who are not on the deal yet. Type part of a name, a company or both to search all contacts. People at the deal's company come first. Pick an existing contact.
2. You may type a **Role**, such as economic buyer, and a **Started** date.
3. Choose **Create**.
Anyone who may edit the deal changes a contact from their row in the **Committee** card. Point at the row to see **Edit stakeholder** and **Take … off the deal** (the ✕). Taking a contact off asks you to confirm in **Remove stakeholder?**, and there is no undo. A contact with several roles shows once, with an Edit and a Remove for each role. An **End** date ends that role; a contact with no other role then leaves the card and its count.

Their **Deals** tab still lists the deal, marked **No longer on this deal**. With too few contacts engaged, the card asks for another; an admin sets that limit under **Metric definitions**. From a contact's **Deals** tab, **Add to a deal** does the same from the other end. Select the search field to see open deals at their current employers. Typing searches open deals, with employer deals first and each deal's company shown; a deal you can only view shows why you cannot pick it.
Also called: add a stakeholder, add a decision maker, link a contact to an opportunity.

### Why did Margince add someone to my deal?
Margince adds a contact or a colleague to an open deal when the deal's own records name them. That is a contact at the deal's company on a filed call, meeting or mail, or one its description or 100 newest activities name in full. A colleague who took part in, is assigned or is named in such an activity, even a chat summary, gets the **On the deal** responsibility. Anyone Margince added has a ✦ in the **Committee** card; the ✕ on their row removes only what Margince added, and it never comes back.

It never creates a contact, never guesses between two contacts with the same name, and leaves private activities out. When you hand over a colleague who left, their label ends and the box lists each record that could not move.
Also called: auto-added stakeholder, who added this contact, contacts added automatically.

### Can I move a deal to another pipeline?
No. A deal in Margince stays in the pipeline it was created in, and its stage can only move within that pipeline. The **Pipeline** picker on **Deals** only chooses which pipeline you are looking at. To move the business to another pipeline, create a new deal there and archive the old one.
Also called: change a deal's pipeline, switch pipeline.

### Can I set the win probability of one deal?
Yes. Press **Edit** in the **About** section of the deal's details, and enter a number from 0 to 100 under **Probability**. Leave it empty to use the stage's probability again (**Settings → Deals**, **Win probability**). Moving the deal to another stage also sets it back to that stage's. The ⓘ beside the figure says how it was made ([how it is set](forecast-learning.md)).
Also called: deal probability, likelihood, confidence, why this probability.

## Projects

A **project** is one body of work for one or more companies. It holds the
deals, contracts, tasks and mail of that work. It can outlive a won deal: the work goes on until you close the project.

You create a project while you are still selling, not after you win.

### How do I create a project?
To create a project in Margince, open **Projects** in the sidebar and choose **New project**.
1. Enter the **Project name** (required).
2. Pick the **Company** (required): the client the work is for.
3. Pick the **Owner**. You are picked first; you may pick a colleague instead.
4. You may add a **Description** and a **Target end**.
5. Under **Key**, Margince shows the key it suggests from the name. Leave it empty to use that key, or type your own.
6. The **Starting phase** is **Initiative**. You may pick **Pursuing** or **Delivering** instead. A new project cannot start closed.
7. Under **Deal**, you may pick an open deal of the company that has no project yet. The deal then belongs to the new project.
8. Fill any custom fields, then choose **Create**.
The owner must be "an active colleague you may assign work to", the same rule as **Assign to a colleague**. Linking a deal needs the right to edit that deal. Read-only seats cannot create projects.
Also called: start a new project for a client, new engagement.

### Can I create a project from a company page or a deal?
To create a project from a company page in Margince, open its **Deals and projects** tab and choose **New project** in the **Projects** panel. Enter a **Project name**, pick the **Owner** and choose **Create**.
The project is created on that company. An archived company has no **New project**.

You can also start one while creating a deal. On **Deals** → **New deal**, choose the **Company**, then under **Project** pick **New project…**. Enter a **Project name** and pick the **Project owner**.
The project is created on the deal's company.
Also called: add a project to a client.

### What is on a project page?
A project page in Margince brings together everything filed under the work. Its phase and key are beside the name, with **Log** and **More actions** in the header. **More actions** holds **Add task**, **Edit project**, **Share**, **Assign to a colleague**, **Companies and contacts**, **Record reading**, **Full history** and **Archive project**. **Correct reading** joins them once a reading stands. Press the phase under the name to open the **Phase** ladder, with the days spent in each phase and the move to another.

The top card shows the delivery rating a colleague or the health check recorded, or else the schedule the dates and tasks support. With neither, it names the phase and how long the project has been in it. Under that line is the next step: the soonest open task with its own buttons and **Snooze**, or **Rate delivery** while nobody has rated it. The figures are **Planned end**, **Overdue tasks**, **They last wrote** and **Won deal value**. With no planned end, open task or won value to show, **Time used**, **Open tasks** or **Deals** takes that place. **Breakdown** holds the readings **Open tasks**, **Time used** and **Deals**, and **Undo the AI reading** when the health check wrote the rating.

Under it come the **Deals** card with **New deal**, and **Open tasks**: the open tasks filed under the project, soonest due first. A late one shows how many days late it is, or **Overdue** until a full day has passed. With none open, the card is not shown, unless you may not see the tasks. Beside them are **Contracts**, **Team chat** when chats are linked, and **Phase history**. The details under the name hold **About**, **People** and **More details**. The dated timeline opens at the top of **More actions** → **Full history**.

The project's **Companies**, **Responsibilities** and **Stakeholders** open from **More actions** → **Companies and contacts**. **Phase history** records every phase move, with who made it and the reason. A move an AI agent made names the colleague it worked for and the tool, as in "Anna Weber, via Claude, moved it". If nobody recorded who made a move, Phase history says so; it is never shown as **System**.

**Documents**, on the **Contracts** card, lists the files uploaded to the project and the files attached to the notes, calls and meetings filed under it. Its **Add document** uploads one. Files attached to the project's deals stay on the deals.

### Does a note on a deal show on its project?
Yes. In Margince, what you log on a deal, or relink onto it, also goes under the deal's project, unless you pick a project yourself. Deals of two projects, or a deal with no project, add none. A note an AI agent or Margince itself logs stays on the deal only. Take the note off the deal, and the project goes too; moving the deal later moves no older note.

### How do I edit or rename a project?
To rename a project in Margince, open it from **Projects**, press its name at the top, type the new name and press **Save**. To edit the rest, choose **More actions** → **Edit project**, change the fields and choose **Save**.
You can change **Project name** (required), **Owner**, **Description**, **Target end** and custom fields. It confirms "“{name}” saved". Emptying **Description** or **Target end** clears it. For only **Target end** or **Description**, press **Edit** in **About** in the project's **Details** panel; for **Owner**, in **Ownership**.

The company is not in this form: add or take off companies under **More actions** → **Companies and contacts**. The phase moves on the **Phase** ladder. An archived project takes no changes.
Also called: update a project, change the project's end date.

### How do I change a project's owner?
To reassign a project in Margince, open it and choose **More actions** → **Assign to a colleague**. Pick a colleague from the list, or search under **Search colleagues** first. The pick saves at once, with no **Assign** button, and confirms "Assigned to {name}".
**Edit project** also has **Owner**, which lists the colleagues you may assign to, then **Unassigned**, which releases the project. A project cannot be claimed, so only a role that edits every project or someone it is shared with at **Write** can assign one.
Also called: hand over a project, change project lead, transfer a project, release a project.

### How do I add or remove a company on a project?
To add a company to a project in Margince, open the project and choose **More actions** → **Companies and contacts**, then **Attach company** under **Companies**. Search under **Search companies by name** and pick the company. Pick its role under **As** (**Customer**, **Partner** or **Subcontractor**), then choose **Attach company**.

To take one off, open **More actions** → **Companies and contacts** in the same way. On the company's card, choose **Remove**, then **Remove company** in "Remove company from project?". The only company on a project has no **Remove**. A company that still has deals on the project is refused until those deals move to another project or are archived.
Also called: add a partner to a project, link a client to a project.

### How do I move a project to another phase or close it?
To move a project in Margince, open it, press the phase under its name and click **Initiative**, **Pursuing** or **Delivering**. To close it, click **Close project** on the same ladder.
In **Move to {phase}**, add a **Reason** and choose **Move**. In **Close project** the button is **Close project**, and the reason is required: "A closed project needs a reason."
Click another phase on a closed project to reopen it.
Also called: close a project, finish delivery, reopen a project.

### How do I start delivery when a deal is won?
To start delivery on a won deal in Margince, open the deal and press **Start delivery** in the box on its page.
The box appears when the deal is won, names no project, and its company has one live project. It reads "This deal is won and names no project. Attach it to {project} and move the project into delivery?"

Pressing it opens a review of the project owner, target date, open promises and missing information. An existing project channel stays linked; if there is none, the deal channel carries into the project. You can manage the project channel before confirming. When automatic CRM posts are enabled, the review also checks the channel audience and shows the content to be sent. A channel that only sends updates to CRM does not need this check, and starting delivery does not turn automatic posts on.

Confirm with **Start delivery** to attach the deal, move the project to **Delivering** and open it.
A deal already on a project needs nothing: winning it moves an Initiative or Pursuing project to Delivering by itself. Also called: hand over to delivery, kick off the project.

### Phases

A project has four fixed phases: **Initiative → Pursuing → Delivering →
Closed.**

A project can move either way, so a closed project can be reopened. Only
closing needs a reason. You cannot set the phase by editing the project; you move it on the **Phase** ladder.

**A won deal moves its project to Delivering**, but only from Initiative or
Pursuing. A project already in delivery stays where it is, and a win never reopens a closed project. Only a human can reopen one.

Every phase move is recorded, including the automatic one. That one is put under the name of the colleague whose action caused it, and names the deal, as in "Deal Wendt renewal won". When you win the deal, the dialog says so first: "This also moves {project} to Delivering."

### The key

Every project has a short key. You choose it when you create the project, or
keep the one Margince suggests from the name. It never changes after that.

A name of several words gives its first letters, and a single word gives its
first eight letters. When a live project already uses those letters, the next
one gets a number: `NER`, then `NER-2`. Margince refuses, with a reason, a
word of a colleague's name, a word such as `FWD` or `URGENT`, and the key of
another live project.

The key is what files email on its own. Any subject carrying it **in square
brackets** goes under that project. See [Capture](capture.md). Two live
projects never share a key. Archiving a project frees its key.

### How do I choose a good project key?
To get a project key you can read in Margince, type a short one under **Key** on **New project**, such as `NORD`.
If you leave **Key** empty, the key comes from the name. Lead with the customer, then the work: "Nordwind ERP rollout" gives `NER`, while "ERP rollout" gives `ER`, which names nobody.

A name that opens with numbers drops them, and a name with too few letters falls back to `PRJ`. Renaming a project keeps its key; to get a different one, archive the project and create it again. Also called: project code, project number, ticket prefix.

### How do I get a customer's emails filed under a project?
To have a customer's emails filed under a project in Margince, get the project's key in square brackets into the subject, such as `[NER]`.
Send from the deal or project, or pick the project in the composer. Margince then puts the tag at the start of your subject, and a reply that keeps the subject brings the answer in.
Ask the customer in your first mail to keep `[NER]` in the subject. See [Capture](capture.md) for every filing rule. Also called: email not on the project, project reference in email.

### Companies and stakeholders

A project always has at least one company, so the only one has no **Remove**. A company with deals still on the project cannot be removed either: "This company still has 1 deal on the project. Move it to another project or archive it before you take the company off."

Companies on a project can be a customer, partner or subcontractor. These are labels only; a project can have several customers or none.

Stakeholder roles: champion, economic buyer, blocker, influencer, end user, sponsor, project lead, delivery lead, subject-matter expert.

You can add someone from either end. The project's own Stakeholders card adds, removes and changes roles, and so does the contact's page. The contact page offers the five delivery roles; the project card offers them all. The card goes read-only when the project is archived, or when your role does not allow adding stakeholders.

### How do I add a stakeholder to a project?
To add a contact to a project in Margince, open the project, choose **More actions** → **Companies and contacts**, then **Add stakeholder** under **Stakeholders**.
1. Search under **Search contacts by name** and pick the contact.
2. Pick the **Role**: one of those listed above.
3. Choose **Add**. A contact already on the project takes the new role instead: one role per contact.
To take someone off, choose **Remove** on the row, then **Remove** in the **Remove stakeholder?** dialog. Their activity stays where it is.
Also called: add a sponsor, add a project lead, add someone to a project team.

### Who may do what
Project permissions by role:

| Role | Create | Read | Edit and move phase | Archive |
|---|---|---|---|---|
| User | yes | yes | yes | **no** |
| Team Lead | yes | yes | yes | yes |
| Management | yes | yes | yes | yes |
| Admin / Ops | yes | yes | yes | yes |
| Read-only | no | yes | no | no |

Archiving a project is final from the app: "Archiving removes this project from the active list and frees its key. This cannot be undone here." It does not archive the deals or activities under it: the project goes, the history stays.
Turn on **Show archived** on the list to open it again. Its page shows its history and says "This project is archived and takes no changes."
