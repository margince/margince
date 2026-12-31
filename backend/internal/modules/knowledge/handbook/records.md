<!-- prose:plain -->
<!-- describes: frontend/src/components/relationshiprows.tsx frontend/src/design-system/timelinegroups.ts frontend/src/design-system/timelinethread.tsx frontend/src/design-system/editablevalue.tsx frontend/src/design-system/fieldeditdialog.tsx frontend/src/design-system/recordview.tsx frontend/src/design-system/recordview.fold.ts frontend/src/components/railfield.tsx frontend/src/features/contacts frontend/src/features/companies frontend/src/features/records frontend/src/components/history.tsx frontend/src/components/history.logic.ts frontend/src/components/historyentries.tsx frontend/src/components/historyfields.tsx frontend/src/components/historyfielddiff.tsx frontend/src/components/historyedge.tsx frontend/src/components/chatnames.ts frontend/src/components/extensionhistory.ts frontend/src/components/historyleftbehind.tsx frontend/src/components/historyreversal.ts frontend/src/components/historyreversalrow.tsx frontend/src/components/recordaccess.tsx frontend/src/components/recordchronology.tsx frontend/src/components/chronologypager.tsx frontend/src/components/timelineactions.tsx frontend/src/components/activityfiles.tsx frontend/src/components/audiencewords.ts frontend/src/components/audiencemembers.tsx frontend/src/components/dealdecline.tsx frontend/src/components/projectfiling.tsx frontend/src/components/restoremailaction.tsx frontend/src/components/movebutton.tsx frontend/src/components/recordemail.tsx frontend/src/components/recordconversations.tsx frontend/src/components/company360.css frontend/src/components/record360.css frontend/src/lib/companygraph.ts frontend/src/lib/moment.ts frontend/src/lib/recordtab.ts backend/internal/modules/contacts backend/internal/modules/activities backend/internal/modules/customfields backend/internal/modules/collections backend/internal/platform/vatcheck frontend/src/components/contactcase.tsx frontend/src/components/contactcase.form.tsx frontend/src/components/contactcase.prefer.tsx frontend/src/components/contactcase.evidence.tsx frontend/src/components/sourcereviewdialog.tsx frontend/src/components/sourcereviewevidence.tsx backend/internal/modules/consent/noticesource.go backend/internal/modules/consent/noticesourceevidence.go backend/internal/modules/consent/noticesourceprojection.go -->
# Contacts, companies, leads, deals and projects
Margince holds five kinds of record: contacts, companies, leads, deals and projects. [Shared record links](sharing-record-links.md) show a limited public card.

### How do I set a contact's or lead's **Salutation**?
Open the record and set **Salutation** to **Mr**, **Ms** or **No gendered salutation**. Choose **Not set** to clear it. Record only the contact's own choice. Margince never chooses it from a name.

A lead's choice moves to the contact when you qualify the lead. An existing contact keeps their own choice. Website forms can send a choice, and CSV files can import and export it. The **Salutation** filter finds each choice, including **Not set**.

## Each record in one line
- **Contact**: a single human you do business with. The sidebar calls this **Contacts**.
- **Company**: a company you work with. The sidebar calls this **Companies**.
- **Lead**: a possible customer you have not qualified yet, kept apart from your contacts.
- **Deal**: one piece of business, moving through stages to won or lost.
- **Project**: the work that a client relationship is made of. It starts while a deal is still open and goes on after the deal closes.

### What is the difference between a lead and a deal?
A lead in Margince is someone you have not qualified yet. A deal is one piece of business with a value, moving through pipeline stages to won or lost. A lead lives on **Leads** and has no company record behind it. A deal lives on **Deals** and may name a company, contacts and a project. Qualifying a lead turns it into a contact, and can join an existing deal or open a new one in the same step. Also called: prospect versus opportunity.

### What is the difference between a contact and a company?
A contact in Margince is a single human you do business with. A company is the business they work for, or that you work with. A contact is linked to a company through a job link. That link is not required: a contact with no employer is still a contact. Also called: account, client or customer for a company.

## What connects to what

| Link | Required? |
|---|---|
| Contact → Company | **Optional.** It is a job link, with a role and dates. |
| Lead → Company | **Optional.** A lead holds a company *name* as free text, and you may confirm a link to the company it names. |
| Deal → Pipeline and stage | **Required.** |
| Deal → Company | **Optional.** |
| Deal → Contact | **Optional.** Contacts are on a deal as stakeholders. |
| Deal → Project | Not required, at most one, and both must name the same company. |
| Project → Company | **Required: at least one, always.** |
| Activity → any record | Not required. One you log with no links is shared with everyone; a captured one with no links stays held. |

**A deal does not need a company.** Name, pipeline, stage and source are required. Value, company and expected close date are not. Value and currency go together: you cannot give one without the other. A deal with no value has no currency either. A deal opened while qualifying a lead takes the contact's employer, when one exists.

A lead's company starts as text, and imports create no company. **Link to** offers a company you can open, matched by domain or the only company with that name. Linking changes only the company link; the name then opens the company. Changing the company name clears the link unless the linked company still holds the lead's domain. Qualification links the contact to that company, or its email domain's company, and stops if access or permission to make that link is missing. Archiving a company keeps its lead links; restore it or change the link before you qualify those leads.

## Contacts

### How do I add a new contact?
To add a new contact in Margince, open **Contacts** in the sidebar and choose **New contact**. A form opens beside the list. See [Review a contact source](source-review.md) to check where it came from.
1. Enter the **Full name**. If you like, fill **Job title** and **Company**.
2. Under **Reach them by**, fill an **Email**, a **Phone** or a **LinkedIn** link. One is enough. If all three are empty, the form says so under the group.
3. For more, open **More details**. It holds **Salutation**, name parts, **More emails**, **More phones**, the source and custom fields.
4. Choose **Create contact** to save and open the new contact. Choose **Create and add another** to save, clear the form, keep it open and see "{name} added" with **Open**.

The **Company** box lists the companies that match what you type: pick one to link it. A typed name links the company of that name, or creates one if there is none. Until you use the box, a work email in **Email** fills it with the company whose domain covers the address. Margince never makes up a company from a domain alone, so `dana@eu.example.com` finds `example.com` only if it exists. On a company's **Contacts** tab, **New contact** opens "New contact at" that company, without the box, and **Create contact** keeps you on that tab.

