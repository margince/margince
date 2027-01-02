<!-- prose:plain -->
<!-- describes: backend/internal/modules/deals/viability.go backend/internal/modules/assurance/rules.go backend/internal/compose/assurancebundle.go backend/internal/compose/viabilitytasks/viabilitytasks.go backend/internal/compose/dealcloselost.go backend/internal/compose/dealcloserule.go backend/internal/compose/margincereview.go frontend/src/features/deals/deal360/dealmarginceline.tsx backend/internal/compose/dealclosefacts.go backend/internal/compose/captureclassify.go backend/internal/modules/deals/closelost.go backend/internal/compose/dealverdictpass.go backend/internal/compose/dealverdict/guards.go backend/internal/modules/deals/verdictapply.go backend/internal/modules/deals/dealrevive.go backend/internal/compose/dealscoutrevive.go backend/internal/compose/margincecheck.go backend/internal/modules/deals/ownerless.go backend/internal/modules/deals/changemoves.go backend/internal/compose/dealstatus/ourreply.go frontend/src/features/deals/deal360/dealverdict.ts backend/internal/modules/activities/dealrelevance.go frontend/src/components/dealdecline.tsx backend/internal/modules/deals/closereoffer.go backend/internal/compose/jobs_dealbackfill.go backend/internal/modules/deals/proposalstage.go backend/internal/modules/assurance/duplicatemotion.go backend/internal/modules/assurance/undecided.go backend/internal/compose/dealundecided.go -->
# Deals the customer still supports

The nightly check asks one more thing of every open deal: has the customer said
anything lately? It counts the days since the customer last wrote to you, or
since your last meeting with them took place. Mail you sent, a field you changed
and a task do not count. A reply that turns the deal down does not count either.
Mail on a thread Margince holds as personal does not count either, and does
not keep the deal open. A meeting marked private in your calendar still counts.

Customer mail that only its participants can read counts by its date alone. A
colleague can see that the customer replied three days ago, but not who wrote or
what. Hidden mail does not count in this check, but it can still keep Margince
from closing the deal.

A meeting recorded as held on the deal counts even with
no contact on it. It does not count when it lists two or more colleagues and
nobody else. A guest who declined does not change that.
A meeting counts only as the next section says.

