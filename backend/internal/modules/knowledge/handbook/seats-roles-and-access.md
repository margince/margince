<!-- prose:plain -->
<!-- describes: frontend/src/features/analytics/handoffassignee.tsx backend/internal/compose/memberhandoff/handlers.go frontend/src/features/settings/users-handover.tsx backend/internal/compose/handover.go frontend/src/features/settings/users-rolecell.tsx backend/internal/modules/capture/captureauthority.go frontend/src/features/settings/users-admin.tsx frontend/src/features/settings/users-memberverbs.tsx backend/internal/modules/identity/invitemail.go frontend/src/features/settings/roles-settings.tsx frontend/src/components/share.tsx frontend/src/components/share.accessrow.tsx frontend/src/components/share.body.tsx frontend/src/components/share.confirmation.tsx frontend/src/components/share.limited.tsx frontend/src/components/share.roster.ts frontend/src/components/sharerecord.ts frontend/src/components/sharerevoke.tsx frontend/src/components/recordaccess.tsx frontend/src/components/recordaccesspanel.tsx backend/internal/modules/identity/internal/policy/defaults.go backend/internal/modules/identity/memberedit.go backend/internal/modules/identity/memberretirement.go backend/internal/modules/identity/membermerge.go backend/internal/modules/identity/seatceiling.go backend/internal/modules/identity/invite.go backend/internal/platform/auth/rowscope.go backend/internal/platform/auth/attachscope.go backend/internal/modules/contacts/relationship.go backend/internal/platform/auth/fieldmask.go backend/internal/modules/identity/roster.go frontend/src/components/recordteamassign.tsx backend/internal/modules/assignments/assignments_read.go backend/internal/modules/identity/ownercarry.go backend/internal/modules/contacts/contactcasesettings.go backend/internal/modules/contacts/contactcasedecide.go frontend/src/features/settings/sharedmergereviews.tsx backend/internal/modules/contacts/duplicatepairmerge.go frontend/src/app/licensebanner.tsx -->
# Seats, roles and who can see what

What you can do in Margince is decided by three things, and one cannot stand in for another:

1. **Your seat**: full or read-only. It comes from the licence.
2. **Your role**: what kinds of record you may act on.
3. **Row scope**: which records you may act on.

A "no" from any one of them is a no. **Settings → Overview** shows your own answer under **Your role**, **Your seat**, **Records you can read** and **Records you can change**. A role with no right to change records, or a read seat, reads **None** under **Records you can change**, whatever its row scope.

## Managing colleagues, roles and teams

### How do I invite a colleague to Margince?
To invite a colleague to Margince, open **Settings → Members** and choose **Invite member** at the top of the page.
1. Open the account menu at the top right and choose **Settings**, then **Members**.
2. Choose **Invite member**.
3. Fill **Email** (required) and **Full name** (required).
4. Pick a **Role** and tick any **Teams** they should join. If your company has more than one legal entity, also pick the **Legal entity** they work for. It starts on your main company.
5. Check the **User access** preview, then choose **Invite**.
You need the permission to manage users. To pick the legal entity you also need the permission to change a legal entity. A role that may only read the page sees **Read-only settings** and no **Invite member**. An invite is refused when no seat is left.
Also called: add a user, add a teammate, create an account, onboard a colleague.

### What if the invitation email did not arrive?
You can send a new invitation to any colleague who has not set a password yet. This covers a link that expired after 7 days, an email that went to spam, and a colleague added without an invitation email. If the mail server refuses the invitation email, their row in **Settings → Members** shows **Invitation email failed**. If inviting says "Margince could not confirm the invitation", look for the colleague in the list before you invite again. An address that already waits on an invitation is refused, so use **Resend invitation** on that row.
1. Check the email address on their row. If it is wrong, deactivate the seat and invite the right address.
2. Open the **Actions for {name}** menu on their row and choose **Resend invitation**.
3. The note "Invitation sent again to {name}" confirms it. The new email carries a new link, and any older link stops working.
**Resend invitation** shows only when Margince can send email. Margince does not try again by itself. If the email still does not arrive, choose **Get set-password link** and pass the link on yourself. Also called: invite failed, invitation not received, invitation expired, resend invite.

