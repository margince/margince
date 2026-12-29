<!-- prose:plain -->
<!-- describes: frontend/src/features/companies/contractform.tsx frontend/src/features/companies/contractlifecycle.tsx frontend/src/features/companies/contractrenewal.ts frontend/src/features/companies/companycontracts.tsx frontend/src/components/contractterms.tsx frontend/src/features/companies/companyfinance.tsx frontend/src/features/companies/companyoverdue.tsx frontend/src/features/settings/financesource.tsx frontend/src/features/settings/financematches.tsx frontend/src/features/companies/financematch.tsx backend/internal/modules/contracts backend/internal/modules/finance backend/internal/modules/deals/win_evidence.go -->
# Contracts and invoices

Contracts and invoices both live on a company's own page in Margince. The
**Contracts** panel on the **Documents** tab records the agreements you have
signed. The **Finance** tab mirrors what your accounting system has invoiced.

Contracts are entered by hand, one by one, by a user. Invoices are never
entered in Margince at all: they come only from your accounting system.

## Contracts

A contract in Margince carries a title, a contract number and the company. It
can also carry the deal and project it belongs to. Around that are the money, the
dates and the paper.

### How do I create a contract?
To create a contract in Margince, or upload a customer's signed contract document, open the company's **Documents** tab. Click **Add contract** in the **Contracts** panel, and drop the signed file on **Signed document**.
1. Open the company, choose **Documents**, then **Add contract**.
2. In **Record contract**, fill **Title** and **This value is** (both required).
   You may also fill **Currency**, **Value**, **Starts**, **Ends**, **Renews**, **Notice period (days)**, **Payment terms (days)** and **Signed**. **Currency** starts on your base currency; pick another and the value you typed stays the same.
3. Click **Record contract**.
A new contract starts as **Draft**; without the Create permission there is no button.
Also called: add an agreement, upload a signed contract.

### How do I attach a document the company already has to a contract?
To file a document that is already on the company, open the contract's edit form and choose **Attach existing document**. A signed PDF that arrived by mail is one such document. The list holds the company's documents that are not filed on any contract. Changing a contract's paper needs the right to edit that contract and to see its company.

A document that only said how it arrived (a mail attachment or **Other**) is filed as **SOW/Contract**. An offer or legal document keeps its category. A file you drop on **Signed document** is filed as **SOW/Contract** the same way.

### How do I make a contract active or change its status?
To change a contract's status in Margince, open the company's **Documents** tab and use the contract row's actions menu → **Change status**.
1. Open the actions menu on the contract's row. A screen reader names it **Actions for** and the contract's title, then its number or, without one, its start day. Two menus that would still read the same end in (1) and (2).
2. Choose **Change status**, pick the **New status** (Draft, Active, Expired or Canceled), and click **Change status**. When you pick Expired or Canceled, the form warns that the status is final.
A contract that is already Expired, Canceled or Superseded offers no status change, because those are final. Superseded cannot be chosen at all; renewing sets it.
Also called: activate a contract, mark a contract expired.

### How do I renew a contract?
To renew a contract in Margince, open the company's **Documents** tab and choose **Renew** from the actions menu on the contract's row.
1. The **Renew contract** form opens: "Creates a new contract with its own terms and marks this one superseded. Only the counterparty is kept."
2. Pick the **Deal** that won this term, or **No deal**.
3. Fill the new term (**Title**, value, dates) as for a new contract.
4. Click **Renew**. The old contract becomes **Superseded** and the new one starts as **Draft**.
A contract that is already superseded cannot be renewed again.
Also called: extend a contract, contract renewal.

### How do I cancel a contract?
To cancel a contract in Margince, open the company's **Documents** tab and choose **Cancel contract** from the actions menu on the contract's row.
1. The **Record cancellation** form opens: "The customer stays under contract until the effective date. This records notice and does not change the status."
2. Fill **Notice given** and **Takes effect** (both required).
3. Click **Record cancellation**.
The status does not change. When the term is over, set it to **Canceled** with **Change status**.
Also called: terminate a contract, give notice.

### How do I edit or archive a contract?
To edit a contract in Margince, open the company's **Documents** tab and choose **Edit** from the actions menu on the contract's row. Change the fields in **Edit contract** and click **Save changes**. To archive it, choose **Archive** from the same menu and confirm "Archive this contract?".
"“{title}” leaves the lists and the company totals. The record and its history are kept; nothing is deleted."

If the contract changed after you opened the form, Margince refuses the save: "This record changed after you opened it. Reload it to see the change, then make yours again." Close the form and open it again from the contract's row. Check the values, then make your change. **Renew**, **Change status** and **Cancel contract** work the same way.

Also called: correct a contract, remove a contract, delete a contract.