Margince asks nobody to review such a deal. It closes the deal itself, as
below, and you can undo that. A deal it will not close can come to you as
[a decision](#deals-that-need-your-decision).

## When a meeting counts for a deal

A calendar meeting can be on a deal and be about something else, such as an
industry event your buyer also goes to. So a meeting moves a deal only when at
least one of these is true:

- You, or an agent acting for you, logged it by hand. It counts for the deals it
  is on. Logged on no deal, it counts through a shared contact.
- A colleague, or an agent acting for one, filed it on the deal, and nobody has
  moved it off since.
- It is marked **About this deal**, by you or by the AI check.
- Somebody filed it under the project the deal delivers.

The guest list and a shared contact are not enough, and neither is a booking on
your booking page. Until one of these is true, the meeting keeps the deal and
contact links it has. It does not move the deal's last activity date, keep the deal
off stalled, count as the next step or meet a stage's criteria. The same holds
for the quiet reminder and for your week's scorecard.

A coming meeting nobody has judged yet does still stop Margince closing the deal
on its own. One marked **Not about this deal** does not. If it is about the deal,
choose **About this deal** on its row.

## When an activity is not about the deal

A mail or a meeting can be on a deal and still not be about it. Think of a
visit to a friend who works at the customer. On the deal's **History**, open
**More actions** on that row and choose **Not about this deal**.

The row stays on the deal and shows the mark **Not about this deal**. It no
longer counts for the deal's last activity date or for a quiet or stalled deal.
A coming meeting marked so does not hold the deal open, and it is not customer
progress. To make it count again, choose **Undo** in the message that follows,
or **About this deal** on the row.

Margince may not be sure that an older mail it filed by itself is about the
deal. It then marks the row **Maybe not about this deal**. That row does not
count either, until you choose **About this deal**. On its own, it never closes
a deal. Margince never changes a mark you set, and a new import keeps
it. You decide each row by itself, even for a meeting that repeats.

## When the close date or the next step does not hold

The check also asks whether the deal has a close date and a next step the
customer backs. A close date does not hold when it is missing or has passed,
when nobody confirmed it, or when the customer has gone quiet. A wait the customer
asked for counts as the next step. So does a meeting they accepted.

The forecast checks may still list a past close date, one nobody confirmed, or
a missing next step, so you can see why. Margince files no task for them. Fix the
date or plan the next step on the deal, and the next check clears them. An
open task Margince filed earlier for nothing but these is marked done once. When
Margince could not read the mailboxes on the deal, it cannot judge the
customer's side. The check then files its task as before.

## When two open deals look like one

The check also compares the open deals of one account. Two of them are named
**May be one buying motion** when they share a mail, a meeting or a contact on the
deal. They must also sit in one pipeline and close within 60 days of each other. A deal
with no close date is never named. Deals that share nothing are left alone, because a
large account runs several deals at once.

The check is filed on the deal created later. **Merge deal** keeps one of the two, and
**Keep the other deal instead** changes which. **These are separate** closes the check
for that pair, and Margince does not raise it again. A seat that may not open the other
deal sees the check without its name and without the merge.

## When the customer stops answering for 120 days

After 120 days with no word from the customer, Margince closes the open deal as
lost, with the reason **Stopped responding**. When the customer's last message
says no, Margince closes the deal at once, with the reason **Other**. Margince
reads only what the customer wrote in that message, not the older messages
quoted under it. A message with no words of its own, only a quote or a forward,
never counts as a no. An admin
can change the number of days with the setting `deals.silent_close_days`. It
must be 60 or more.

Margince closes a deal only when all of these hold:

- The deal has an owner who still works in the workspace.
- The owner's mailbox was read in the last two days.
- Every mailbox that brought in mail on the deal was read in the last two days,
  a colleague's included.
- The deal is not on legal hold.
- No wait the customer asked for, and no meeting they accepted, is still to come.
- No customer request on the deal is still open. A request stays open after
  you reply, until its reminder is marked done.

A message from the customer that only its participants can see also keeps the
deal open. Margince reads only its date.

A request nobody answered holds the close at any age, even if it went to two or
more colleagues. Once it is older than the waiting period of at most 30 days, a
reply ends the hold. A later message, call or meeting with the customer ends it
too. So does marking its reminder done or the thread as not sales, or marking
the message as not about this deal. A clear no still closes the deal.

When only its participants can read the request, Margince keeps the deal open
without saying that a request exists, and raises no decision about it.

Margince closes no quiet deal until it has checked, once, the mail of the
deal's stakeholders from the last 120 days (the value of `deals.silent_close_days`).
That mail may never have reached the deal, for example because the contact
joined the deal after it arrived. Margince files it by the rules in [Why was my
email not linked to a deal?](capture.md#why-was-my-email-not-linked-to-a-deal).

That mail may show that a close from the last 120 days was wrong. The
close then comes back under **Done for you** with **Undo**, even after its 7
days. A note on the deal says why. A refusal from the customer still closes the deal at once.

Margince closes the deal for its owner. A line under the deal's header says
that Margince closed it, why, and offers **Undo**. When the customer said no, the
line also links the message Margince read as the no, for each reader who may
open that message. The close also shows on the owner's **Home** under
**Done for you** for 7 days, and the deal's History note about the close carries
**Undo** too. All three press the same Undo.

**Undo** puts the deal back in the stage it was closed from. Changes made to the
deal since the close stay as they are. It stays possible until someone moves the
deal to another stage or edits a field the close changed. After that, the line
under the header offers **Reopen** instead.

After an Undo, add a note on why the deal is still open. A note, a logged call
or a meeting after the Undo starts the 120 days again. With none, Margince
closes the deal again at the next check.

To stop it for your own deals, turn off **Close silent deals as lost** among
the automatic changes. [Approvals](approvals.md) says where the switches are.

### Why did Margince close my deal as lost, and how do I undo it?
Margince closes an open deal as lost, with the reason **Stopped responding**, after 120 days with no word from the customer. To undo it, open the deal and choose **Undo** in the line under its header, or on the close note in **History**. It works until someone moves the deal or edits a field the close changed; after that the line offers **Reopen**. Home lists the close for 7 days with the same **Undo**. To stop it for your own deals, turn off **Close silent deals as lost** among the automatic changes.
Also called: deal closed automatically, auto-lost, reopen a deal Margince closed, why is my deal lost.

### What does "You replied" on a deal mean?
A customer's request on a deal stays open after you reply. A reply such as "Thanks, I will check" may not answer it. While your reply is the newest message on the request's thread, the deal says **You replied** with the date, not **Your move**. When a colleague replied, it says **Your team replied**. A reply that never reached them, or came back, does not count.

**Team reply owed** does not show then, and History no longer marks the request **Needs reply**. If Margince found that the request still asks for something, the deal quotes it. If you may change the request's reminder, the top card on the deal's **Overview** offers **Done**, which marks it done and closes the request. A new message from the customer on that thread makes it your move again. A deal that has gone quiet still says so first.
Also called: already answered, reply sent, close the reminder.

## Deals that need your decision

Some open deals keep counting in the forecast, and no rule will settle them. The
nightly check names such a deal **Deal needs a decision** and gives one reason.
When more than one fits, you see the first in this list:

- The customer asked for something and nobody answered, and they have been
  quiet for longer than the limit above.
- The customer said no, but later contact or work keeps the deal open.
- No customer has answered or had a meeting with you, and nothing has progressed
  for more than 60 days.
- The newest offer expired more than 60 days ago, with no customer progress
  since.
- The customer has said nothing for longer than the limit above, and the owner
  turned automatic closing off.

Your own notes and mail are not customer progress. A test run, other suppliers,
a missing price or a low win probability raise nothing on their own. Margince
also raises nothing while a wait, a planned meeting, an owed reply or a legal
hold stands. It raises nothing either when it could not read all the mail.

The check shows the reason, the owner and the review date. It shows the weighted
value only when a current or later quarter's forecast counts the deal.
**Keep the deal open** asks why and hides the check until the answer expires.
**Mark lost** closes the deal as usual.

The check has its own task, which follows the deal's owner. **Decide later** asks
for a date and takes that task off the list. A new task arrives after the date.

A deal that no customer ever answered also offers **Move back to** the first
stage of its pipeline. You can undo that move, and the history stays. Margince
asks nothing about a moved-back deal for 60 days, and never moves or closes it for
you. The check clears by itself when its reason ends, for example when the
customer writes again.

## When the customer names a date, a price or a decision

Each night Margince also reads the mail, meetings, calls, notes and offers on
every open deal. To set a date, amount or win probability, it needs an
email whose sender the mail service checked. It may set three things for the owner:

- **The close date**, when the customer writes the exact day, month and year
  they will decide or sign in their own email. A proposal deadline, meeting,
  project start does not tell you when the customer will sign.
  Margince looks for words like “We will sign on 29 January 2027.”
  A month alone or a later reply that says only “Thanks” leaves the date as it is.
- **The amount**, when the customer names a price in their current email.
  Margince sets the price the words state, to the cent. Our own words and quoted history do not count.
- **The win probability**, when the evidence clearly moves it. Margince may
  raise or lower it only with a quote from the customer's current email.
  It never raises it above the probability of the deal's stage.

Margince reads a deal again when something new arrived on it, its close
date passed, or its owner changed a switch. A deal whose price had no exchange
rate is read again once the rate is stored. It is also read again when the
evidence for a stage changes. So is a deal with a message from an own domain
that was just added or removed.

If a hold stops a change, Margince checks the deal again after the hold ends.
If an admin pauses updates, the check waits until updates resume.

Margince reads only what everyone in the workspace may read. A message only
its participants can see never reaches the reason or the evidence.

Margince leaves a value alone in these cases:

- It is not sure enough of what the words say.
- A colleague changed the field after the customer sent the message or after it arrived.
  A later email about a meeting leaves an earlier price quote at its original date.
- You set the win probability yourself.
- The new close date is today or earlier, more than 18 months away, or not in the
  words of the message.
- An accepted offer fixes the amount. Margince may still set the deal to the
  exact amount of that offer.
- The price is not in the words of the message, or the words state another
  price.
- The price is in another currency and no exchange rate is stored for it.
- The customer's words are about other work. If the customer has more than one
  open deal and the words do not say which one they mean, nothing changes.
- The same message already moved the win probability once. Only new words from
  the customer move it again.
- A newer message from the customer already changed the value.
- Something on the deal changed while Margince was reading it. The deal is
  read again the next night.

When a check changed nothing, the deal's **Changes by Margince** card says when
it ran and when the next one is due. The owner also sees why each value stayed
and what came of each source: mail, meetings, calls, notes and offers. A source
is read, private (only items not everyone may read, so they were left out), not
read on time (the mailbox), or empty. Anyone else sees only that the check ran,
and so does an agent acting for the owner.

### Why did Margince not close my deal, or not change it?
The card of an open deal says why Margince does not close it as lost, as things stand now. The owner sees the reason, with a date when there is one. It may be the switch, an unread mailbox, a wait, or too few days with no word from the customer.

A meeting that holds the deal open is named to anyone who may see it, and everyone else reads only that a meeting is planned. **Not about this deal** on that row stops the meeting holding the deal. If the newest check did not finish or did not run, the card says so and keeps the last finished one.
Also called: why is my deal still open, overdue deal not closed, check failed.

When Margince cannot tell which deal a message is about, the owner sees the
message on the card, if they may read it. Choose **About this deal** or **Not
about this deal**, and the next check reads the message that way. A message that
is also on another open deal stays open until you mark it **Not about this deal**
there. Margince never copies a value to another deal.

Margince does not read a deal with no owner, or one whose owner is not an
active member: they left, are invited, suspended or archived. Team leads see
these deals under **Changes by Margince on your team**, each linked, so someone
can give it an owner.

That panel's **Value moved** column is how much value each kind of change
moved, in the base currency. An amount change moves its difference. A close as
lost takes the deal's value out of the pipeline, and a new or reopened deal
puts it in. A new win probability or stage moves the amount times the change
in probability. A new close date moves nothing. An undone change counts
nothing.

Each move is valued from the deal as it was when Margince changed it, so a
later edit does not change it. Some changes cannot be priced: an amount you may
not see, or one with no exchange rate. The panel leaves them out and says so.

A price in another currency is converted into the deal's currency at the stored
rate, through the base currency. It is rounded to whole units. The receipt
shows the customer's words, the amount they named and the date of the rate.

A close date from the customer is no longer an estimate, so Margince marks it
as confirmed. Under **Done for you**, you can see the words that name the
date when you have access to them. **Earlier close date change** shows a
change that another edit has replaced. Open the deal for its current date.

Each change shows on the owner's **Home** under **Done for you**, with the
old and new value, the reason and **Undo**. It stays there for 7 days unless
the owner undoes it. The deal's timeline gets one note for the night's
changes, and the note carries **Undo** while it works.

**Undo** puts the old value back. It is refused when someone changed the field
since. After an Undo, Margince does not make that change on the deal again.
That lasts until a new message, offer or stage move arrives on the deal.

The switches are **Close dates**, **Deal amounts**, **Win probabilities**,
**Stage moves**, **New deals** and **Reopened deals** among the automatic changes. Margince checks the switch again
just before it writes.

## When the deal reached a later stage

Margince may move an open deal to a later stage. It never moves a deal back,
and never to won or lost. It moves a deal only across stages that have
one or more required criteria. [The pipeline](the-pipeline.md) says how to set them up. A message, meeting or note on the deal must show each of the
criteria of each stage the deal leaves. **Undo** moves the deal back, unless someone moved it since. An admin
can stop all stage moves in the installation settings.

A proposal that goes out does not move the deal this way. Margince asks the deal's
owner instead, and the owner's answer moves it. See
[When a proposal goes out](offers-and-products.md#when-a-proposal-goes-out).

## When the customer asks for an offer

Margince looks for a company with no open deal where a customer asked for an
offer or a proposal. If the company has an owner, Margince opens the
deal for that owner at the first stage. It sets an amount only when the
customer wrote a number and a currency. Home, the morning mail and the deal show
what it read, and when. A line under the header and the note on the timeline
carry **Undo**.

**Undo** archives the deal. Margince then does not open a deal on the same
evidence; a new request opens one again. If your team added notes or tasks to
the deal, Undo asks first. Archiving a deal by hand has the same effect: what
the customer wrote before the archive opens no new deal.

A company with no owner gets a suggestion instead, as does one whose owner
switched **New deals** off or left.

A company whose last closed deal was lost never gets a second deal beside it.
Margince reopens the lost deal instead, as below.

## When a lost deal's customer comes back

When a customer asks for an offer again after their deal was lost, Margince
reopens the lost deal for its owner. It takes the last closed deal of the
company, and only when that deal was lost. The deal goes back to the first open
stage of its pipeline, never to won. Margince counts only messages, meetings and
documents that reached it after the deal was lost.

Margince reopens a deal only when all of these hold:

- The company has no open deal.
- The deal has an owner who still works in the workspace, with **Reopened
  deals** switched on.
- The deal is not on legal hold.
- Nobody on your team closed the deal in the last 30 days. A close by Margince
  does not count.
- Everyone in the workspace may still read the evidence.

The reopen shows on the owner's **Home**, in the morning mail and on the deal,
with the reason and **Undo**. Only the owner reads the reason. The deal's
timeline gets a note about the reopen. A line under the header and the note
both carry **Undo** while it works.

**Undo** closes the deal as lost again, with the reason and the close date it
had. Undo is refused when someone moved the deal to another stage since. If
your team added notes or tasks to the deal since, Undo asks first. After
an Undo, Margince reopens the deal only for evidence that arrived after it.

With no owner, an owner who left, or the switch off, the suggestion stays for
your team to decide. Evidence that reached Margince before the deal was lost is
not used.