### How do I change someone's role or make someone an admin?
To change a colleague's role in Margince, open **Settings → Members** and press the role on their row.
1. Open **Settings → Members**.
2. Find the colleague in the **Members** list.
3. Press the role on their row, or the edit mark beside it. It reads **Not set** when they hold no role. In the dialog pick **Admin**, **Management**, **Team lead**, **User**, **Read-only** or **Ops**, and press **Save**. Nothing is stored until **Save**; **Cancel** or Esc closes without saving.
4. The note "Role changed for {name}" confirms it.
Saving a role takes the place of every role they held. Only an Admin can give or take away the Admin role. Also called: promote, demote, change permissions, make admin.

### Why can a colleague not connect their mailbox?
A role that cannot record activities cannot connect a mailbox or calendar. Read-only is the shipped role that cannot. A custom role needs create rights on activities, contacts and leads. The colleague sees no connect button, and one sentence says to ask an admin.

When you pick such a role for a member, the dialog says how many of their mailboxes will stop. A stopped mailbox shows as a role problem in System health. It starts again by itself once their role can record activities. Also called: cannot connect Gmail, cannot connect Outlook, mailbox stopped, capture paused.

### How do I find and edit a colleague?
Open **Settings → Members**. The list loads every member, including invited and deactivated colleagues. Use **Search members** to find a name or email address.

Open the colleague's actions menu and choose **Edit member**. Change their name, email, role or teams, then choose **Save member**. You can correct an email before the account has been used to sign in. Used sign-in addresses are protected. Team membership changes require an Admin.

If another administrator changed the account while you were editing, choose **Reload member**, review the current values and apply your changes again.

### How do I remove a user from Margince?
To stop a colleague signing in while keeping their account in the list, choose **Deactivate** in their actions menu. You can bring it back, and it frees their seat.

To remove the account from the member list, deactivate it first, then choose **Remove member**. Choose a colleague to receive any remaining CRM work and review the preview. Resolve the listed items before confirming. Private lists move to that colleague too. That member’s personal saved views are archived when the account is removed.

Personal alerts are archived. Private contacts and companies move to the receiving colleague. Activity reader lists stay the same; activity already shared with the readers of a record may become visible to its new owner. The original names stay in history.

You cannot remove your own account or the last active admin. Removal cannot be undone. The email address stays in use to keep the names on past work. Use Deactivate when the colleague may return. It does not erase past work.

### How do I merge duplicate accounts for the same colleague?

Open the duplicate account's actions menu and choose **Merge duplicate**. Select the **Account to keep**, review the work and items, then confirm. You cannot select your own account as the account to keep. The duplicate leaves the member list. An account nobody has used (no password, no sign-in, no linked sign-in provider) merges at once. The editor of the account that stays lists the accounts merged into it.

A used account merges only after confirmation. Pick the account to keep, then choose **Ask for confirmation**. Each of the two holders gets a link by email. The link signs nobody in and works once, for three days. When both have confirmed, the dialog lets you merge. A deactivated account needs no confirmation because its holder cannot give one, so two deactivated accounts merge on your say alone.

You are never one of the two accounts, and two active accounts never merge on your say alone. The password, linked sign-in providers and second factor of the merged account do not move. Connected mailboxes are disconnected, and the account that stays connects its own. When an account cannot be merged, **Merge duplicate** stays in the menu greyed out, and the menu says why. The account that stays keeps its name, email, roles, teams and sign-in settings, and retains the original account’s private records and mail. If the account you keep is deactivated, reactivate it after merging.

### How do I reactivate a deactivated user?
To bring back a colleague you deactivated, open **Settings → Members**. Open the **Actions for {name}** menu on their row and choose **Reactivate**.

A colleague without a password returns to **Invited**, meaning sign-in setup is pending. You can still edit their name, role and teams before their first sign-in. A colleague who already has a password returns to **Active** and must sign in again. Bringing them back takes a full seat again, so it is refused when the licence is full.
Also called: restore a user, re-enable an account.

### A colleague left: who gets their deals, and how do I reassign their records?
When a colleague leaves and you deactivate them in Margince, they stay the owner of their deals, leads, contacts, companies and projects. Nothing gets a new owner on its own. Hand the work over in **Settings → Members**, before or after you deactivate them.
1. Open **Settings → Members**.
2. Open the **Actions for {name}** menu on their row and choose **Hand over work**.
3. The box says what they still own. Pick the colleague under **Give it to** and press **Hand over**.

