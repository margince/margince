<!-- prose:plain -->
<!-- describes: backend/internal/compose/erasuremanualreview.go backend/internal/compose/privacyreview frontend/src/features/privacy frontend/src/features/contacts/consent.tsx frontend/src/features/contacts/confirmdetailsaction.tsx frontend/src/components/controllermail.tsx frontend/src/features/lists/filterexport.tsx frontend/src/features/import/import.result.tsx backend/internal/modules/privacy backend/internal/modules/consent backend/internal/modules/collections/exportsource.go backend/internal/compose/export.go -->
# What is kept, what is destroyed

What Margince keeps, for how long, what a delete destroys, and how you get data in and out. Read it before you promise anything to a customer or to someone who checks your records.

## The main rule: deleting in Margince archives

**In Margince, removing a record never destroys it.** That holds for a contact, company, deal, lead or project. To remove is to archive: the record leaves the live lists, becomes read-only, and is still stored, with its history and audit trail. Margince has no delete button for records. Data is destroyed in only two ways: a retention rule whose action is anonymize or erase, and an erasure request that has been carried out. Files and knowledge documents are the exception: you can delete those for good.

## Getting data out, getting data in, and removing records

### How do I export my data from Margince?
To export or download records from Margince (for example all your contacts), open **Filters and views** in the sidebar. Build a filter, then press **Export CSV** or **Export JSON** beside the count of **Matching records**.
1. Open **Filters and views**.
2. Press **New filter** and pick the record type.
3. Press **Add condition** and fill it.
4. Press **Export CSV** or **Export JSON** beside the count of **Matching records**. The file downloads.
The export holds only records you can see, and every export is written to the audit log. Agents cannot export.
A deals CSV has a **close_date_provisional** column. It reads **true** where the close date is an estimate nobody confirmed.
Also called: download, get my data out, backup, extract to Excel or spreadsheet.

### How do I get all of my company's data out of Margince?
Margince has an export of the whole company: a ZIP with one CSV for each record type, plus files that describe how records link. The app has no button for it yet. Ask whoever runs your Margince to download it for you. Only an admin or ops user can have it made, agents cannot, and it holds only what that user can see. Every download goes into the audit log. For daily exports use **Filters and views** → **New filter** → … → **Export CSV** beside the count.

Also called: full export, data handover, migrate away, leave Margince.

### How do I import contacts from a spreadsheet?
To import contacts, companies or leads, save them as CSV files, or as a ZIP of CSV files, and open **Settings → Data import**.
1. Drop the file on **Upload your data**, or fill in the file from **Download template** first.
2. On **Check your files**, check **Import as** for each file, then choose **Next: map {count} files**.
3. In **Map columns**, pick a **Field** for each column on each tab, or **Do not import**.
4. Choose **Run test**, read the **Test run**, then choose **Import {count} rows**.
5. **Importing** shows each file as it goes, and **Result** shows what was written.
Only an admin or ops user can import. Nothing is written before you confirm. [Importing data](importing-data.md) has the rest. It says what a second upload of the same file does.
Also called: upload a CSV, bulk import, Excel import, import a ZIP.

### How do I undo an import?
To undo an import in Margince, open **Settings → Data import** and choose **Undo** beside it in **Recent imports**, or **Undo this import** on its result.
Undo goes in reverse order: activities first, then deals, leads, contacts and companies. It archives the records that import created (a lead is disqualified), unless someone edited them since. A deal edited after the import stays. Those are listed under "Left in place by the undo:" by name.

Records the import only updated keep their new values. New tags stay, because they may be in use. If the undo stops part of the way, choose **Continue undo**. When done it says **Import undone**.

Also called: reverse an import, roll back an upload.

### How do I delete a contact permanently?
Margince has no delete button for a contact: **More actions → Archive** hides it but keeps it. To destroy a contact's data for good, an admin fulfills an **erasure** request in **Settings → Privacy and retention → Requests → Privacy** (see below). Companies, deals, leads and projects have no delete button either; an erasure request always names a contact. A lead's data is destroyed only by the **Leads that never converted** rule (when set to anonymize), or with the contact it belongs to. A deal is only archived, never destroyed. Companies and projects have no retention rule at all.

Also called: remove a contact, hard delete, purge, wipe.