If another contact already has the address, the form says "{name} already has this address." under **Email**, and **Open** that name takes you to them. If a live lead holds the email or LinkedIn profile, Margince offers **Convert the lead**, which does not create another contact. An email that belongs to a sending system, such as `noreply@` or `receipts@`, is refused. When an earlier **Create contact** may have saved the contact, the form says "This contact may already exist" and offers **Open Contacts** and **Create anyway**. **Create anyway** saves it, even if that makes a second contact. **Open Contacts** closes the form without what you typed and shows the list behind it: on **Contacts**, the whole list, newest first.

### How do I import contacts from vCards?
To add many contacts from a .vcf file in Margince, open **Contacts**, choose **More actions** (⋯), then **Import vCards**.
- **Import vCards** opens **Import business cards** in a panel over the list. Drop a .vcf file or a photo of business cards on the box, paste one, or choose a file. A file imports at once. A model reads a photo of up to 20 cards, so every card from a photo waits for your approval in the **Worklist**, for 30 days. A name-only card is kept with a warning to add an email, phone or LinkedIn profile link. A card for a live lead offers **Convert the lead**.
- Each card has a row with its outcome: Added, Updated, Possible duplicate, Waiting for approval or Skipped. A file card whose email, phone or text cannot be read or stored is Skipped, and the other cards still import. So is a photo card whose email is already a contact, or a card with a name over 120 characters. A longer job title keeps its first 120 characters, and the card says so. Each field of a file card says Imported, Replaced (the old value can be restored) or "Record value kept". **Import another** clears the result, and **Done** closes the panel.
- An email under **Other** can give a new company its domain. All **Work** and **Other** addresses on the card must have the same business domain. It must match the company name. This does not change the email type.
- On a company's **Contacts** tab, **Import vCards** files the contacts it creates under that company. It takes .vcf files only, and its link opens the import on the Contacts list for a photo. A contact it only updates keeps its own employer. A card photo can be a JPEG, PNG, GIF or WebP picture. Some AI models cannot read every one of these formats, and then the panel asks you for a JPEG. An iPhone converts picked photos to JPEG, and any format other than these four is refused until you save it as JPEG or PNG.

### How do I edit a contact?
To edit a contact in Margince, open it and press **Edit** in a section of the details under its name. The sections are **Reach**, **People** and **More details**. Each **Edit** opens a dialog with only the fields of its section. On a phone, a contact, company, lead or deal starts with its details closed on every tab but **Overview**. Press **All details**, the arrow beside the name, to open them; the next tabs stay open, and going back shows tabs as you left them. There, **People** and **More details** are under **Details**.
1. **More details** is folded, and its **Edit** is on its head. It stays open or folded on every record as you leave it.
2. Press **Edit** in the section, change the fields in the dialog, and press **Save**. Nothing in the dialog is stored before that, even a choice from a list. **Cancel** or `Esc` closes the dialog without saving. **Change Employer** closes the dialog and opens its own, which stores the employer on its own **Save**. **Change Tags** closes it and opens the tags in a panel of their own, where a change saves at once. If you changed a field, Margince asks before it drops what you entered.
3. **Reach** holds **Email**, **Phone** and **LinkedIn**. Each email or phone is one row with **Type**, **Primary** and buttons to move or remove it. The section shows them one line each with its type, **Primary** first. Past three of a kind, a **+N more** link opens the rest. Pressing an address or number starts a message or call.

**People** holds **Owner**; the **Edit** of **More details** holds **Employer**, **Job title**, **Salutation**, **First name**, **Last name**, the address and the tags. Custom fields change under **Custom fields** below the details, where you press the value. Consent is on the **Research** tab, where **Communication permissions** holds **Manage consent and proof history**. To rename the contact, press the **Full name** at the top; a stored first or last name the new name leaves out is dropped. **LinkedIn** shows as a chip with the LinkedIn logo and the record's name, and the chip opens the profile. A company's **LinkedIn** and a lead's LinkedIn show the same chip; an address on another host shows as plain text.
### Why can't I edit a contact or company?
A contact or company in Margince takes no edits when it is archived ("This contact is archived and takes no changes."). It also takes none when it is not yours to change: "You cannot edit this contact. Ask the owner to hand it over or share it, or ask an administrator." On such a company, **Relationships** on the **Profile** tab still lets you change the job of a contact you can edit.

Where you cannot edit, a section shows no **Edit** and a field no box, and most other actions are hidden. The **View only** chip under the name gives the owner, the reason and **Ask … for edit access**. An archived record says why in the band at the top, and most actions stay, greyed out, until you restore it. If someone else changed the same field while you were editing, your edit is refused: "This record changed after you opened it. Reload it to see the change, then make yours again." Also called: read-only record, edit greyed out, cannot change.

### What does "This sender may be pretending to be someone else" mean?
The warning shows on a contact when any email from its addresses carried a sign that the sender is someone else. The warning names the sign when one was recorded, such as a mail domain in a coded spelling that can look like another domain. Check the address, then press **Looks fine** if the sender is right. The warning then goes for all users, even when a later email shows a sign, and the **History** tab records who cleared it. Only a user who can edit the contact can clear it, and an agent cannot. Also called: wrong sender, sender warning.
### How do I link a contact to a company?
New contacts use the same company check from every source. A company name can find or create the employer; a work address can find a company or wait for a site check. Personal email domains create no company.
To link a contact to a company in Margince, open the contact's **Companies** tab and choose **Add company** under **Work history**. The same list shows the companies they worked at before, with role and dates. When the first page holds the whole list, the number on the tab counts them.
1. Under **Employer**, search for the company and pick it. It must already be in Margince; create it first under **Companies** if it is not.
2. If you like, enter the **Role** and a **Start date** (`YYYY-MM` or `YYYY-MM-DD`).
3. For a past job, set **Employment status** to **Former** and enter the **End date**, today or earlier.
4. Tick **This is their primary employer** if it is their main job now, and choose **Create**.
To change or end the link later, use the row's **More actions** menu: **Edit employment**, **Mark as ended** or **Remove**. To move a contact, press **Edit** in **More details**, then **Change Employer**, and pick the company or **No current employer**. Then say if they left the old one or it was never their employer. In **Edit employment**, choose **Current** or **Former**. An imported link marked **Status unknown** needs a choice before you save.