Every lead, contact, company, deal, project and open task you may change moves to that colleague, and so does every live webhook they own. Pending sales handoffs and record responsibilities move when both you and the receiver can work the record. The **On the deal** label that Margince adds is not work: a handover of a deactivated colleague ends it, and it never blocks a removal. A record that cannot move stays in the box, with a link, what stayed and why. The box says what to do: share the record with the receiver, ask its owner or an admin, or turn the role on again. Accepted handoffs keep their original credit.

On a waiting handoff in your prospecting panel, choose **Reassign handoff** to change its receiver. You need write access to the prospect; the receiver needs it too. This also works for a private prospect without giving an administrator access to it.

Automations and Deal Rooms stay where they are. Privacy cases need an officer to reassign them in their own queue. Introduction requests need their requester to choose another route; handing over records does not hand over a personal relationship. The **Deactivate {name}?** box also says what they still own and offers **Hand over work**. It also gives the receiver the held business mail: see [The held mail of a colleague who left](mail-of-a-colleague-who-left.md).

Some contacts and companies only the colleague who left could see. They move too once the colleague is deactivated, and stay visible to the new owner alone. Their saved email drafts also move only once they are deactivated; before that, nobody else can open them, not even an admin. After the handover, only the new colleague can open them. Where the new colleague already has a draft in the same place, theirs stays and the old one is deleted. A draft for a scheduled or held message stays with the colleague who left.

Until you hand it over, their open work still counts in their team's Worklist and numbers. Their name shows as "(left)", and their Worklist rows say the work needs a new owner.

To give their records to several colleagues, filter a list by **Owner** instead. A colleague who left shows there as "(deactivated)". Tick the rows and press **Assign owner** in the bar for many rows. See [Lists, filters and views](lists-filters-and-views.md).
Also called: offboarding, handover, a rep left, transfer a colleague's accounts.

### How do I reset someone's password?
To reset a colleague's password in Margince, open **Settings → Members**. Open the **Actions for {name}** menu on their row and choose **Get set-password link**.
1. Choose **Get set-password link**.
2. Choose **Copy link** in the **Set-password link for {name}** box.
3. Send it to them yourself. The box says: "Send this link to the member through a trusted channel. It works once and is shown only now."
The box shows when the link ends. To change your own password, use **Settings → Account → Change password** instead. Also called: forgot password, password reset, locked out.

### How do I let in a colleague who lost their two-step sign-in?
To let a colleague in who lost both their phone app and their backup codes, open **Settings → Members**. Open the **Actions for {name}** menu on their row and choose **Remove two-step sign-in**.
1. Choose **Remove two-step sign-in**.
2. Read the box and choose **Remove two-step sign-in** again.

They are signed out everywhere, and their password alone signs them in until they set up two-step sign-in again. If your installation requires it, Margince asks them to set it up again at once. The menu offers this only for a colleague who has two-step sign-in on. It never shows on your own row: you remove your own in **Settings → Account**, with a code. The audit log records who removed it.
Also called: lost phone, lost backup codes, reset two-step sign-in, reset MFA.

### How do I create a team?
To create a team in Margince, open **Settings → Teams** and choose **New team** at the top of the page.
1. Open **Settings → Teams**.
2. Choose **New team**.
3. Fill **Team name** (required), for example "DACH Sales".
4. Choose **Create team**.
To add colleagues, an Admin chooses the team's name and picks them under **Add member**. The remove button beside a member takes them off the team. You can add active or invited human users. A role that may only read the page sees **Read-only settings** and no **New team**.
Also called: group, squad, sales team.

### How do I change someone's seat from read to full?
Margince has no screen to switch a seat between full and read-only. Every invite creates a full seat, and **Settings → Overview** shows which seat you hold. To change a seat, ask whoever runs your Margince. A read seat that tries to change something is told: "This seat is read-only, so the request was refused. Ask an administrator to upgrade the seat."
Also called: upgrade a seat, viewer licence.

## A word on words

