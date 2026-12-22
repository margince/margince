<!-- prose:plain -->
<!-- describes: frontend/src/features/automations/approvalrow.tsx frontend/src/design-system/decisionhead.tsx frontend/src/features/automations/approvaldrawer.tsx frontend/src/features/automations/approvaleditor.tsx frontend/src/features/automations/approvaldetail.tsx frontend/src/features/automations/approval-preferences.tsx frontend/src/features/settings/autonomy-settings.tsx backend/internal/modules/approvals/decide.go backend/internal/modules/approvals/expiry.go backend/internal/modules/approvals/authority.go frontend/src/components/handoverrequest.tsx frontend/src/components/editaccessrequest.tsx frontend/src/features/records/handoveroffer.tsx backend/internal/compose/editaccess/editaccess.go backend/internal/compose/ownershiptransfer.go backend/internal/compose/ownershipoffer.go backend/internal/compose/approvalpreviewsight.go -->
# Approvals

An approval in Margince is a change an agent proposed but was not allowed to make on its own. The agent does not do it. It writes down what it means to do and puts it before a human, who accepts, edits or rejects it. The product calls the waiting items **Approvals**.

## Reading a commercial change

A deal-stage, owner or company-lifecycle proposal shows the record and the values before and after the change. Owners and stages have names. **Review authority** explains why you can answer it.
A deal win also names its effects on linked correspondence and eligible delivery projects. **Set when applied** means Margince records that value when the change takes effect.

Under its title, a card says why it exists: an agent's own stated reason, or for a drafted reply, when the last message came. Source evidence appears when it is available. A linked proposal remains a separate decision. If the record changed or the full change cannot be shown, you cannot approve it. Request a new proposal with current context, or reject the old one.

Every agent proposal shows what the agent's own run will do, read with the agent's access. If that run touches or names a record you cannot open, the card shows none of the plan. It says that "A colleague who can see them must decide it," and you cannot approve it. Fields your role hides stay hidden on the card. A proposal that Margince itself or a colleague made shows what it will do when you approve it, read with your access.

The approval email and an agent's approval read use the card's detail labels and value words.
They also carry its conflicts, files and import rows.
A preview whose plan is hidden carries none of these sections.

## Reading an import proposal

An import proposal shows each source row, its planned result, and the values to create or change.
Links name an existing record or the source row that will create it. Review skipped rows and new tags too.
Approval starts the queued import. It checks again the reviewed source and existing record versions before writing.

The queue requires a complete plan of at most 500 rows. Older test runs, larger files, or rows that update
the same record twice need a new plan. Open **Settings → Data import**, split larger files or resolve
rows that change the same record, and run another test. You can reject the queued proposal without starting the import.

## Reading a confirmation request

An automation can ask you to confirm a question. The card shows the question and the effect of your answer.
It also shows the reason if the request has one. A confirmation records your answer and finishes the waiting
automation run. It does not authorize a record change or send a message.

If an old request has no clear question, ask for a new request or reject it. An event name
or a list of fields does not tell you what you are confirming.

## Answering approvals

### How do I approve an action in Margince?
To approve a proposed change in Margince, open **Home** and show the **Worklist**. Find the approval row and choose **Decide**, then **Approve**. The open card on **Home** shows the proposal too, and its **View details** answers it.
1. Open **Home** and choose **Show Worklist** if it is hidden.
2. Open the **Decisions** tab to see only approvals.
3. On the row, choose **Decide**. The **Your decision** panel opens.
4. Read the proposal and its evidence, then choose **Approve** (**Approve email** for an email).

If it edited a record, the **Applied** message offers **Undo on record** to reverse it from the record's history; a sent email has no undo.
When an agent asked to run the change itself, approving only lets that agent run it. The message then reads "Approved. Waiting for the agent to run it." and offers no undo, because nothing has changed yet.
A new contact, company or deal can be taken back with **Undo** on its "Created" entry in the record's history, which archives it.
Also called: confirm, accept, sign off, OK an agent action.