A company name Margince read for a contact with no current job shows under **Work history** on the **Companies** tab and under **Employer** in **About**. **Link** opens **Add company** already searching for that name, and **Dismiss** removes the offer for good. **Create and link** creates and links the company, with the domain of the contact's work email unless that is consumer mail, blocked or another company's. If you can open the company that holds the domain, Margince uses it and links the contact. **Link** and **Create and link** also confirm the read company, as **Confirm value** does. Also called: set a contact's company, assign to an account, employer, company from a signature, past employers, former companies, job history.
### How do I change a contact's employer when they move company?
To change a contact's employer in Margince, open the contact, press **Edit** in the **More details** section, then **Change Employer**. Pick the new company under **Change employer**, or tick **No current employer**. Then answer **What about {company}?**: **They left {company}** keeps it as a former employer, ending today; **{company} was never their employer** deletes the link. When a contact's own mail, confirmed by their mail domain, names another company in Margince, their owner gets **Check a new employer**. **Accept** moves them and keeps the old employer as former; **Reject** means it never asks about that company again. Also called: changed jobs, new company, left the company, update employer, job change.

### How do I match a purchased job history entry to a company?
Purchased job history can name an employer Margince cannot match. Then the contact's **Companies** tab shows **Company match needed.**; choose **Match company**. Pick a company that is already there, or enter its **Confirmed company website** to create it, then choose **Save company link**. Your choice counts for every role at that employer that has no match yet. **Dismiss evidence** drops an entry that should not become a link. A company name alone never creates a company.

Also called: unresolved employer, imported job history.

Emails have the types **work, personal or other**; phones **work, mobile, home or other**. One number may show two times under two types, such as a main number that is both work and mobile. Editing the list keeps the two entries apart. An email address or a company domain goes in one row only; the form marks a repeat and saves once it is removed. The contact header says **who can see this contact**: only its owner, or everyone in the company; a company header says the same. See [Seats, roles and who can see what](seats-roles-and-access.md).

A contact's job title shows in two places. The title on the contact record is a copy, there to save you time. The one that counts is on the job link with the company. A contact can have one current main employer, or none. Margince reads a contact's job title from the signature in their newest mail, and from up to two older mails when that one states none. An older mail only fills an empty title, and mail Margince could not read in full or newsletter mail is never used.

A title read from a signature also fills the current main job's role when it is empty or set by Margince. A role a colleague set stays as it is. A newer role with a start date at the same company ends an older current role with no date. **Undo** restores the older role while nobody has edited the new one.

A contact also holds an owner, a consent record for each purpose, a relationship strength and when they were last active. If they started as a lead, it holds a link back to that lead. **Communication permissions** names the fact on record for each purpose, such as **Recent business contact recorded** or **Marketing opt-out recorded**. It is not permission for every message: each one is checked when it is sent. Open **Manage consent and proof history** to read the recorded proof, its source and date.

### How do I merge duplicate contacts?
A shared number suggests a duplicate only if the names could match. A shared office line or a role such as “Sales” is not enough. To merge two duplicate contacts in Margince, open the contact you want to remove, choose **More actions**, then **Merge contact**.
1. Search for the other contact and pick it under **Select record to keep**.
2. Read the question. It says what the record you keep takes over, and that a merge cannot be undone. Each name carries its company, title and email, so two contacts with one name stay apart.
3. Choose **Merge**. Margince opens the contact you kept and says "{source} was merged into {target}." The contact you merged away is archived, not deleted. The band at the top of its page says so and links the contact you kept: "Merged into {target}."

A lead has no **Merge** of its own. Two leads that may be one show in **To review** in the Worklist. Press **Keep {name}** under "Which record should be kept?" and read the same question **Merge** asks. Choose **Merge**, and Margince merges the other lead into it. Two companies that may be one show there too, with a link, a created date and the reasons on each card. **Not duplicates** settles the pair, and **Undo** asks about it again.

The contact you kept keeps every email address, phone number and employer of both, and its own name and title. Anyone the merged-away contact was shared with can open the contact you kept. Of their two shares, the higher access stays. The owner of the merged-away contact, when another colleague, keeps access too: edit access with a full seat, read with a read seat. A share they already held keeps its end date.

Margince also groups contacts that may be duplicates of each other, so you can merge more than two at once. Every owner of a contact in the group finds it under **To review** in their Worklist. A contact a colleague keeps private is not in your group, and only they can merge it.
1. Open the group: **Possible duplicates (N)** under the contact's name, or **Review** on its Worklist card.
2. Tick the contacts that are true duplicates. Opened from a contact, the group starts with only that contact ticked; opened from a Worklist card, nothing is ticked. **Why they look alike** says what matched for each pair. **Not the same person** on a pair stops only that pair from being suggested. Two contacts can each look like one other contact and still be different people, so tick each one yourself.
3. Under **Which contact stays?**, choose one of the ticked contacts; the others merge into it and are archived. Choose the **Owner**, pick under **Which value to keep** where they differ, then press **Preview merge** and **Merge {count} contacts**.