The word **company** is used for two things in Margince, and the screen always says which one it means. Your own company is the one that uses Margince: "Everyone in the company", "Whole company", "Company name". A *company record* is a business you work with, listed under Companies.

An **installation** is one running copy of Margince, looked after by whoever runs it. One installation is for one company.

## Seats: full seat and read seat

Margince has two kinds of seat, a full seat and a read seat.

**A full seat** can read and change things, but only as its role and row scope allow.

**A read seat** can read, and can never change anything, whatever the role says. The seat is checked *before* the role, so no mix of permissions gets past it. The refusal is plain: "This seat is read-only, so the request was refused. Ask an administrator to upgrade the seat." A write share to a read seat is refused the same way.

**Only full seats are counted against your licence.** You can have as many read seats as you like, and they are never counted.

Agents get seats too. An agent seat is always a full seat, and it is **not counted against your licence**. The licence says a seat is one named human, and agents that act for a counted seat do not count.

That does not let a Margince do work without limit through agents. An agent may act only where a counted seat stands behind it. So a Margince with no seats has nobody for an agent to act for.

**A new installation starts with no agent.** What an agent may do comes from the passports colleagues make for it and the connections they approve, never from a role of its own. See [Agents, passports and what they may do](agents-and-passports.md).

### The licence

**Settings → Seats and license** shows the **Seats** in use as "{used} of {granted}", or "No limit" if nothing limits them.

When more seats are in use than the licence allows, Margince says:

> No one loses access and no seat is removed, but no new member can be invited until the count is within the entitlement. Deactivate a member or raise the entitlement.

Before the licence ends, this page warns you, as long before the end date as the grace period of the licence lasts. If the licence reports no grace end later than its end date, the warning shows at once. Once the licence has ended, Margince is read-only for 10 days, and then locks the same way as when [the trial](the-trial.md) ends. A licence whose key is not valid locks Margince at once, and Margince does not keep working in the rest of the grace period. While the licence is in it, the lock screen tells a member who may read the licence the day the grace period ends. Also called: licence expired, grace period.

Margince checks the licence itself when it starts, and again once a day. The licence check never calls out or reports back to anyone. When your server admin replaces the licence file, an admin or ops member can press **Check now** on this page to check it at once. You cannot type a licence into Margince. A Margince you set up yourself first runs for 14 days with no licence: see [The trial](the-trial.md).

## The six roles

Margince comes with six roles: Admin, Ops, Management, Team lead, User and Read-only.

| Role | Sees | Changes |
|---|---|---|
| **Admin** | every normal record, and all settings | everything, settings included |
| **Ops** | every normal record, and all settings except **Members**, **Audit log** and **Reset data** | most of the daily work, but not members, teams, the audit log, the privacy list or a reset |
| **Management** | every record in the company | every record; no admin rights |
| **Team lead** | records | records owned by anyone on a live team with them; settings read-only; no access to exchange rates, AI prices, imports or retention |
| **User** | records, and these settings read-only: the rest of the sales settings, **Knowledge** and **Teams** | records they own; their own settings, **Products and offers** and **Mail capture** (adding only); all of their own saved views |
| **Read-only** | every record, and these settings read-only: **Writing style**, **Teams**, the sales settings, **Mail capture** and **Knowledge** | no records; their own **Account**, **Notifications**, **AI assistants** and **Connections** settings, and their own saved views; cannot connect a mailbox |

This is the biggest difference between Admin and Ops: **Ops cannot manage members or teams.** It also cannot read the audit log or the privacy list, or reset the installation. It reads the list of roles but does not edit it. Everything else in daily running belongs to Ops.

A member with **no** role sees nothing at all. Every check starts from no. If someone says the app is empty, check their role first.

If you hold more than one role, you get the most that any of them allows.

You can copy and change roles in **Settings → Roles and permissions**. A new role starts as a copy of another (**New role**, then **Copy rights from**). Only an Admin copies, restores or widens a role; other users who may edit roles rename, narrow or archive one. An archived role gives nothing. The table above shows the six roles as they come. A changed or custom role reaches what its permissions allow.

An extension added to your installation can bring its own rights, listed in the same screen. If the extension names a starting grant for a role, Margince fills it in once, at the first start that includes that grant. It fills only a role that has no entry for that right. After that, your changes stand. Turn a right off and it stays off, even after an upgrade. Your own roles never get a starting grant, so tick what they need.