### Where are my approvals?
Margince has no approvals inbox of its own. Approvals waiting on you appear in three places:
1. **Home → Worklist**: each approval is a row with **Decide**, under the **Decisions** tab.
2. The agent panel (**Open agent panel**), in its **Approvals** section.
3. On a company page, **Pending approvals**, with **Review {count} pending**; a deal page shows **Awaiting approval**.
When nothing is due today but decisions wait, **Today** says so and opens **Decisions**. When no decision waits, **Decisions** says "No decisions waiting for you."
Also called: approval queue, pending decisions, inbox, to review.

### How do I edit a proposal before approving it?
To change a proposal before it runs, open it with **Decide** and choose **Edit**. Change the values (for a draft email, the **Subject** and **Message**), then choose **Approve edited**. The edited version is what runs, not the original.
Also called: amend, modify, correct an agent draft.

### How do I reject a proposal?
To turn a proposal down, open it with **Decide** and choose **Reject**. The app asks for no reason. Nothing is applied and no record changes. Rejecting needs the same authority as approving it, and it is recorded the same way.

For 8 seconds you then see **Rejected** and **Undo**, and nothing is sent yet. **Undo** puts the proposal back. When the 8 seconds end, your answer is sent. Leaving the page, switching to another tab or app, or answering another proposal sends it at once. While the mouse is over **Undo**, or the keyboard is on it, the 8 seconds stop.

This wait is for one proposal. A proposal in a bundle opens with the rest of its bundle. There you answer each one, and nothing is sent until you choose **Send staged decisions**.
Also called: decline, deny, dismiss an agent action.

### What happens if an approval expires?
An approval in Margince expires after **72 hours** by default if nobody decides it; a single card can carry a shorter or longer window.
Nothing is applied. The card shows **Expired**, and the agent has to propose again against the current state of the record.
A pending card shows "expires in {countdown}". One kind never expires: a stopped scheduled message waits until somebody answers.
Also called: approval timed out, missed an approval, stale approval.

### What if an approved change did not run?
If Margince could not carry out a change you approved, a row on your own Worklist says the work did not run.
Press **Run again**, where the row offers it, to run the approved work again.
Press **Acknowledge** to take the row off your list. If the same change fails again later, it comes back.
Also called: approval failed, approved but nothing happened, retry an approval.

### Who approves agent actions?
An agent action in Margince is approved by the colleague the agent acts for, or by a colleague who could have made the same change. You only see approvals whose target you can see and whose effect you could carry out. No agent may approve a proposal staged for somebody else, or a send it proposed itself. An agent running on a schedule, with nobody watching, approves nothing, and every message it would send waits for you. An administrator has no override past their own permissions. In a chat with your AI assistant, it asks you there instead, unless the change cannot be undone.

Three kinds are the exception. Only the colleague who made a promise read from mail or a meeting may answer it. Only the colleague whose mailbox a new sender wrote to may answer **Add contact from mail**. Only a mailbox's owner or stand-in may answer a request to share its email. See [Ask a colleague to share an email](ask-a-colleague-to-share-an-email.md).
Also called: approver, who signs off, permission to approve.

### Who is told about an approval?
Margince tells one colleague about each approval: the one it is for. That is the colleague an agent acts for, or the colleague who asked for the change, or else the owner of the record it changes. Other colleagues who may decide it can still answer it from their approvals list, but get no notice and no email. When a deal changes owner, its waiting approvals move to the new owner. Margince proposes nothing about a record nobody owns.

A promise read from mail or a meeting and **Add contact from mail** are the exception. Only the colleague who made the promise, or whose mailbox the sender wrote to, is told, and only they may answer it. If they cannot be asked, nobody is.

The email names the record as its heading and says what is proposed. For a change to a record, it lists each field with its value now and after the change. The other details the card lists follow, up to eight lines in all. Each further change the card lists under **Also changes** follows, in the card's words. It also says why you are asked.