Margince then opens the contact you kept; the first merge settles the group for every owner and cannot be undone. A contact you leave unticked stays a possible duplicate of the remaining contact. A group of more than 25 contacts reads **Possible duplicates (25+)** and must be decided one pair at a time. Your own contact may merge into a colleague's, and the colleague's record and owner stay ([who may merge](seats-roles-and-access.md#what-a-merge-keeps-and-who-may-merge)).
Also called: combine, deduplicate, remove a duplicate, merge several contacts, duplicate group.

### How do I call a contact?
To call a contact, click its number in **Reach** or in the header's **Phone** field, and your phone app dials it. Margince does not make or record calls. It opens **Log activity** on **Call** for that contact. Close it to leave nothing recorded.

A seat that may not log activity, or an archived contact, only dials; a contact with no number has nothing to dial. A call logged this way is not linked to the task and does not complete it. A promise on the **Overview** from a logged call leads with **Call them** when the contact has a number, beside **Write to them**.

To write to a contact, press **Email** in its header; a contact reached only on chat shows **Message on** there. A chat that is not shared with you is never offered, and with nothing else to write to, the greyed-out button says so. Only a number that starts with + shows chat buttons, in the header **Phone** field and in **Reach**. There is one for each of **WhatsApp**, **Telegram** and **Zalo**, with that app's logo. Each sends the number to the app's website and opens a chat, where you start the call; it does not open **Log activity**. Telegram finds the contact only if the contact allows it.

An administrator can turn each link off in [Settings](settings.md).
Also called: phone a contact, click to call, dial, call result, not reached.

### Can I add a photo to a contact, or change a company's logo?
No. Margince has no photo upload for a contact: its picture is made from the name. A customer company's logo is read from its website and cannot be uploaded. Only your own company's logo is set, in **Settings → Company profile** on the **Brand** card. Your own profile picture is set in **Settings → Account**.
Also called: profile picture, avatar, company image.

## Companies

A company needs a display name and a source.

### How do I add a company?
To add a company (a new customer, client or account) in Margince, open **Companies** in the sidebar and choose **New company**.
1. Enter the **Company name** (required).
2. If you like, fill **Legal name**, **Industry**, **Company size**, **Phone** and **Email**. You pick **Industry** from a list.
3. Choose **Add domain** for each domain; a domain row you add must be filled.
4. Fill any custom fields, then choose **Create**. If another company holds the same domain, **View existing record** opens it instead and nothing is created. If a company with the same name exists, Margince still creates yours and shows a notice with **View existing record**. Your company's page then shows **Possible duplicates** and a count. The website address comes from the main domain, so there is no website box.

A new company with a domain lists unlinked contacts on that domain, none ticked. Margince links those with no current job each day, ticked or not. Ticks matter most for contacts with another employer. A job you or an assistant acting for you ended or removed stays unlinked by that run, later mail and enrichment. Link the contact here to start again. An imported past role does not block a new role at the same company.

Tick those who work there and choose **Link contacts**, or choose **Review contacts** on its **Contacts** tab later. Also called: new account, new business, add a client or customer.

### How do I edit a company?
To edit a company in Margince, open it and press **Edit** in a section of the details under its name. The sections are **About**, **Reach**, **People** and **More details**. Each **Edit** opens a dialog with only the fields of its section. **Description** is on **Profile** and shows on its own when its text differs from the offer. On a phone, if the sections are closed, press **All details**, the arrow beside the name. There, **People** and **More details** are under **Details**.
1. Press **Edit** in the section. **More details** is folded, and its **Edit** is on its head. On the **Profile** tab, press a value instead, or the edit button beside a link.
2. Change the fields in the dialog, and press **Save**. Nothing in the dialog is stored until **Save**; **Cancel** or `Esc` closes without saving. **Change Tags** closes the dialog and opens the tags in their own panel, where a change saves at once. If you changed a field, Margince asks before it drops what you entered.

**About** holds **Lifecycle**, **Industry** and **Company size**; an imported industry outside the fixed list goes into the **Description**. **Reach** shows **Phone**, **Email** and **Website**, and its **Edit** changes the **Domains**; **People** holds **Owner**. **More details** holds **VAT ID**, the address and the tags; custom fields are under **Custom fields** below it. The **Profile** tab holds **Legal name**, **Registered address**, **Relationship type**, **LinkedIn** and **Parent company**. To rename the company, press its name at the top, type the new **Company name** and press **Save**; the website follows the main domain.
Also called: rename a company, update an account.

### How do I check a company's VAT number?
To check a VAT number with the EU VAT register, type it into **VAT ID** under the company's **More details**. Margince checks a new number on its own.
1. Open the company and **More details**, press **Edit**, then **Change VAT ID**.
2. Type the number as it is written in the dialog, and press **Save**.
3. Press the mark that shows the check result, beside the number, to read the answer. The mark shows **Valid**, **Not valid**, or "not yet checked with the register". **Check with the register** or **Check again** asks once more. The answer arrives a few seconds later, while the button shows "Checking with register…". A number checked in the last five minutes is not checked again.
Also called: VIES check, check a VAT ID, tax number check.

### What does the VAT check answer mean?
The mark opens the receipt: **Register result**, **Number consulted**, **Registered to**, **Registered address**, **Consulted on** and **Consultation number**. **Valid** means the number is real, not that it belongs to this company. Read **Registered to**: a number copied from a website often belongs to another company.

**Consultation number** is the proof a tax office accepts. It reads "None issued." until your own VAT ID is filled in on **Settings → Company profile**. When the number changed after a check, the receipt says "The number on this record changed after this check." Press **Check again**.

A grey question mark means the answer could not be loaded; press it to try again. If a check says "This installation does not consult the VAT register.", an administrator has to turn it on.
Also called: VAT ID valid, VAT receipt, Registered to.

### How do I change the owner of a contact or company?
To change who owns a contact or company in Margince, open the record and press **Edit** in the **People** section, under its name. Pick a colleague in the dialog and press **Save**. You need edit rights on the record: your own, your team's, one shared with you for writing, or a role that edits every record. A private contact must keep an owner ("This field is required."). To give many records to a colleague at once, see [Lists, filters and views](lists-filters-and-views.md).
Also called: reassign a contact, hand over an account, transfer ownership, account owner.

### How do I claim a company nobody owns?
To claim a company nobody owns in Margince, open it and press **Edit** in its **People** section. Pick yourself in the dialog and press **Save** to make it yours.
Everyone can read a company nobody owns. Until someone claims it, only a seat with no row limit or a write share on it can edit its fields. Any role that may edit companies can claim one; nobody can claim an archived company.
Also called: take an unowned account, assign a company to me, claim an account.

Two fields describe a company, and many users mix them up.

**Lifecycle**: where the company stands with you. One value only: **Unknown**, **Target**, **Prospect**, **Opportunity**, **Onboarding**, **Live**, **Customer**, **Former customer** or **Disqualified**. New companies start at **Unknown**. **Onboarding** means the contract is signed and set-up runs. **Live** means the agreed first scope is in use. Only a colleague sets **Live**: an AI assistant, an automation or an approval that tries is refused.

**Relationship types**: what the company *is* to you. Many at once: **customer, partner, supplier, investor, portfolio company, competitor, other.** A customer and a partner show as marks under the company's name; see [Partners and commission](partners.md). An extension your admin turned on can add types of its own, such as **Reseller**. They show beside the others in the **Relationship type** column and the **Relationship type** filter, and you cannot change them under **Record keeping**. The extension sets them.

So a company can be a customer *and* a supplier. It cannot be both a prospect and a customer, because that is one question with one answer. Size bands are: 1-10, 11-50, 51-200, 201-500, 501-1,000, 1,001-5,000, 5,000+. The website address comes from the main domain; you do not type it.

A company may have a parent company, and that parent may have a parent of its own. No company is its own parent, and none can sit under a company below it. On a parent's **Profile** tab, **Group totals** under **Connections** adds in the companies under it that you can read. **Companies included** counts them with the parent. A company with none under it that you can read shows no totals. One company in your Margince is marked as the **anchor**: your own company, the one Margince knows things about for you.

### How do I merge duplicate companies?
To merge two duplicate companies in Margince, open the company you want to remove, choose **More actions**, then **Merge company**.
1. Search for the other company and pick it under **Select record to keep**.
2. Read the question. It says what the record you keep takes over, and that a merge cannot be undone. Each name carries its main domain, so two companies with one name stay apart.
3. Choose **Merge**. Margince opens the company you kept and says "{source} was merged into {target}." The company you kept takes each empty field from the other, such as **Industry**, **Company size** or the address. Its **Lifecycle** is taken when it was still **Unknown**.

The company you merged away is archived, not deleted. You cannot merge an archived company. Its **Overview** says that it is archived, and **Merged into** links the company you kept. Some contacts work at both companies, with the merged-away company as current employer. They keep the company you kept as current employer.

Anyone the merged-away company was shared with can open the company you kept. Of their two shares, the higher access stays. Margince lists two companies as a possible duplicate when one has a domain under the other's, such as `cloud.example.com` under `example.com`. It never merges them by itself. The owner of one company of a possible duplicate may merge it into the other, which stays with its owner.

Margince also lists two companies whose names are the same once the legal form is left out, such as "Fabrikam GmbH" and "Fabrikam". Two names that are only close, such as "Fabrikam GmbH" and "Fabrikam Cloud Services", need one more fact in common. That fact is an address, a phone number or a contact who works at both.
Also called: combine companies, deduplicate accounts.

### How do I stop a company coming back from email?
To archive a company that is not a real company, and stop mail from creating it again, open it. Choose **More actions**, then **Not a company**.
1. Enter the **Reason this is not a company**.
2. Confirm. Margince archives the company and blocks its domain, so later mail from that domain does not create it again.
An admin can remove the block on the domain in Settings under Capture. You see the action only where the company has a domain and your seat may do both parts.
Also called: junk company, spam domain, block a domain.

## Leads, deals and projects

Leads, deals and projects have their own page. It says how to create, qualify and open again leads, how to create deals and projects, and how each connects: [Leads, deals and projects](leads-deals-and-projects.md).

## Archiving, restoring and deleting records

### How do I archive a contact, company, deal or project?
To archive a record, open **More actions** and choose **Archive**, **Archive deal** or **Archive project**. Archiving needs a full seat and a delete right over records within your write scope or write shares. With edit rights alone, you can also archive a contact, company or deal you own. This exception excludes ownership you took yourself after creation. Projects always need the delete right, even when you own them. A refused archive entry is greyed out with the reason.

For a contact the box reads "Archive this record? You can bring it back from its history." For a company it counts its contacts, hidden ones too, and open deals you see, without zeros and without a number for an unknown count. Archiving takes the company off as employer for all its contacts, including any you cannot see, and leaves its deals open, showing it as **Archived**. You can archive many contacts, companies or deals at once with **Archive** in the list's bar for many records. A lead is not archived; disqualify it instead.

An archived record leaves the live list; turn on **Show archived** on the list to see it again. It becomes read-only. A bulk archive skips the records you may not archive.
Also called: remove, hide, deactivate a record.

### Can I restore or unarchive an archived record?
Yes, for a contact, company or deal. Open the record with **Show archived**, find the entry that archived it in its history, and press **Undo**. An archived deal also shows **Restore deal** beside "This deal is archived and takes no changes." Anyone with the delete right, such as a manager, may bring back any archive. With edit rights alone, you may bring back only a record you own and archived yourself. If someone else archived it, the history says "Only the colleague who archived this record, or a manager, can restore it."

Right after you archive a contact, the message that says so has **Undo** too, which brings the contact back and opens it. Its email addresses, phone numbers, links, list members and tags come back too, where they still can. A list or tag archived since stays archived, and the record does not go back on it. The history says how many items could not come back, and so does **Restore deal**. Undo is refused when the record was archived again since, merged into another record, or erased. It is also refused when another record now holds its email address or domain.

Margince archives some records on its own, such as emails it judged to be of no use. Those show in **Change history** in the Worklist, with the other work Margince did for you. A contact, company or deal there has its own **Undo**.

 You cannot bring back an archived email or meeting yet. You cannot bring back a project from the app; create it again, or ask an admin. An archived record takes no edits or merges. Tags, pipelines and teams do have a **Restore**; for a team, an Admin turns on **Show archived teams** first. You can open a disqualified lead again with **Reopen**.
Also called: unarchive, undelete, bring back a record.

### Can I undo a record Margince created?
Yes. **Change history** in the Worklist groups what Margince created on its own. For example, "Created contact" holds the contacts it found in your mail. Open the line to see every record, and press **Undo** on one to archive it. The same **Undo** is on the "Created" entry in the record's history.

Undo is refused once a colleague has changed the record, so their work is never archived with it. A lead cannot be undone this way; disqualify it instead.
Also called: remove an imported contact, take back an automatic record.

### How do I delete a contact or company?
You cannot delete a company or a contact in Margince: there is no delete button for a contact, company, lead, deal or project. To remove one, archive it (open the record, choose **More actions** → **Archive**). That keeps the record but takes it off the live lists.

A contact's data is destroyed only by an erasure request or a retention rule. No erasure request or retention rule reaches a company. See [What is kept, what is destroyed](retention-exports-and-deletion.md). Files and knowledge documents do have their own **Delete**.
Also called: delete a company, remove a company, delete a contact, remove permanently, erase.

## Notes and activities

Margince has no notes of their own: a note is an activity. The kinds of activity are **email, call, meeting, note, task, message.**

### Where can I see everything that happened with a customer?
To see everything that happened with a contact or company in Margince, open the record's **History** tab. **All** is one timeline of emails, meetings, calls, notes, tasks and messages. Field changes are listed under **Changes** alone. **Show more** opens a mail row's full text; **Show less** folds it, while its opener opens the reader.
1. Under **Timeline filter**, pick **All**, **Threads** (email conversations) or **Changes**.
2. Cut it down with **All kinds** (Email, Calls, Meetings, Notes…), **Search this timeline**, and the From and To dates.
A company's History also holds what reached it through its deals and contacts. An email thread folds while messages sit together; other activity splits it, with links between parts.

An agent's entry says **Agent**. Point at it to read "Made by Claude for Anna Weber". It reads "Automated by an agent" when it worked for nobody.
Also called: timeline, activity log, customer history, interaction history, newest email.

### How do I log a note, call or meeting on a record?
To log an activity in Margince, open the contact, company, lead or deal and choose **Log activity** in its header.
1. Pick the **Type**: Note, Task, Call, Meeting or Message. **Message** records a chat, such as a WhatsApp conversation. Pick its **Chat app** too. **Message** shows only when your installation knows a chat app.
2. Set the **Date** (or **Due date** for a task), and the **Assignee** for a task. A task can also take a **Time (optional)**, such as the hour you agreed to call back. Its reminder comes due at that hour. Without a time, a task is due at the end of the company's day. A timed task shows the time you chose, and names its zone if yours differs.
3. For a call or meeting, add the contacts who took part under **Other attendees**, or **Attendees** on a company. Add colleagues who took part under **Colleagues who attended**. A call also takes an **Outcome**, such as **Reached** or **Not reached**, and then needs no subject. History and the **Overview** show the outcome beside **Call**, and a call with no subject takes it as its title. Only **Reached** and **Put through** count as contact.
4. Enter a **Subject** (optional for calls and messages) and the **Details**. **Details** keeps its format, such as lists, headings and links. You can paste it from a document or as markdown. If you enter a call or meeting transcript, tick **This text is a transcript**. The text then stays plain, and you can paste it or use **Or upload a file** (`.txt` only).
5. Add any files under **Attach files**, then choose **Log**. A call or meeting shows in the History of each contact you named, and of their companies.
Without permission you see "You do not have permission to log activities on this record." A contact shared at **Read** refuses **Log activity** and **Add task**, and has no **Meet** or **Book a meeting**. Ask its owner to share it at **Write**.
Also called: add a note, record a call, write a comment, log a WhatsApp chat.

### How do I read a whole note, call or meeting from a contact's Overview?
To read a whole note, call or meeting from a contact's **Overview** in Margince, choose **View** beside the entry in the **What was said** card. The whole entry opens beside the page, and closing it goes back to the card. An email opens from its subject, and an entry you may not read has no **View**.
Also called: open a note, see the full call notes, read a meeting in full.
### How do I add a task on a record?
To add a task in Margince, open the contact, company, lead, deal or project, choose **More actions** in its header, then **Add task**. Enter a **Subject** (required), a **Task type**, a **Due date**, an optional **Time** and an **Assignee**, which starts on **Me**, then choose **Add task**. History marks tasks **Open** or **Completed** and names an open one's holder and due day; [a company's Tasks tab](company-tasks.md#what-is-on-a-companys-tasks-tab) lists the open ones. Choose **Open task** for **Done**, **Snooze 1 day** and **Move to**, which also takes a time. A snoozed task moves one day later, or to tomorrow if that is later, and keeps its time.
Also called: create a to-do, follow-up, reminder.

The card at the top of every record's **Overview** names the next step, never a past meeting, with the buttons that do it. On a contact or company it can be a task's subject and the email it came from, with **View full thread**. Under the step the card shows the last exchange, such as **Last meeting** with **View meeting**. It adds **Waiting on them** if you wrote last, or **Your turn to answer** if they did. With no open task, a contact's card offers **Add follow-up** if you may log activity, under **No follow-up task recorded.** If you may only read the record, the card says so where the buttons would be, and a button that only opens something stays.

Under that card, a contact's **Overview** has a **Commitments** card. It lists the open tasks filed for the contact and the promises read from their conversations, the same ones the card at the top counts. A promise that is now a task shows once, as the task, with the words it was read from. Each row says who holds it and its due date; **Due today** and **Overdue** appear only on those days. Select a task to open it, or tick it to mark it done; a task you may not change has no tick. **All tasks** opens the whole task list.

The **Open tasks** card lists the reminders Margince filed, such as a check-in, other than the one the top card names. With none open, the card is not shown, unless you may not see the tasks. A company's **Other open tasks** card lists every other open task, and a project's **Open tasks** card also lists the task the top card names.

The top card on a contact or company leads with your own work. Work nobody holds counts as the record owner's, or as yours when the record has no owner. When only colleagues have open work there, the card says so, as in "2 colleagues have 3 open tasks here", also after **Not now**. It offers **Open the tasks**, or **Open the contact** on a company where they hold only promises read from mail or a meeting.  A reminder Margince filed counts as nobody's work. With nothing else to show, the card shows the first open task, even a colleague's reminder, and names who holds it.

The **Related deals** card lists the open deals the contact is part of. That is a deal they hold a seat on, or one with a meeting or task filed to both. Each row says which, and a role shows only when the seat records one. A deal of their company with no such tie is not listed; **View company deals** opens the company's deals.
### What does "New email" at the top of a record mean?
A mail, chat message or website form nobody has replied to shows as the next step on the record's **Overview** for up to 7 days. **Read email** (or **Read message**, **Read form**) opens it. **Create task** makes it a task, and finishing a task for a request marks the request as done. When a late task or something else urgent is next, it waits under **+1 more** below that step. It goes away once you reply or a task stands for it, and **Noticed** hides it in this browser.
Also called: just in, new mail on a record, email with no reply, website form lead.
### What does Done do on "Waiting for their reply"?
When you wrote last and the contact has not answered, the card at the top of the contact's **Overview** says **Waiting for their reply**. From day 7 it says they have gone quiet. **Done** says you need no answer to that message. It hides both cards, and the Worklist row for the same message. It is your choice alone: colleagues still see the card.
Also called: no reply needed, stop waiting, mark answered.

A message a colleague sent shows no **Done**. A new message from either side brings the card back, and **Undo** brings it back at once. **Done** shows only where it changes something. **Not now** hides the card for you alone until what it shows changes. Where you cannot edit the record, it reads **Hide for me**. A read seat sees neither.

One activity can link to many records at once, such as a contact and a deal. Everyone can see one you log with no links. A *captured* message with nothing to link to stays held, because nothing has judged who it belongs to. A call or meeting logged from a contact or company also goes on the company's one open deal. With several open deals, choose one or **No deal**. A call with an outcome counts as contact only for **Reached** and **Put through**; a call with no outcome also counts.

A meeting holds a status: **booked, held, no-show, canceled, rescheduled.** **Activities are never fully deleted.** If something is filed on the wrong record, the fix is **File under another record…**, not delete. The top card can lead with a meeting you are invited to; see [what it says about a meeting](meetings-and-booking.md#what-does-the-top-card-say-about-a-meeting).
### How do I edit or delete a note, call or meeting I logged?
On a held meeting, choose **More actions → Edit**; calendar-held fields stay read-only, and a started meeting [records its outcome](meetings-and-booking.md#how-do-i-record-what-came-of-a-meeting). On a call or meeting you logged yourself, **More actions** offers "Edit attendees" to add or remove the contacts and colleagues who took part. The colleague who logged it stays, a calendar meeting keeps its calendar's guests, and removing someone does not take them off the deal. A note or task has no Edit: log a new activity to correct one. **More actions** (⋯) offers **File under another record…**, **Change visibility** (except on email) and **Archive**; open tasks offer **Move to**, **Snooze 1 day** and **Done**. When relinking an activity, **Replace existing link** replaces a link rather than adding one.

To take an activity off the History, choose **Archive** and confirm. You may archive a note, task, call or meeting you logged yourself, including one your agent logged for you. Sent or captured email and messages, calendar meetings and colleagues' entries need a role that may delete activities: Team lead, Management, Ops or Admin. Anyone else sees **Archive** greyed out with the reason. A meeting you invited someone to through Margince cannot be archived while the invitation stands: change or [cancel it](meetings-and-booking.md#how-do-i-cancel-a-meeting) through the invitation.
Also called: fix a note, delete a note, remove a duplicate note, change a task's due date, move an email.
### Can I mention a colleague or comment on a record?
Margince has no @mentions and no comments on a record. On a company, deal or project, use **Messenger** in the header to write to a colleague or the assigned team. Private messages stay out of the record history unless you choose to share an outcome; see [Messenger](messenger.md).

To leave a lasting record, log a **Note** with **Log activity**. Or give a colleague a task with **Add task** and pick them as **Assignee**. To ask a colleague to introduce you, use **Request introduction** on the contact.
Also called: tag a teammate, @mention, leave a comment, notify a colleague.
### Who can see a note, call or meeting I log?
A note, call or meeting you log in Margince can be read by anyone who can open at least one record it is linked to. One with no links can be read by everyone. To see who may read it, open **More actions** (⋯) on it in the timeline and press **Change visibility**. Choose **Participants only** or name the colleagues and teams who may read it, and press **Save visibility**. Colleagues not in that group see that it is there, not what it says, and an admin's wider access does not change that. Captured mail works in another way: see [Who can see an email](who-can-see-an-email.md).

Also called: private note, who sees my notes, hide a call, make a note private.

Who can see a captured message comes from the mailbox it was brought in from. A new mailbox holds its mail until Margince judges the thread to be ordinary. Change it by sharing the thread; the message itself has no visibility setting.

## Putting a change back
### How do I undo a change on a record?
To undo a change in Margince, open the record's history and choose **Undo** on the entry. On a contact, lead or deal, open the **History** tab and pick **Changes**; on a company, choose **More actions** → **Full history**.
1. Find the entry and choose **Undo**.
<!-- prose:allow residue quotes the Undo this change? dialog title as the screen shows it -->
2. If it changed more than one field, or a link between records, confirm in **Undo this change?**.
An undone change folds into one line with **Redo** and **Show both changes** on it. If it changed more than one field, confirm the question that names them. Where **Undo** is refused, the button says why before you press it. Only a human can undo; an agent cannot.
Also called: revert, roll back, put a change back.

Every Margince record keeps a history of what changed, who changed it and when. You can put back a single **entry** as a whole; you cannot take the record back to a point in time. There is no undo for a single field: if one change changed four fields, all four go back together, and the question lists them:
<!-- prose:allow residue quotes the undo confirmation as the screen shows it -->
"{count} fields revert to their values before this change:".

Putting a change back is an ordinary edit. It follows the same rules as typing the old value yourself, and shows in the history as its own entry, which you can undo too.
Not every entry can be put back, and the history says which and why before you press anything. The reasons you will see:

- **The field changed again since.** Putting the entry back would lose whatever was written after it, so it is refused. The reason names the field, so you can look at what happened in between and decide.
- **The record was archived.** A change cannot be put back on an archived record; bring a contact, company or deal back first with **Undo** on its archive entry.
- **You cannot make that change by hand.** Some entries record changes no edit can make, such as clearing a field that must not be empty. They show as history only.
- **The earlier text held a password.** History keeps a password, an access key or a token only masked. A note still holds the text you typed, so putting the masked text back would replace it, and the change is refused. An email is always stored masked, so an email change can still be put back.

If someone else edits the record between your reading the screen and pressing the button, the change is refused and nothing is written. Read the reason, look at the record again, and decide from what is there now.
**An agent cannot put a change back.** Only a human can undo a change.
### Can two users edit the same record at the same time?
Yes. Two users can edit one contact, company, deal or lead in Margince at once. Each save changes only the fields that user changed, so edits to different fields both go through. If a colleague saved the same field first, your save is refused with "This record changed after you opened it. Reload it to see the change, then make yours again."

Nothing from your form is saved; close it, load the record again, check the new value and edit again. A project or offer refuses the save after any change since you opened it. Nothing locks a record or shows who else has it open.
Also called: edit conflict, simultaneous editing, someone overwrote my change.

## Custom fields

Custom fields in Margince are fields your company adds to the ones every Margince has. The types are **text**, **number**, **date**, **currency**, **picklist**, **multiple choice**, **yes/no** and **web address**, on contacts, companies, deals, leads, projects, contracts and activities. A field of many choices holds many answers at once, and a filter finds the record by any one of them. A web address field takes only an `http://` or `https://` address and shows it as a link.
### How do I add a custom field?
To add a custom field in Margince, open Settings → **Records and fields**, pick the **Object**, and choose **New field**.
1. Choose the **Object**: Deal, Company, Contact, Lead, Project, Contract or Activity.
2. Choose **New field**, enter a **Label** and pick a **Type**. A picklist needs its choices, and a currency field needs its currency. Untick **In create forms** to keep the field out of the dialog that creates a record.
3. Confirm with **Add field**.
The new field then shows on the record page, and in the create form unless you unticked it. Without the right to change fields you see **Read-only settings** at the top of the page. More on fields is in [Settings](settings.md).
Also called: custom property, extra column, new attribute, hide a field on new records.

**A custom field on activities** is offered on every call, meeting, note and task you log, unless you pick types under **Shows on**. **A custom field on deals** is offered on every deal, unless you pick pipelines under **Shows in**. You can pick them when you add the field, or in its row later. You fill an activity field in **Log activity**, and on a meeting you change it in **Add notes**. A value saved before you changed the setting stays, and the form still shows it so you can clear it. A colleague who may not read the activity does not see the field.

Renaming a field changes its label and keeps your reports working. To name a field and its choices per language, choose **Names in other languages** in its row menu. A colleague whose Margince is in that language sees those names in forms and on records. To take a field out of create forms later, turn off its switch under **In create forms**. The record page still shows it, and you can edit it there.

A deal or company picklist or yes/no field has a switch under **In reports**. Turn it on to group and filter deal reports by that field. A company field groups each deal by its company's value. Everyone who reads deal reports then sees the field's name and choices. **Recent field changes** under the list shows who changed a field, on which record type, and what the change did, such as **Renamed**. You see it only with the right to read the audit log.
### How do I change the choices of a field?
To change the choices of a **picklist** or **multiple choice** field, choose **Edit choices** in its row menu in Settings → **Records and fields**. Each choice shows how many records hold it, and before you save Margince says how many lose a removed choice. Add one with **Add option**, take one away with **Remove option**, and choose **Save**; a field keeps at least one choice. Saving takes a removed choice off each record: a picklist record has no value left, and a **multiple choice** record keeps the rest. Each record's history shows the change, and a saved filter that names the removed choice finds no record by it.
Also called: delete a picklist value, retire an option.

## Tags

A tag is a shared word this company files records under. Anyone can put one on a record; **only admin and ops seats** add, rename or retire them. Every tag has its own page that lists the records with it, grouped by type.
### How do I tag a record?
To tag a contact, company, deal or lead in Margince, open the record and its **More details**. Press **Edit** there, then **Change Tags**, then **Add tag**. On a contact that has tags, you can also choose **Add tag** under **Tags**. On a lead, that **Edit** may sit beside **Registration**, or in **About** while **More details** is empty.
1. Type in **Search tags** and pick a tag. A tag the record already has shows **Already added**.
2. After you tag a contact, Margince may ask "Also tag {company} with {tag}?". It asks when you may change their current company and the company has no such tag yet. **Tag {company}** adds it there too. **Not now** changes nothing.
3. After you tag a company that has contacts, Margince asks "Also tag contacts at this company with {tag}?". **Choose contacts** lists who works there now, each with a box to tick. A contact who already has the tag shows "(already tagged)". **Continue** previews the change like any bulk change. The preview names each contact you may not change, and the result offers **Undo**.
4. To take one off, choose **Remove {name}** on the tag. It comes off at once. The toast "{name} removed from this record" offers **Undo**. **Undo** puts the tag back with the same name and date under **Added by**. A retired tag comes off with no **Undo**.

To see who put a tag on a record and when, point at the tag or move to it with the keyboard.

Anyone can put a tag on a record; only Admin and Ops users create, rename or retire one, in **Settings → Records and fields → Tags**. If no tag matches, an Admin or Ops user gets **Create tag {name}**, also in a bulk change. It creates the tag and adds it, or makes it the tag of the bulk change. If the tag is created but not added, a message says so, and you can pick it in the list again. Others are told who can add a tag, and with lists on, a seat that may create lists also gets **Add to a Shortlist instead**.
Also called: label, add a label, categorise a record.

Renaming a tag renames it everywhere, because every record shares the one tag.

- **Retire** takes a tag out of use without changing the records that have it, and **Restore** brings it back.
- **Merge** puts one tag into another and **cannot be undone**. The warning reads: "Records carrying {name} will carry the other tag instead, and the name is released for anyone to use again". After that it reports what moved: "{moved} records moved to the surviving tag. {collapsed} already carried both, so their duplicate was dropped". An agent may not merge tags on its own; it can only suggest a merge for a human to approve. The merged tag stays in the list as "Merged into {name}", with no **Restore**, and its page links the tag that was kept.

### Can Margince suggest a tag from mail and meeting notes?
Yes, for tags an admin marks as suggested. Margince never adds such a tag by itself: you accept or dismiss each suggestion.

1. In **Settings → Records and fields → Tags**, choose **Edit** on the tag.
2. Under **What shows interest**, describe it in plain words, for example "asks about pricing or a demo of Product X".
3. Tick "Suggest this tag when mail, meetings, notes or calls show this interest" and save.

Once an hour Margince looks at the captured mail, meetings, notes and calls of the last 30 days. When one of them matches the description, it suggests the tag on the contact or company that item is filed under. With an AI model set up for tag suggestions, the model reads each new item once and judges it by the tag descriptions. After an admin changes any suggested tag, suggestions wait while the model reads the last 30 days again, up to 200 items an hour.

Without an AI model, Margince matches each part of the description between commas instead. Each part needs at least three characters, and case does not matter.

A suggestion waits in your Worklist with the other decisions. It names the tag and lists each mail, meeting, note or call it came from. **Add tag** puts the tag on the record as you, and then offers it to the company or its contacts as above. **Not this tag** dismisses it for everyone. The same tag returns only when a newer item matches the description.

You see a suggestion only when you may read the record and every item it lists. A suggestion that came from mail only its owner can read is shown to that owner alone.

## Money
Margince stores every amount as a whole number of the currency's smallest unit, such as cents for euros, together with its currency. Most currencies have two places after the point; some, such as yen, won and dong, have none.
**Two currencies are never added together.** A column that holds more than one currency shows no total at all; it says "several currencies, no single total". Margince does not guess an exchange rate to add euros to dollars.