## Row scope: which records, not which kinds

Row scope has three levels: **own**, **team**, **all**.

- **own**: records you own, plus records nobody owns
- **team**: those, plus records owned by your teammates
- **all**: everything in the company

This is not how most CRM products work. Row scope does not narrow reading: a seat reads every record of each kind its role may read, in the whole company. The **User access** preview names the kinds a role may read: "Reads all contacts, companies, deals, leads and projects in the company." A role with no right to change records reads "Changes no records." Row scope decides which records you may change. This includes projects.

Two exceptions count for every role, Admin included:

- **Mail and meetings you were not part of.** Mail and meetings have their own
  list of who may see them, and no role changes that.
- **A captured contact still private to its owner.** A connection creates a
  contact from a message that nothing has judged yet. The contact belongs to the colleague whose mailbox made it, until Margince judges the sender or the owner makes it public. An admin cannot open it either. So when you connect a mailbox with a year of history, the whole company does not see everyone in its mail history. That may include a lawyer or a doctor.

A shared pipeline is the default. A share on one record can widen access further. Saved views, automations and your writing voice keep the owner rule; a shared list shows each reader only the records they may see.

**Only Team lead has team scope.** A Team lead reads and works on the records of everyone who shares a live team with them, with no share set up first. A Team lead who belongs to no team reaches only their own records.

**User has the scope own.** For every role but Team lead, being on a team with someone does not by itself let you edit their records. That takes a share made for it, or a seat with no row limit. Everyone can read a record with **no owner**. Until someone claims it, only a seat with no row limit or a write share on it can write to it.

**Adding to a record counts as changing it.** Logging an activity, note or task on a record, adding a file, or moving an activity onto it needs the right to edit the record. You have it when you own the record, when your team owns it and you are its Team lead, or through a write share. On a record you can only read, most of these buttons are not shown, and a save is refused, for your agent too. You can still name the record on your own new deal, lead or project. Mail and meetings Margince reads from your mailbox are still filed on it, and so is a reply you send to a message filed there. A relationship belongs to one of its two records: a job to the contact, a partnership to the company, a stakeholder seat to the deal. So on a company you can only view, you can still add and edit the job of a contact you can edit. To remove a job or a partnership, your role must also allow deleting relationships.

A contact or company that a colleague keeps private reaches you only through a share. A read share lets you only read it, Admin included. A write share also lets you edit its fields, add to it, share it and take it over. An open task on it from a colleague who may change it lets you edit its fields and add to it. The task does not let you change the owner, share the record or take it over. A task shows you no record you could not already see.

## The owner and responsibility roles

A contact, company, lead, deal or project can have one **owner**. When it has one, the owner is the colleague who holds the sales responsibility for the record.

The owner also decides who else may change it. Row scope reads the owner: a User changes the records they own, and a Team lead changes the records of their team. The owner can share the record with a colleague or a team. Someone who holds it through a read share cannot change its owner or its sharing. A write share lets them.

A **responsibility role** is a label for what someone looks after on a company, deal or project, such as **Account manager** or **Technical contact**. You set them on a record under **Responsibilities**. Admin and Ops keep the list in **Settings → Records and fields → Responsibility roles**.

A responsibility role controls nothing:

- It gives no access to the record, and takes none away.
- It does not change the owner. Nothing links the owner to the **Account manager** role, so the owner may hold it, or someone else may.
- A role you turn off stays on the records that carry it, but nobody can be given it again.

The **Who** search offers active human colleagues. An app using the API can also give a responsibility to an agent seat. This grants the agent no access to the record.

You can give a responsibility to an active colleague. The **Who** search finds a name with or without its marks, so "Thang" finds "Thắng". An invited colleague shows in the search once they set a password through the invitation link. Ask an admin to invite anyone who needs an account, or to check the account of someone the search does not find.

Margince comes with these responsibility roles: **Account manager**, **Sales engineer**, **Delivery lead**, **Project manager**, **Technical contact**, **Executive sponsor** and **Support team**. Admin and Ops can rename them and add more. **Settings → Responsibility roles** marks each one **Built-in** when it comes with Margince, or **Custom** when someone added it.