The email leaves out any value you may not see. If the change touches a record you cannot open, the email shows none of the plan. Like the card, it says a colleague who can see it must decide.

The email goes out about three minutes after the approval is staged. Approvals waiting for you from those few minutes arrive together in one email, one section each. An approval you already answered in Margince is left out. No email goes out for an approval your own connected AI tool raised while you work with it, because the conversation shows it to you. It still waits in your approvals list and your digest.
Also called: approval email, decision needed, who gets notified, approval notice.

### Who is asked about a promise read from mail or a meeting?
A promise one of your colleagues made goes only to that colleague, as their task or as a request they confirm. Nobody else can see, answer or be told about it. A colleague who was invited and has not signed in yet counts: the task or request waits for them, and a request waits 30 days. The card ranks as work a customer waits on only when the promise was made to a contact outside your company. It shows **Promised by** only when Margince knows who made it. A source line from a note written by AI starts with "AI summary:".

When Margince cannot give the promise to the colleague who made it, it asks nobody. That happens when nobody is named, the colleague has left, or the promise is in mail only another colleague may read. The promise then stays on the contact's record. **Create task** adds a task with this text for the colleague named on the card. **Reject** removes the card, and the same quote is not proposed again. The edit button changes the text or the owner first, and **Approval detail** shows who asked and why you can decide.

To keep such a promise yourself, press **I’ll take this** beside it on the contact's record. It becomes your task, and the record shows that you took it and when. Only one colleague can take a promise, and Margince names whoever was first. Opening or reading a promise never takes it. Mail private to another colleague is theirs alone to take. Margince refuses, and says why, a promise from mail that reaches more than one company or was added by hand to a thread.

The email for such a request names the deal or company and the mail or meeting it came from. It also names who made the promise, quotes their words, and says why you are asked.
Also called: commitment, promise task, promised by, who owns this promise, take over a promise.

### How do I ask a colleague for edit access to their record?
To change a contact, company, lead, deal or project a colleague owns, press **Ask … for edit access**, which names the owner. It is in the **View only** chip under the record's name.
The request waits on the owner's **Worklist** for 7 days. Only the owner can answer it, and their agent can decline it but not accept it.

If the owner approves, the record is shared with you for writing, and the owner stays its owner. A notice tells you when the owner approves or declines and when the request runs out. After a decline the same owner is not asked again; if the record changes owner, you can ask the new one. **Withdraw edit access request** in the same place takes it back.

You can ask only on a seat that can edit records, for a record you can see but not change. A record nobody owns and a closed lead offer no request. If the owner has left, ask an administrator.
Also called: request write access, ask to edit, edit rights on a colleague's lead.

### How do I ask a colleague to hand over a contact or company?
To ask a colleague for a contact or company they own, open the record and press the **View only** chip under its name. Then press **Ask … to hand it over**, which names the owner.
The request waits as an approval on the owner's **Worklist** for 7 days. Only the owner can answer it, and their agent can decline it but not accept it.

If the owner accepts, the record is yours. A company brings the owner's open deals on it. A contact brings the owner's open deals on which it is the only contact and that name no company. Either brings the owner's open tasks filed under it alone. Everything else stays with the owner, and the notice says how many deals and tasks stayed.

A notice tells you when the owner accepts or declines, when the request runs out, and when the record goes to someone else first. After a decline you can ask again. To take the request back, press **Withdraw request** in the same place.

You can ask only for a record you can see but not change, on a seat that can edit records. A record nobody owns is claimed instead. If the owner has left, ask an administrator to hand it over.
Also called: request ownership, take over an account, ask for a contact, ownership transfer.

### How do I hand my contact or company to a colleague?
To give a contact or company you own to a colleague, open the record and press the access chip under its name. Press **Hand over to…**, choose the colleague, add a note if you like, and press **Send offer**.
The offer waits as an approval on the colleague's **Worklist** for 7 days. Only that colleague can answer it, and their agent can decline it but not accept it.