### The two value bases

A contract's value is either **the total for the whole term** or **12 months of
a contract with no end date**, and the record says which.

Contract values on different bases are **never added together**, because 36
months plus 12 months is not 48 months of anything.

Where a yearly figure is recorded, the contract form shows a **Monthly
equivalent** beside it. Margince works it out; you never type it. When the
monthly figure has to be rounded, it says so.

The company's **Contracts** panel and a project's **Contracts** card show each
contract's payment terms and yearly figure under its name. Both use the same
words, for example "Net 30" and "€10,000.00/year (approx. €833.33/month)". A contract
with neither shows no extra line.

### The dates

A contract carries four dates: starts, ends, renews, signed. An empty end date
means a contract with no end date, and the form says so.

The form explains these fields:

- **Notice period (days)**: "Notice period for a cancellation. The renewal
  warning fires before this deadline, not the renewal date."
- **Payment terms (days)**: "Days the customer has to pay. 0 means due on
  receipt; leave empty if no terms are agreed." Blank and zero are different
  answers.
- **Signed**: "Only when someone confirms the signature. Never taken from the
  deal’s close date."

### Status is never guessed from a date

A contract has five statuses: **Draft, Active, Expired, Canceled, Superseded.**

**A contract's status never changes by date.** A human makes every change. A
term whose end date has passed while nobody has changed the status reads "Term
ended, status pending". It does not switch to Expired by itself. An active
contract whose start date is in the future is not under contract yet, and it does
not read as ended.

On its own, the record shows whether the company is **under contract** as of
today, worked out from the dates. That reading can disagree with the status, and
both are shown. "The papers say active" and "the dates say we are covered" are
two different facts.

**Expired, Canceled and Superseded are final.** There is no way back out.
Superseded cannot be chosen at all: renewing sets it on the agreement it
replaces.

### What renewing changes
Renewing a contract creates the new contract and supersedes the old one in one
step. **The old contract keeps its terms.** Only its status changes to
Superseded, and its row reads "Replaced by" and the new contract's name. You may not be able to open the
company. Then the renewal still works and says what it did instead: "The renewal
keeps the same counterparty and records no deal."

### What a cancellation records
Recording a cancellation stores the date notice was given and the date it takes
effect. Nothing else changes; the status changes later, when somebody sets it.
The contract row shows it at once, as "Canceled, ends" and the date, with the notice
date, even when the term has not started yet. It no longer shows when the contract renews.

The form refuses three cases: "Enter both dates.";
"Cancellation cannot take effect before notice was given."; "Cancellation
cannot take effect after the term ends."

### What makes a contract count as a signed win
[The pipeline](the-pipeline.md) closes a deal without asking how it was won when
the deal has a signed contract. There is more to it than first appears, and all
of it must hold:

- the contract is not archived, and is past draft;
- it carries a **signed date**;
- it has a live attachment filed under **SOW/Contract** or **NDA/Legal**, in the
  **Current** or **Final** state.

A contract record with no paper on it does not clear the bar. When a win is
refused, the dialog names the first thing still missing. It is one of these:

- no contract on the deal;
- a contract still in draft;
- a contract with no signed date;
- a contract with no file;
- a file that is not filed as **SOW/Contract** or **NDA/Legal**, or has been replaced.

Superseded, expired and canceled contracts all still count. A deal won last year
stays won when the agreement later ends.

Margince offers no signing of its own, so this check does not show that anyone signed. It
checks the records, and the audit trail shows who entered what.

### Contracts and agents

An agent acting for you can read, record, edit and renew contracts as you can. It
asks you first before it cancels or archives one.

## Finance and invoices

The **Finance** tab on a company mirrors invoices from your accounting system.
**The Finance tab is read-only for invoices.** Nothing in Margince creates or
edits an invoice, and no permission can allow it. The one thing the tab writes
is a link to a customer, through **Match to a customer**. A customer in your accounting system
never becomes a company record either; Margince only reads from it. The tab is
missing while the company is a target, prospect or opportunity: an account
nobody has ever invoiced has no money to report.

To link a customer, you need permission to change integrations, which admin and ops users have.
Finance read access alone does not let you link. An agent acting for you can link one customer at
a time. Confirming several suggested matches at once is for you alone.

You need finance read access to see the tab. It shows only on a company that
you own or that someone shared with you, not on one a teammate owns. An admin
who reads every record sees it on every company. An invoice can carry
what someone is paid, so reading the company is not enough. The same rule decides who sees an
invoice or payment on Home, in the Worklist and in a merge review.