These are different from the six roles above. A role in **Settings → Roles and permissions** decides what a member may do. A responsibility role decides nothing.

In German, the owner is **Verantwortlich** and the responsibility roles are **Zuständigkeiten**.

## Seeing and sharing records

### Why can't I see a record?
When you cannot see a record in Margince, one of three things is true. The record is private to its owner, it is mail or a meeting without you, or the link names a missing record. A private or missing contact, company, lead, deal, project or offer shows one page. Its sentence names the kind: "This deal is not there, or it is not shared with you." A link leads back to the list, and the top bar says **Not found** when it has no name for the record.

Mail without you says "This message is not shared with you". A meeting without you shows "Content for participants only" in place of its subject. A contact, company or deal link can still show a short [public preview](sharing-record-links.md), which gives no access to the full record. **Share** on such a record says "This record does not exist, or it is not shared with you."

Ask the record's owner to share it with you (**Share** on the record). Or ask them to choose **All users in the company** behind the access chip under the record's name. An admin's role does not open a private record either: only a share does. A record you can read but not edit gives a different refusal: "You do not have permission for this action. Ask an administrator, or the user who shared this record, to extend your access."
Also called: record missing, access denied, 404, cannot open a contact.

### Why can't I create a contact a colleague already has?
A contact that capture made from a colleague's mail can be private to that colleague. When you create a contact with the same email address, Margince refuses it, so the CRM does not hold the contact twice. It says "A colleague already has this contact. Margince asked them to share it with you."

Your colleague then finds the request on **Home**, under **Waiting on you**: "Mira Voss asks you to share this contact. Approving gives write access, or read access when their seat or role cannot edit contacts." They choose **Decide**, then **Approve** to share the contact with you, or **Reject** to close the request. Another try does not ask again while a request is open or after your colleague rejected it. After they reject it, Margince says only "A colleague already has this contact."

The refusal does not name the contact or its owner.
Also called: contact already exists, email already taken, hidden contact.

### How do I share a record with a colleague?
1. Open the record and choose **Share** in its header.
2. Under **Grant access**, pick the colleague or team. A contact's or company's owner is not on the list, because the record is already theirs. They can edit it when their role allows changes. An owner with the **Read-only** role can only read it. A new team share starts at **Write** with **No expiry (until revoked)**. A share with a colleague starts at **Read** for 7 days.
3. Choose the **Access level**: **Read** or **Write**.
4. Choose an **Expiry**: **No expiry (until revoked)**, **Expires in 24 hours**, **Expires in 7 days** or **Expires in 30 days**.
5. If you like, add a **Reason**, then choose **Grant access**. Margince confirms who now has which access, for example "Mira Voss now has Read access to Acme renewal."
You cannot share more than you hold, and **Grant access** needs the right to change the record. A **Write** share is saved as **Read** if the colleague's role can neither change such records nor log activities. A team share keeps **Write**. To change a colleague's record, press **Ask … for edit access** below the line saying it is not yours.

On a company, choose **Share contacts** to share contacts who work there now with a person or team. Pick the access level and end date, then choose **Grant access** and confirm **Share these contacts?**. This replaces that recipient's existing shares on those contacts. Other recipients keep their access.

Margince reports how many contacts it shared and skipped. A contact you can read but cannot share is skipped. Hidden contacts are not counted. Contacts who left the company are left out. Being on the same team alone gives no new access.

### How do I stop sharing a record?
To take back a share in Margince, open the record and choose **Share**. Under **Shared with**, choose **Revoke** on your own share, or on any share of a record you may change, archived or not. The button and the question name the person or team and the record, for example: "Revoke Read access to Acme renewal for Mira Voss? It ends at the next request and cannot be undone." To lower write to read instead, share again with **Read**; Margince asks **Reduce access?** first.
Also called: unshare, remove access.

### How do I make a contact or company visible to everyone?
To make a private contact or company open to the whole company, open it. Press the access chip under its name, which reads **Only the owner**. Choose **All users in the company** and press **Save**. Nothing changes until you press **Save**, so you can move through the choices with the keys and nothing happens.