You can offer it to any active colleague on a seat that can edit records, even one outside your own team. If they accept, the record moves to them, with the same open deals and tasks a request moves. To move it without asking, change the owner on the record instead, which needs edit rights on it.

A notice tells you when the colleague accepts or declines and when the offer runs out. Until then the panel says who it is offered to; press **Withdraw offer** to take it back. A record has one handover open at a time. While a colleague's request or your offer is open, a second one is refused with a line naming the open one.

Only the owner can offer a record. A manager who does not own it changes the owner on the record instead.
Also called: give away a record, hand over an account, offer a contact, reassign to a colleague.

### How do I stop Margince making automatic changes?
<!-- opens: settings/agents -->
To make Margince ask before changing close dates, company names or lifecycle stages, open **Settings → AI assistants**. Under **Your agent**, turn off the matching switch on the **Automatic changes** card. The switches apply to your work only. A kind you switch off comes back to your Worklist as an approval. An administrator can stop all automatic changes with **Automatic changes for everyone**; your own switches stay as you set them.
Also called: autopilot, auto-apply, stop the AI editing my records.

### How do I hide a kind of proposal from my own queue?
<!-- opens: settings/agents -->
Open **Settings → AI assistants**. Under **Your agent**, find the **Personal approval mutes** card.
Turn on a kind to hide it from your own queue. Other readers keep their proposals, and nobody has accepted or rejected anything.

Both hiding and showing a kind turn off your automatic changes for that kind. Showing it again does not restore an old automatic choice.
Sends, bookings, merges and proposals from agent passports stay visible.

Use **Review including muted** to read hidden proposals, including those that have expired. A group in the ordinary queue can have fewer entries because of your choice; check each proposal before deciding.

### Can I undo what the AI changed?
Yes. To undo a change the AI or an agent made in Margince, press **Undo** on its row under **Handled for you** in the Worklist. You can also press it on the entry in the record's history.
1. **Home** → **Show Worklist**: **Handled for you** lists the last 24 hours of actions taken for you, with **Undo** on deals.
2. For a company name, a lifecycle stage or anything older, choose **Undo** in the record's history.
   That is **History** → **Changes** on a contact, lead or deal, and **More actions** → **Full history** on a company.
Only a human can undo; an agent cannot.

Margince may open, reopen, move or close a deal, or change its close date, amount or probability. Those changes also show on the deal's **Overview** under **Changes by Margince**. They are listed newest first, with the reason and **Undo**. The card stays after the change leaves Home, and each change keeps its **Undo** there. Only the deal's owner reads the reason; a colleague sees what changed. **Undo** answers in words:
- After a close: "Undone. Add a note on why this deal is still alive, or Margince will close it again at the next check."
- After a reopen: "Closed as lost again, with its earlier reason. Margince reopens it only if newer buying evidence arrives."
- After any other change: "Undone. Margince will not change the amount again until something new happens on this deal."
- When a colleague changed a field since: "Undone, except the amount, which was changed since Margince set it."

Also called: revert the AI, roll back an agent edit, reverse an automatic change.

## What an approval card holds

An approval card in Margince holds four things:

1. **What is proposed**: the change itself, in full.
2. **The evidence it was formed on**: the records, the passage, the part of the text.
3. **How confident** the proposal is: high, medium or low.
4. **Who proposed it**: the agent, tagged **Agent**, with the action it was trying to
   take. Point at the tag to read "Automated by {agent}".

Nothing has happened yet. The card is a request, not a receipt. **Approval
detail** shows when it was **Asked** and **Decided**, and **Technical details**
shows the full proposal as it was sent.

## What can become an approval