### How do I create an invoice?
You cannot create an invoice in Margince: it has no invoice form, no "New invoice" button and no invoicing API. Invoices exist only in your accounting system, and the company's **Finance** tab shows a read-only mirror of them.
To bill a customer, raise the invoice in your accounting system. It shows under **Recent invoices** on the **Finance** tab once it syncs, if an admin has linked its customer to the company.
Also called: bill a customer, raise an invoice, send an invoice, credit note.

### How do I connect my accounting system?
An admin connects it in **Settings → Integrations**, on the **Accounting source** card. Pick the source and press **Connect**. Margince checks that it can read the source before it saves anything.

The sources on offer are the add-ons your installation was built with. Margince itself ships only a demo source with made-up invoices. If the card reads "No accounting source installed", your installation has no add-on for your accounting system yet.

After the first sync, the card lists the source's customers. Press **Link** on each one and pick its company. A company can have more than one customer in the source. Margince never links them by itself, so a guess never puts money on the wrong company.

Above the list, **Suggested matches** pairs each unlinked customer with a company you can change. A pair shares a web domain, or the same name once a legal form like "GmbH" or "Ltd" is left off. Tick the pairs that are right and press **Link selected**. Up to 100 go at once, and if one is refused, none are linked. A company with no linked customer shows **Match to a customer** on its **Finance** tab, with the same suggestions for that company.

The sync runs every six hours. **Sync now** runs it sooner, and so does each **Link** or **Link selected**, so a linked company's invoices do not wait for the next one. Margince only reads from the source and never writes to it.
Until one is connected, the **Finance** card reads "No accounting system connected."
Also called: connect finance, link accounting, sync invoices, connect a ledger, bookkeeping integration, match customers.

### What the Finance tab shows
- **Net invoiced · 12 months**: issued, with credits taken off. It is called net
  invoiced and never "revenue", because the two are different figures.
- **Open balance**, and how much of it is **Overdue**, with the overdue share.
- **Payment behavior**: "Typically {days} days after due". It is measured from
  the **due** date to payment rather than from the invoice date. A small line
  chart shows the days late per paid invoice, oldest first.
- **Recent invoices**: number, issued and due dates, amount, status. When the
  accounting system has invoice files, the number is a link: select it to
  open that invoice's PDF in a new tab. Margince fetches it from the accounting
  system each time and keeps no copy.
- **Billing contacts**, read from your own records rather than from the
  accounting system.

Once a source is connected, the Finance card names where the figures came from
and when. It reads "From {provider} · synced {when}", or "From {provider} · not
yet synced" before its first sync. With no source connected it names none. For a
past customer the card is titled "Finance · historical".

### The overdue warning

When a company has overdue invoices, a warning stands at the top of its page,
over every tab. It reads, for example, "€12,400 overdue on 3 invoices" and
"The oldest is 41 days past due."

If your accounting system tells Margince how many payment reminders it has
sent, the warning adds that too: "Accounting has sent 3 reminders." It names
the highest count among the overdue invoices.

A disputed invoice still counts as **Open** on the **Finance** tab. It is left
out of the warning and of every overdue figure, its reminders too.

If the last sync is old or failed, the warning still shows the last figures.
It then reads "€12,400 was overdue on 3 invoices" and "As of the last
accounting sync on {date}." An invoice paid since then leaves the warning at
the next good sync. The payment line under **How it
stands** follows the same rule.

Everyone who may see finance figures sees the same warning, whoever owns the
deal. A role that may not see finance sees no warning and no amount. With no
accounting system connected there is no warning. Nobody can add one by hand.
A past customer gets no warning, because the overdue figure is left out for
them.

Also called: payment reminder, account on hold, credit stop.

### A blank is not zero

A figure that cannot be worked out is **left blank**. It is never shown as
zero. "€0 open" means no amount is left open. No figure means you
do not know.

The same goes for totals. If one invoice has no rate to change its currency,
the whole total is left blank instead of leaving that invoice out.

An invoice in another currency changes into the base currency at the rate on the
day it was issued. If that day has no rate yet, an admin can add older history in
**Settings → Company profile → Money → Currency rates**. The next sync then uses it.

### Connection states

| State | What it means |
|---|---|
| **No connection** | "No accounting system connected." |
| **Unmapped** | "Connected, but this company is not yet matched to a customer in the accounting system." |
| **Syncing** | "Waiting for the first sync with the accounting system." It runs every six hours, and an admin can start it sooner. |
| **Connected** | Working |
| **Stale** | Connected, but the last sync is old |
| **Error** | The sync failed |

### Invoice statuses

Invoice statuses in Margince are **Draft, Open, Partially paid, Paid, Overdue,
Disputed, Credited, Void.**

Margince works out **Overdue** against today rather than taking it from the
accounting system. So it is current even when the last sync is not. An invoice
still open on its due date is not overdue yet; it becomes overdue the day after.