To hide it again, press the chip (it now reads **All users in the company**), choose **Only the owner** and press **Save**. Users and teams it was shared with keep access. **Manage access** in the same panel opens the full list of who can open the record and why. Only someone who may change the record sees the choice; anyone else, and anyone on an archived record, sees the reason instead.

A record with **no owner** cannot be set to its owner only, because no seat could then read it. On such a record **Only the owner** is greyed out, with the note "Assign an owner first". If you are not the owner, **Only the owner** warns "You lose access unless it is shared with you or your team". If no share reaches you, Margince then takes you back to the list.
Also called: publish a contact, make public, make private.

## Who can see this record

A contact and a company each show the answer under their own name, as one chip. It reads **All users in the company** or **Only the owner**, as the choice behind it does. Pressing it opens one sentence that says who can see the record, and **Manage access**. If you may change the record, the choice that changes it is there too. The sentence reads:

- **Only the owner**, read by its owner: "Only you and the users or teams it was shared with can see this contact."
- **Only the owner**, read by anyone else who can open it, naming the owner: "Private to Mira Voss. You can see this contact because it was shared with you or your team." A private record reaches nobody else, an admin included; a share is the only way in.
- **All users in the company**: "All users in the company can see this contact."

Both ways are ordinary edits on both record types. This helps most with a record that capture created. A company created from a message that nothing has judged yet is set to its owner only. This choice lets its owner make it public, so they do not wait for Margince to decide.

Making a company private again does not hide again what is filed on it: "This company is now private to its owner. Deals, contacts and mail filed against it keep their own visibility." Making a contact private keeps access for users and teams it was shared with.

The change is also refused if your permission to make it ended while you were deciding. It does not go through on a right you no longer hold.

This is not the same as a capture hold on a mail domain, which is a different setting that does something else.

## What you see when you are not allowed

Margince gives two different refusals.

*You may not do this to this kind of record* → a refusal that says so:

> You do not have permission for this action. Ask an administrator, or the user
> who shared this record, to extend your access.

*You may not see this record* → **not found**, so you cannot tell the record is there, and a link alone tells you nothing.

One more point: a record you can *read* but not *write* gives you the first refusal, not "not found". You can plainly read it, so there is nothing left to hide.

A member may follow a link to a settings page their role does not reach. They see **No access to this settings page**:

> This page exists, but your role cannot open it. Copy the address to ask someone who has access.

## Teams

A team in Margince is a named group of colleagues. To create or rename one you need the permission to manage teams. Only an Admin changes who is on a team, or archives or restores one. Anyone can see the teams.

**A team has no permissions of its own.** It does two things:

1. **You can share with it.** You can share a record with a whole team in one step.
2. It gives the meaning of team row scope: what "their team" means for a **Team lead**. That is the one role Margince comes with that reads it.

The Teams page says it: "Membership grants no access, except to a team lead, who can read and edit the team’s records without a share."

When a team is archived, being in it gives nothing any more. If the team has members, Margince asks first and says how many lose it. To restore a team, turn on **Show archived teams** on the Teams page and choose **Restore** on its row.

## Sharing one record

A share in Margince gives one colleague or one team access to a single record.

**Five record types can be shared:** contacts, companies, deals, leads and projects. Settings cannot.

**Two levels:**

- **Read**: "Can open and read this record, but not edit or send."
- **Write**: "Can open, edit, add to and share this record, and change its owner."
  Write includes read. A role that may only log activities can add to the record, and no more.

**Expiry:** none, 24 hours, 7 days, or 30 days.

Rules worth knowing:

- **A share cannot go past your own access.** You cannot give away something you
  do not have.
- Someone who holds a record through a read share **cannot pass it on**.
- Sharing never widens what a *role* may do, only which records it reaches.
  Share a deal with someone whose role cannot read deals at all and the share
  does nothing.
- A write share to someone on a read seat is refused: "A read-only seat cannot
  hold write access. Upgrade the seat first, or grant read access."
- Sharing the same record again **replaces** the whole share. Anything you leave out
  is cleared.
- Taking back a share counts from the next request of the user it was shared with. There is no undo.
- An agent you connected can share a record and take a share back, within your
  rights. It cannot ask a colleague to approve a share for it.

There are no other levels of shares and no sharing by rules. Anyone who may change a record through their role or a write share may share it. An open task does not let you share. A share is made by hand, with one exception: a contact merge makes a share for the owner of a merged-away contact. Every share and every end of a share goes into the audit log.