Below is every kind of approval the product can raise. Which of these you see
depends on what your agents try, and on whether your installation has made
more actions wait. See
[Agents, passports and what they may do](agents-and-passports.md#what-actually-waits-for-a-human)
for which actions wait by default.

**Records**
- Update a record · Create a record · Archive a record · Merge two records
- Hand a record to an owner · Rename an account · Account stage
- Fold one tag into another · Create a contact from a card

**Selling**
- Move a deal forward · Move a deal to the next stage · Correct a close date · Move the deal to the proposal stage
- Promote a lead · Disqualify a lead · Reverse a lead promotion
- Move a project to its next phase

**Messages**
- Send an email · Send an email to an account · Send a message
- Review a drafted email · Release a stopped message
- Book a meeting

**Review refused email** and **Add a follow-up on a deal** show only on older approvals in your
history. Margince no longer raises them; it [adds the follow-up task itself](what-the-ai-does.md#what-happens-when-a-deal-has-no-next-step).

**Filing**
- Refile an activity · Refile a conversation · Refile several activities
- Add someone from your mail · Add a contact found on the site
- Commit an import

**Account research**
- Fill in a new account · Enrich from the web · Read the company site
- LinkedIn match · Add a next step from a transcript

**Other**
- Refresh exchange rates · Record an automation step
- Let an agent continue

## Automatic changes: what answers itself

Automatic changes are the exception to everything below: some proposals do not
wait.

Nine kinds of change can apply on their own, with no approval. They are
**Close dates**, **Close silent deals as lost**, **Deal amounts**, **Win
probabilities**, **Stage moves**, **New deals**, **Reopened deals**,
**Company names** and **Lifecycle stages**. They land
under **Handled for you** on the Worklist rather than as an approval.

This is set per seat, and it is **on by default**. The switches are at
**Settings → AI assistants**, under **Your agent**. The **Automatic changes**
card says: "Applies only to you. Enabled actions run without approval."

Each switch shows how you have answered that kind of proposal so far.
It reads: "So far: {clean} approved as proposed, {edited} approved after edits, {rejected}
rejected." Each kind keeps its own record, because approving many close date
changes says nothing about mail you send out.

Turning a switch off sends that kind back to your approvals, where the rest of
this page applies.

## Deciding: approve, edit or reject

An approval has three answers.

**Approve.** Margince applies the change and records it in the audit log. When
it changed a record, the message that appears offers **Undo on
record**, which opens that record's history to reverse it. A kind that sends
mail or names no record has nothing to put back, so it offers no undo. A new
contact, company or deal is taken back from its "Created" entry in the record's
history.

**Approve edited.** You change the proposal first (type the subject line again,
correct a value), and *the edited version is what runs*, in place of the
original.

**Reject.** Nothing is applied and no record changes. The app asks for no
reason. When an agent rejects with a reason, the reason is kept in the audit
log.

For 8 seconds after you choose **Reject**, you see **Rejected** and **Undo**,
and nothing is sent yet. When the 8 seconds end, your answer is sent. Leaving
the page, switching to another tab or app, or answering another proposal sends
it at once. While the mouse is over **Undo**, or the keyboard is on it, the 8
seconds stop.

This wait is for one proposal. A proposal in a bundle opens with the rest of
its bundle. There you answer each one, and nothing is sent until you choose
**Send staged decisions**.

Rejecting needs the same authority as approving, and it is recorded the same
way.

## Who can decide an approval

Two rules decide who may answer an approval.

**You decide only what you could do yourself.** Your approvals list shows what
*you* may decide. An item whose target you cannot see, or whose effect you
could not carry out, is not listed at all. Listing it would tell you the record
exists.

Opening such a card by its link answers "not found", the same as a record
outside your scope does.

**Agents and their own proposals.** On your
word, an agent may approve a proposal it staged for you only in a narrow case.
The change must be one that would have applied by itself if a human had not
edited the record first, and could be put back. It may not close a deal, relink, merge tags,
change what a field means, send anything, or do anything your installation
requires a human for. And it must happen in a conversation, never on a
schedule. The decision is recorded as yours, given through that agent.

Everything else it proposed is yours to release here, or through a passport you
made by hand for that purpose. It may always reject its own proposal.

A colleague's own action needs no approval: someone doing the thing is the
confirmation.

## When something changed first

The record may change while an approval waits. Ask for a current proposal before
approving it so the decision uses the current record. You can still reject the
old proposal.

If someone else answered first, you see "Already decided. Nothing left to do."
Nobody can decide it a second time; that try is refused.

## Expiry

**An approval expires after 72 hours** by default if nobody decides it.

Three days lets a proposal raised on Friday afternoon wait until Monday
afternoon.

An expired card shows as **Expired**. A pending card shows how long is left:
"expires in {countdown}".

Expiry exists because a plan from last week should not run against today's
records. The agent proposes again, against the record as it is now.

**One kind never expires: a stopped scheduled message.** The message is held
until somebody answers, no matter how long that takes. If the card expired, the
message would stay stopped with nothing asking about it.

A single card may carry a shorter or longer window than 72 hours where the
thing it is about needs one. A proposal about a deal closing this week goes
stale sooner than the same proposal about one closing next quarter.

## Bundles: several proposals from one act

A bundle is several proposals made by one action. Reading a company's website,
for example, can make facts about the company *and* contacts found on it. Those
arrive as a **bundle** and can be decided together.

A bundle only groups proposals; it needs no permission of its own. Each member
is still decided on its own terms: its own verdict, its own audit record, its
own effect. So:

- Deciding a bundle is not all or nothing. Margince reports each member on
  its own.
- A member may have expired, or someone may have answered it, or its change may
  fail to land. Then it is reported on its own, and the rest still go through.
- Members you could not decide one by one are neither shown nor decided. So a
  bundle may report only some of the members it holds.

## Worked example: a meeting transcript becomes a task

Turning a meeting transcript into tasks is the most common way an approval
reaches you without an agent taking part. Every step here is one you take
yourself.

1. Open the **contact** who was in the meeting, not the company. A meeting is
   with a contact, and a company page will ask you who was there first.
2. **Log activity**, and choose **Meeting**.
3. Give it a **Subject** you will know again later. Then tick **This text is a
   transcript** and paste the transcript into the body.
   The tick matters: it numbers the transcript lines, and the evidence below
   points at those numbers.
4. **Log**.
5. Open **History** and find the meeting. Margince queues a reading when you
   log a transcript. If no reading is running or done, click **Read
   transcript** to ask for one.
6. Wait for **Done**. It reports what it found, in your language:
   - A task it wrote names who has it, you or a colleague.
   - You decide the "{count} next steps awaiting review" yourself.
   - "Sent to {name} to confirm" waits in that colleague's Worklist, not yours.
   - A reading that found nothing says "Transcript read in full. No next steps found."
   - If the meeting is filed under a project, a task it wrote for you leaves out that project and says so: add the project yourself.
7. Go to **Home → Worklist** and open the **Decisions** tab.
   A full queue can hide a new proposal, so look for the subject you chose in step 3.
8. Choose **Decide** and open the evidence. It shows the transcript lines the
   proposal was read from, word for word.
   Read them before you answer. A proposal is a reading of what somebody said,
   and the lines are how you check it.
9. **Create task** to create the task, or **Reject**. An accepted proposal becomes an
   ordinary task on the contact and on their company.

It does not send anything or create tasks without your approval. Reading the
transcript proposes next steps; accepting a proposal is what creates its task.

## Where approvals show up

Staged items show up where the work is:

- **Home → Worklist**, under the **Decisions** tab. When no decision waits it
  says "No decisions waiting for you."
- The agent panel's **Approvals** section.
- A company page's **Pending approvals** card, and a deal page's **Awaiting
  approval** panel.
- Sharing a record that requires approval tells you so at the moment you do it:
  "This share takes effect only after approval. It is not applied yet."