### How do I handle a GDPR erasure request?
To erase a contact on request, an admin opens **Settings → Privacy and retention**, chooses **Privacy** in the **Requests** panel and then **New request**.
1. Set **Kind** to **Erasure** and pick the **Contact** (required).
2. Set **Due**, then choose **Open request**.
3. Choose the request in the list to open it. Leave **Resolution** empty: the erasure records its own answer.
4. Fill **How the identity was checked** and choose **Fulfill**.
5. Type ERASE in **Type this word to confirm: ERASE** and choose **Erase and suppress**.
This cannot be undone. A contact that the law says you must still keep is refused with **Blocked by legal hold**.
Also called: right to be forgotten, Art. 17, delete my data, data subject request, DSR.

The audit details and stored event copies of the records being erased lose their personal values too. The audit still keeps who acted, what happened and when. Erasure keeps the stored original of a message that a legal hold covers.

An erased contact can come back only on their own request. Margince keeps a coded copy of each erased address and does not store that address again. No admin can lift that block. It lifts only when the contact confirms a link that Margince mailed to that address. Margince then stores them again, with the consent from their request, and a new erasure blocks the address again. To send someone the page where they ask for that link, see [Someone whose data was erased wants to come back](meetings-and-booking.md#someone-whose-data-was-erased-wants-to-come-back).

### What still needs a human review after erasure?

A **Manual privacy review needed** notification points to retained text that may name the contact.
Descriptions, signatures, uploaded files and their search copies are kept for a human to review.
Held notes and possible name matches are flagged too. Open the notice and decide what may be removed.
An inactive member's signature opens from the notice for a privacy controller to review.
See [Review a retained signature](email-signatures.md#review-a-retained-signature-for-an-inactive-member).

Matching full names and email addresses are removed from notes without contact or lead links.
Other note text stays. Reviewers need a full seat, rights to read and delete all contacts without hidden fields,
and read access to the retained content. If no active Admin or Ops member qualifies, erasure stops
and says how to restore review access and retry.

Some older decided proposals had their text removed by an erasure but no longer say which contact
they were about. Margince keeps their old history, because it cannot prove whose details it holds.
After an upgrade, each such proposal gets one **Manual privacy review needed** notification.

The link opens **Settings → Audit log** filtered to that proposal, so you can read its history and
decide. Reviewers also need to read the audit log. A proposal about a record under legal hold gets
no notification. If no one can review it, the update stops in **Settings → System health** until
review access is restored.

The same review access is needed to receive alerts about an opt-out receipt that could not be sent. If no one has it when a receipt is
missed, the alert arrives within 15 minutes of access being restored. This works only when
access is restored within 30 days of the missed receipt.

### How do I answer a data access request?
To log a GDPR access request, an admin opens **Settings → Privacy and retention → Requests → Privacy** and chooses **New request**. Set **Kind** to **Access**, pick the **Contact** the request is about, and choose **Open request**. Margince works out the due date. Open the request and choose **Download data package** (see [Access requests](#access-requests)). Send the file to the contact who asked. Then write the **Resolution**, fill **How the identity was checked** and choose **Fulfill**.

Open a closed request to read its proof, including its reference, identity check, answer date and how long the proof is kept.
An erasure proof also counts changes to stored entries.
The subject's data package includes their request proofs.
A request opened through a confirm link already has its identity check filled in.

Also called: subject access request, SAR, Art. 15, what do you hold about me.

### How do I restrict the processing of a contact's data?
A contact may ask you to restrict the processing of their data (GDPR Art. 18), for example while they dispute that a field is correct. Only an admin can restrict a contact. An agent cannot. Open **Settings → Privacy and retention → Requests → Privacy**, choose **New request**, set **Kind** to **Restriction** and pick the contact. Write the answer and choose **Fulfill**: that restricts the contact.

While the contact is restricted, it shows "Processing is restricted". Margince keeps the contact and stores new mail, but sends them nothing except a privacy notice, a security warning or the confirmation of an opt-out. The AI does not read any mail they send or receive, and writes no brief or draft about them. Search still finds that mail by its words. Mail that arrives in that time is read once the contact is no longer restricted. No agent sees the contact or reads their mail, Margince asks no data provider about them, and no AI scores or enriches their record.

To end it, an admin opens the contact's stops, chooses **Lift the restriction** and writes why. The law says the contact must be told first, so Margince sends them a notice. The contact stays restricted until that notice is sent, and the stop shows "The notice is waiting to be sent." If the notice does not go out, the contact stays restricted and the stop says why. Choose **Lift the restriction** again to send a new notice. Once the notice is sent, Margince reads the mail that arrived while the contact was restricted, as if it had just arrived.

Also called: restrict processing, Art. 18, freeze a contact.

### How do I archive a record?
To archive a contact or company, open it and choose **More actions → Archive**, then confirm "Archive this record? You can bring it back from its history." For a deal, choose **Archive deal**; for a project, **Archive project**. Leads are not archived: choose **Disqualify**. To see archived records on a list, choose **Show archived**.

Team lead, Management, Ops and Admin may archive a contact, company or deal. So may its owner, if they created it or were given it.
Also called: hide, remove, retire a record.

### How do I restore an archived record?
An archived contact, company or deal comes back with **Undo** on the entry that archived it, in the record's **History**. Open it with **Show archived** on its list. You cannot bring back a project from the app. You can also take back a single field change with **Undo** in the record's **History**. Tags, pipelines and teams have their own **Restore**; for a team, an Admin turns on **Show archived teams** first.
Also called: unarchive, undelete, recover.

### How do I change how long Margince keeps data?
To change a retention rule, an Admin or Ops user opens **Settings → Privacy and retention** and uses the **Retention** card.
1. Press a rule's row to edit it, or choose **Add policy** for a new one.
2. Set **Applies to**, **Window in days** (a whole number, at least 1) and **Action**.
3. If you like, fill **Lawful basis**, then choose **Save policy** or **Create policy**.
To pause a rule, turn **Enabled** off; **Delete policy** removes it fully.
Also called: data retention, retention period, auto-delete.

### How do I record a contact's consent?
To record consent, or to mark a contact as do-not-contact for a purpose, open the contact. Find the **Communication permissions** panel and choose **Manage consent and proof history**. In the side panel choose **Record consent** for a purpose, or **Withdraw**. Your team cannot record a purpose that needs double opt-in. Instead, choose **Ask them to confirm their details** on the same panel to preview the mail and then send the contact a private link. You add purposes in **Settings → Privacy and retention → Consent purposes → Add purpose**.

Also called: opt-in, opt-out, do not contact, unsubscribe someone, marketing permission, GDPR consent.

### How do I unblock a contact, or remove a stop recorded by mistake?
To unblock a contact in Margince, open its **Research** tab and find **Stops** in **Communication permissions**. Choose **Correct this stop** if it was recorded by mistake, or **Take back this stop**. Give a reason under **Why (kept in the record history)**. Only the contact can lift a stop they set.
Also called: unblock a contact, undo do-not-contact, lift an opt-out, contact blocked by mistake.

### How do I take back a recorded request to be contacted?
To take back or stop a recorded request to be contacted, open the contact's **Research** tab. In **Communication permissions**, choose **Take back this request**, and confirm **Take back this request?**.
Also called: stop a contact request, withdraw a contact request, undo "asked to be contacted".

### How do I send newsletters to existing customers without consent?
<!-- opens: settings/privacy -->
To let existing customers receive newsletters, open **Settings → Privacy and retention**, tab **Existing customers**, and choose **Declare a notice**. The newsletters must be for products like the ones they have. Say where and when the customers were told they can object. This follows German law. Customers of that entity in that period then get your newsletters with an opt-out link.
Also called: newsletter to customers, opt-in for customers, existing customer exception.

## Archive is not delete

Across the whole product, removing a record keeps it. An archived record leaves the live lists, but you can still open it.

Some examples of the difference in the product's own words:

- Archiving a project "removes this project from the active list and frees its key." The project is then read-only: "This project is archived and takes no changes."
- Archiving a document set stops the set, and everything filed in it, from showing up in search. Nothing is destroyed, and **Restore set** brings it back.
- Merging two records destroys nothing either: the record merged away is archived, and
  the one you keep takes over its history, tasks, tags and links. A merge cannot be undone.
  Both values are kept; choosing a side decides which record stays and which value shows first.

## A new company starts with retention rules

A new company starts with these retention rules already in place. You can edit all of them.

| What it covers | Kept for | Then |
|---|---|---|
| Leads that never converted | 365 days | Archive |
| All captured activity, call transcripts included | 1095 days (3 years) | Archive |
| Lost deals | 1825 days (5 years) | Archive |
| AI call payloads | 365 days | Erase |
| Stored message originals | 90 days | Erase |
| Daily record of material deals at risk | 90 days | Erase |

Margince does not destroy a record just because it is old. Each starting rule archives, which keeps the record so you can restore it. Why the archive keeps captured activity, and how an admin deletes what no longer serves that purpose, is in [The archive and its purpose](the-archive.md). Or it erases only a second copy, or data made from your records. Those are the stored message originals, the AI call payloads and the daily deal-risk record.

**Won deals**, **Saved report editions**, **Call transcripts** and **Contacts with no consent and no deal** can also have a rule, but start with none. So can **Records kept by extensions**. Margince does not say when your company should stop keeping a won deal; that is your choice. A rule that erases call transcripts or anonymizes contacts destroys data for good, so only an admin who wants one adds it. To destroy one contact's data, an admin fulfills an erasure request (see "How do I delete a contact permanently?").

**Stored message originals** are the copies that capture keeps of every message it filed, apart from the timeline entry made from each one. On a large mailbox they take the most storage. An original is never destroyed while the law still says its mail must be kept. The timeline entry stays, so the same message cannot be captured again.

If you delete every rule, the screen tells you what that means: "No retention policy. Records do not expire automatically." Four fixed time limits still run with no rule (below).

### What each retention window counts from
Most records have two clocks, and a rule acts only once both are past its window. One clock is the date the record carries. The other is how long the record has been in Margince. So a record you import is not removed on the day it arrives because it was old somewhere else.

| Record | Its own date | Time in Margince |
|---|---|---|
| Leads and contacts | When the record was created | When it entered Margince |
| Captured activity and call transcripts | The date on the message itself | When it was filed |
| Deals | When the deal was closed | When it entered Margince |

**Stored message originals** have one clock: when capture imported the message. **AI call payloads** count from the call, and the **daily deal-risk record** from the day it describes.

**Records kept by extensions** have one clock too, the date the extension names for each kind of record that holds personal data. The rule does not touch the other kinds. Anonymize clears every column the extension marks as personal, which can be the whole text of a message. Erase deletes the record.

The rule keeps a record while the law still says it must be kept. It also keeps a record the extension links to a contact, lead or company on legal hold. The same goes for a link to an activity that one of those holds. A record the extension has not linked yet, such as a message that has not arrived on a timeline, can still be anonymized or erased. An extension can also delete its own records sooner, on its own clock, and that does not wait for the law or a legal hold.

### The three retention actions

The three retention actions are **Archive**, **Anonymize** and **Erase**. With **Archive**, the record is kept, leaves the live lists and still exists. With **Anonymize**, the data that names someone is destroyed and the record stays. With **Erase**, the data is destroyed.

The app makes this clear: "Archive keeps the record. Anonymize and erase destroy data and are held back in retain-only mode."

Anonymize and erase clear different things. An erasure also reaches the first copies of captured messages and the files sent with those messages. It reaches the contact's leads and scores, their unsubscribe links and their Deal Room seats too. Anonymizing leaves all of those.

Both actions remove stored recipient evidence used to add contacts from captured
conversations. An access package includes only the subject's own addresses from
messages the requester may share. It excludes other recipients' addresses and
private folder names.

### What anonymize and erase do
**Anonymizing a lead** puts "Anonymized Lead" in place of the name, clears the email, title and company, and deletes the lead's score history. Queued opt-out receipts are stopped and lose the name and address.
Already-sent receipts keep their recipient, subject and message as correspondence under the separate
correspondence-retention rules and any legal hold. This does not erase sent correspondence.
An erase request follows the erasure rules described above.

**Anonymizing a contact** clears the names, title and address, sets the name to "Erased Subject", and clears every custom field. It deletes their email addresses, phone numbers, and their names on other sites and services. No block entry is written: the law allows the contact to come back.

Anonymizing a contact or lead closes their pending duplicate matches. Saved names and values are cleared from all their matches, including matches already decided. The decisions stay.

**Erasing a call transcript** clears the text and puts "Erased" in place of the subject, and deletes the files too. It keeps who the meeting was with and when: the record of the meeting stays and what was said goes.

### Writing your own retention rule

A retention rule has three parts: **Applies to**, **Window in days**, and **Action**. A time limit is a whole number of days, **at least 1**. A limit of zero days would act on a record as soon as it was created.

Each scope holds **at most one** rule: "A policy for this scope already exists; each scope has at most 1 rule. Edit the existing policy instead." You cannot put two rules on one scope, and you cannot move a rule to a different scope.

Not every mix is allowed: there is no way to archive an AI call payload, or to anonymize an activity. What is allowed:

- erase or anonymize a contact;
- archive or erase an activity;
- archive a deal;
- archive or anonymize a lead;
- erase an AI call payload, a stored message original, a daily record of
  material deals at risk, or a saved report edition;
- anonymize or erase a record kept by an extension.

A rule can hold a **Lawful basis** if you like (the Article 6 reason for the time limit). It is recorded for whoever checks the rule later. The rules a new company starts with all say "storage limitation".

Enabled rules act each time the retention pass runs, as the panel says: "Enabled policies act on the data retention schedule." The pass runs once a day by default. An Admin or Ops user can change that from hourly to weekly: in **Settings → System health**, open **All schedules** and set **Data retention**, in seconds. A rule shows a badge only when it is not acting: "Disabled" or "Paused by retain-only mode". Each pass works on up to 200 records for each rule, so years of old records take many passes to clear.

### Windows nobody can change

These four run with or without a rule, and no admin can edit them. Traces of AI embedding calls are kept for **90 days**, and traces of every other AI call for **400 days**. Error and skip entries of the system log are kept for **90 days**. Its sign-in and mailbox credential entries are kept for **400 days**, and every other entry of it is kept. Traces of AI answers that still have their stored content are kept past their window. Retain-only mode keeps all these system log entries, and it still removes old traces that have no stored content.

### Turning a retention policy off, versus deleting it

Turning a retention rule off and deleting it are not the same.

- **Enabled off**: the rule pauses and keeps its time limit. Nothing in that scope
  ends while it is off, and the time limit is still there when you turn it back
  on.
- **Delete policy**: "This removes the rule for {scope} entirely, so nothing in
  that scope ages out anymore. To pause the rule and keep its window, turn off
  Enabled instead."

### Retain-only mode

**Retain-only mode** is one switch above all the retention rules. While it is on:

> While on, this installation destroys nothing: no anonymizing and no erasing,
> whatever a policy below says. Archiving still runs; an archived record is
> kept, not destroyed.

A rule that would destroy data shows as "Paused by retain-only mode", so it does not look active. It will not act until the mode is turned off.

### Who can change retention
Only an **Admin** or **Ops** user can change retention. Everyone else cannot even read the rules, and the app says why: "Only an administrator or operations user can see retention policies. They set what this installation keeps for everyone."

## Privacy requests

The list of privacy requests, **Settings → Privacy and retention → Requests → Privacy**, lists data subject requests with their statutory deadlines. Only admins can open it by default, because the list names whoever asked. An admin can give that access to someone else by itself, without letting them manage members.

A request has a kind (**Access**, **Correction**, **Erasure** or **Restriction**), a subject, an assignee, a due date, and a resolution. Choose its subject in the list to open it. It moves through **In progress** and is closed by **Fulfill** or **Reject**. To close one you must write the answer: "Closing a request needs its answer." Fulfilling an erasure is the exception: it records its own answer. To give a request back, set **Assignee** to **Unassigned**.

To close a request you also fill **How the identity was checked**. If it could not be checked, the request can only be rejected. Fill **Requester’s email address** when the request came from an address that the subject reference does not name.

**Margince works out the due date.** It counts from the day the request arrived, under the law chosen on **Settings → Compliance → Jurisdiction**. With none chosen, it is one calendar month.

Set **Received on** for a request you log late. You may choose an earlier due date, never a later one. The request then says which rule set its date.

**A closed request never opens again.** "Closed. A closed request cannot be reopened; a new concern needs a new request."

If two colleagues change the same request at once, the second save is refused and shows "Someone else changed this request first. Review its current state." An answer you typed stays in the box.

### The proof of a closed request

Closing a request keeps a proof of the answer. It holds the request number, the email address the request came from, and the day it arrived. It holds its kind, how the identity was checked, the result, who closed it and when. For an erasure it also holds how many records of each kind were erased. It holds no mail and no other contact data.

The proof is kept for three years after the end of the year the request was closed. Margince deletes it in the first month of the year after that. The request then names **Record not available** instead of who asked, and its history no longer shows who asked either. An answer recorded on it then reads **Answer removed with the requester’s details**.

If someone disputes the answer, open the closed request and choose **Record a complaint**. While the request is under dispute, the proof is kept past its date. Choose **Close the complaint** when it is settled. Margince then deletes the proof in the first month of a year, once its date has passed.

### Access requests

An access request **names a contact**, picked the same way as for an erasure. The form says: "Pick the contact this request is about. You can then download everything held about them from the request."

Open the request and choose **Download data package**. The file is the Art. 15 package. It holds the contact's record, their mail, their consent history, and the facts that show why the contact is in Margince at all. It also holds what a colleague or the AI read out of the contact's messages, such as a promise to send an order. Each reading is marked as derived and sits next to the words it was read from. The package does not name the colleague who wrote it.

- **Only a human user can have it made**, never an agent. By default that
  is an admin. A custom role can also be given the permission for privacy requests. The user who holds it also needs to delete contacts and to see every record in the company. Anyone else who chooses the button sees why it was refused, and no file is saved.
- **It answers access requests only**, never erasure or rectify requests.
- **It does not close the request.** Mark it fulfilled yourself once you have
  really sent it, and record what you sent in the resolution.
- **Every download goes into the audit log**, on the contact.

An access request logged earlier with a free-text subject names no contact, so it has no button. Open a new request with the contact picked.

The button stays when the contact was archived after the request was opened. If Margince cannot export the contact, the button shows the reason instead of saving a file.

### Possible duplicates on a request

Someone can sit in Margince as two contacts, for example one with a work address and one with a private address. When the request's contact is in an open duplicate case, the request says: "Other records may be the same person. Check them before you answer." Beside it is the **Possible duplicates** button with a count. It opens the same review the Worklist and the contact page open, with the reason each pair was matched.

This message changes nothing by itself. It merges nothing and adds nothing to the package. If both records are one contact, merge them in the review. The request keeps naming the contact it was opened for. Its package then holds the contact that was kept, and every record merged into it. The count holds only contacts you can see.

### Erasure requests

An erasure request **must name a contact in this company**. The app says:

> An erasure request must name a contact in this company, because fulfilling it erases that record. A free-text subject cannot be erased.

Carrying one out is hard to do by mistake. You type **ERASE** to confirm, and the warning reads:

> This permanently erases the contact across the whole system: record, captured
> activity and derived values. It cannot be undone. The erasure itself is
> audited.

The confirm button reads **Erase and suppress**. The erasure also takes the contact off their other requests. A request under dispute keeps naming the contact, even after you choose **Close the complaint**. It stops naming the contact when its proof is deleted. The others name **Record not available**, and an answer recorded on one reads **Answer removed with the requester’s details**.

An erasure is not answered in your own words. Typed words could name the contact the erasure removes. Fulfilling records one of two answers:

- **Erased**: the erasure removed or anonymized the contact's data.
- **Nothing held (already erased)**: there was nothing left to erase, for example after an earlier erasure.

Use the **Resolution** box only when you choose **Reject**. If you typed something and then choose **Fulfill**, the dialog says that your text is not kept.

## When erasure does not win: the retention floor

The law can say you must keep something that the contact has asked you to delete. Margince then shows the record as held, with the reason.

When the law says you must keep a record that an erasure would remove, you see **Blocked by legal hold**:

> This contact is inside a statutory retention window, so erasure does not take
> precedence here (Art. 17(3)(b)). The block applies to every role, including
> administrators, with no override. The attempt was audited.

### Restricted records

**Restricted records** are what the law makes you keep after an erasure. **Requests → Held** lists them: "which record, why and until when." Held records are hidden from every ordinary view and cannot be changed. The details that name someone are removed at once, and the screen reports how many fields were removed. They are erased when the time limit ends. The mail itself is hidden "so that it is not read."

The record kinds that can be held this way are Email, Call, Meeting and Message, in a group the app calls **Commercial correspondence**.

An admin or ops user can pin a record under the floor by hand, for mail the automatic rule cannot see. The app gives mail with suppliers and about buying as the example. That mail must be kept under §257 HGB and has no deal in Margince to link it to. Choose **Held**, click **Pin a record** in the panel head, fill **Record ID** and **Why**, and click **Pin and hold**. The record ID is on its audit entry.

An admin or ops user can also **Release** a held record. Read what that means before you do it:

> Releasing ERASES the record; it does not return it to use. The erasure request
> this obligation suspended is still open, so releasing completes it. This
> cannot be undone.

Releasing completes the erasure; the record does not come back into use. Every choice here is recorded in the audit trail with your name and your reason.

If nothing is held, the screen says so, and it is good news: "No records on hold."

## Consent

Consent in Margince is recorded for each **purpose**. **Settings → Privacy and retention → Consent purposes** holds the list of purposes: the reasons this company uses the data of the humans in it. Each purpose has a key, a label, and a mark for whether it needs double opt-in, and the list shows each key under its label. In **Add purpose**, the key follows the label until you type your own. A key holds only `a`–`z`, `0`–`9` and `_`, such as `marketing_email`. Margince refuses a label that reads like the label or key of a purpose on the list, whatever its capitals.

You can rename or archive a purpose while it has no references. Any consent, notice, wording or scheduled send fixes the purpose. To change it after use, create a new purpose. These changes need a human with the consent settings update grant. On a contact you can **Record consent** or **Withdraw** consent for a purpose.

Your team cannot record a purpose that needs **double opt-in** at all. Only the contact can confirm one, by opening a link that works once, mailed to their own recorded address. Use **Ask them to confirm their details**. If a colleague could confirm it for the contact, it would not prove the contact agreed.

The default is **deny**. A purpose with no record for a contact is not consent. Each mail you send names a purpose, and the kind of purpose decides if it needs consent: correspondence does not, marketing does. Margince checks the kind a mail claims against the record, yet some mail can still go out under the wrong purpose. To find it later, open **Consent purposes**, which counts the mail sent under each purpose in the last 30 days. It also counts the mail whose claimed kind the record did not support.

Every consent change is written to a **Proof log**. It records who made the change and how: a Human, an Agent, the System, or a Connector. Where Margince has no record of it, it says "actor not recorded" and "source not recorded". You may one day have to prove consent, so Margince keeps the proof, not only the current state.

An agent can record consent for its user, and it asks them first. It cannot record a purpose that needs double opt-in; only the contact can confirm that. The Proof log names it as an Agent, so the entry never reads as the user's own. See [What the AI does](what-the-ai-does.md).

## The audit trail

The audit trail, **Settings → Audit log**, records "Every action, attributed to a user, agent or connector."

You can filter it by **Actor**, **Entity type**, **Entity ID**, **Action**, and a date range (**From**, **To**). Pick a member in **Actor** to see what they did, and what an AI assistant did for them. **Entity ID** takes a record's full ID: use **Copy record ID** on an entry. The address keeps your filters, so you can share the link. Choose **Show change detail** on any entry to see the change and the **Authorization rule** that allowed it. Where something was done for someone else, the entry says so.

Only an admin can read the full trail: "Your role cannot read the full audit log. It records every actor and every record they accessed." Margince keeps the trail for good: no retention rule removes an entry because it is old.

It is also where a record's full ID is shown, which you need to pin a record under the retention floor by hand.

## What the record export covers

There are two exports, and they answer different questions.

#### The list export

On **Filters and views** you build a filter and press **Export CSV** or **Export JSON** beside the count of **Matching records**. Those are the only two file types. The screen offers **contacts, companies, deals and leads**. You export either a new filter or a saved view.

**It exports only what you can see**, by the same rules as the list on your screen. Only a human can export; an agent cannot. **Every export goes into the audit log**, so someone can always find out who made a copy of what, and when.

For everything about one human, use the access request package above.

#### The export of the whole company

The full export of your Margince: every record as CSV, how they link as JSON, and files that describe both, in the open `margince-export/1` format. It is the export for "give us our data". That may be for a move to another system, a check of your records or a request to take data with you. Only admin and ops users can have it made, it holds only what they can see, and it goes into the audit log. No screen offers it yet; ask whoever runs your Margince to download it for you.