## What a merge keeps and who may merge

When two contacts merge, the owner of the merged-away contact keeps access to the contact that remains. Margince gives them a share on it:

- **Write** for a full seat whose role can change contacts or log activities, and **Read** for anyone else.
- A share they already held keeps its end date. It only goes from read to write.
- A colleague who has left gets nothing, and the owner of the remaining contact needs no share.

This holds for every contact merge: **Merge contact** on the record, a group of possible duplicates, or a merge an agent makes. Shares the merged-away contact had move to the remaining contact; of two shares, the higher access stays.

**Who may merge two records.** You may merge two records when you can edit both. For two contacts, companies or leads that Margince lists as a possible duplicate, edit access to one is enough. Then you may merge yours into the other, which stays with its owner. You cannot merge a colleague's record into yours; merge yours into theirs, or ask its owner. So each owner can settle the pair, and nobody loses a record because someone copied it.

A pair someone marked as different people is no longer a possible duplicate. Edit access to one of the two records is enough to press **Not duplicates**, or to undo it. That changes neither record. The pair closes for everyone, and the history names who pressed it.

**Who may merge a group.** You may merge a whole group of possible duplicate contacts when you can edit every contact you tick. A group often holds contacts that different colleagues own. An owner who may edit only their own contacts then merges one pair at a time. They tick their own contact and one possible duplicate of it, and keep the other contact and its owner.

**Shared merge reviews** changes that. An admin turns it on in **Settings → Roles and permissions**; it is off at the start. When it is on, an owner of one ticked contact with a full seat may merge the other ticked contacts too. That opens only those contacts, and only for that merge. It opens no mail, no files and no other record. The owners of the other contacts keep access through the share above.

Turning **Shared merge reviews** off again stops new merges of that kind. Merges already done stay, and so do the shares they made. How to merge a group: [Contacts, companies, leads, deals and projects](records.md#how-do-i-merge-duplicate-contacts).

## Inviting and removing colleagues: the rules

To invite and remove colleagues you need the permission to manage users. Only the Admin role holds it by default. An agent acting for someone who holds it can invite and remove colleagues too. It cannot give the Admin role, act on an Admin, or change its own user's seat or teams.

Inviting, deactivating and the **Members** settings list all answer to that permission. So a custom role that holds it manages colleagues without being called Admin.

**Your access must cover theirs.** To act on an **Admin's** account you need the Admin role yourself. If not, deactivating or bringing them back needs their admin permissions and row scope. A set-password link, removing two-step sign-in, a role change or an invite needs everything the account holds or will hold, fields and teams included. Only an Admin changes their own role. A member on an archived role gets no link and cannot be brought back until an Admin gives them a live role.

**Inviting.** You choose a role, and the colleague is created with no password. If your Margince sends email, they get a link. If not, the admin takes a link that works once from **Get set-password link** and gives it to them. An invite link lasts 7 days.

Before you send the invite, the **User access** panel shows what the new colleague will reach.

An invite is refused if you are out of seats. Trying again does not help until a seat is freed or the licence is raised.

**Changing a role replaces it.** "Holds {roles}. Choosing a role replaces all of them."

**Deactivating** signs them out everywhere and ends their agent passports in one step. You can bring them back later, and they must then sign in again. Bringing them back takes a seat again, so it can be refused if you are full; for a read seat it never is. Their records keep them as owner until someone gives the records to someone else.

You cannot deactivate the last active admin, or take the Admin role from them.

## Field masking

Everyone who can read a deal sees its value. Field masking can hide a single field of a record you may read in every other way, but nothing hides a field by default.

If a field is masked, it reads as empty and the record names which fields were held back. Sorting or filtering by a masked field is refused, so the list never shows results that are wrong without telling you.

## Where the audit trail fits

Seats, roles and row scope decide what a seat *can* do. The audit trail records what it *did*: every action, with the human, agent or connection behind it, and the rule that allowed it.

To read it you need the permission to read the audit log. Only the Admin role holds it by default, because it names everyone who acted and every record they opened. See [What is kept, what is destroyed](retention-exports-and-deletion.md#the-audit-trail).
