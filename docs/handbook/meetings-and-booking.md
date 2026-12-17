<!-- prose:plain -->
<!-- describes: frontend/src/features/booking backend/internal/modules/activities/scheduling_occupancy.go backend/internal/modules/activities/scheduling_invitation.go backend/internal/modules/activities/scheduling_reminder.go backend/internal/modules/activities/scheduling_proposal.go backend/internal/modules/activities/scheduling_public.go backend/internal/modules/activities/scheduling_preview.go backend/internal/compose/publicbookingpreview.go backend/internal/modules/activities/scheduling_alias.go backend/internal/modules/activities/scheduling_used.go backend/internal/modules/activities/scheduling_teamlinks.go backend/internal/modules/activities/scheduling_firstmeeting.go backend/internal/compose/bookingnotice/notice.go backend/internal/modules/activities/meetingmove.go backend/internal/modules/activities/meetingcancel.go backend/internal/modules/activities/meetingoutcomestart.go frontend/src/components/meetingoutcome.tsx frontend/src/components/recordmeetings.tsx -->
# Meetings and booking

Meetings and booking in Margince covers how a contact books time with you, and what happens to the invitation after that. You set your hours, calendars and booking link in **Settings → Meetings**; see [Your own settings](your-own-settings.md#meetings) for that set-up.

There are three ways to set up a meeting with a contact. You can offer two or three times, send an invitation for a time you agreed, or share a personal link. **My booking link**, in the account menu, is a fourth way that needs no contact. Until you create the link, that row reads **Set up my booking link**.

### How do I send a meeting invitation to a contact?
To send a calendar invitation in Margince, open the contact's **Meetings** tab, choose **Book a meeting**, and pick the time you agreed.
1. Under **How to arrange the meeting**, choose **Send an invite**.
2. Pick the **Agreed time** in the calendar.
3. Fill the **Meeting title**, and the **Location or meeting link** if there is no video call.
4. Choose **Send invite · {time}**.
The invitation goes out from your own calendar. You need a connected calendar that may send invitations.
Also called: send an invite, book a call, schedule a meeting, calendar invite.

### What do the invitation states mean?
A Margince meeting invitation shows one of three states on the meeting. **Creating your invitation…** means it has not reached your calendar yet. While it is on its way, a notice says what Margince is doing. **Calendar invitation created** means your calendar provider accepted it and told the guests. **Invitation needs attention** means the calendar did not accept it, even after Margince tried again.

Calendar invitation created does not mean the guest said yes. The guest's reply comes through your connected calendar, as with any other invitation.
Also called: pending, confirmed, invite failed, delivery status.

### How do I fix an invitation that needs attention?
To fix a Margince invitation that shows **Invitation needs attention**, open the meeting from its line on the timeline and choose **Retry invitation**.
1. Read the reason under **The calendar did not accept the invitation**.
2. If your calendar is read-only or its connection ran out, reconnect it in **Settings → Connections**.
3. Choose **Retry invitation**.
Retry sends the same invitation again, so the guest does not get a second one. The time stays held for you while Margince is not sure the invitation went out.
Also called: resend invite, invitation failed, calendar refused.

### What happens when my calendar refuses Margince?
When your calendar refuses Margince, for example because its connection ran out or it lost permission to add events, Margince stops trying. Every invitation still waiting on that calendar is paused, and each shows **Your calendar refused Margince**. You get one notification about it, not one per meeting.
1. Choose **Reconnect calendar** on any paused meeting, or go to **Settings → Connections**.
2. Reconnect the calendar with permission to add events.
The paused invitations then go out on their own. You do not need to retry each one.
Also called: calendar disconnected, invitations paused, reconnect calendar.

### How do I move a meeting to another time?
To move a Margince meeting, open it from its line on the timeline and choose **Reschedule**. Pick the new time and choose **Confirm new time**.
Your current time stays held until the calendar accepts the change. The meeting moves in Margince only once the calendar provider takes the new time. A meeting you move keeps the video call it already has.

A move to a new start clears **It happened** or **No-show**, so the meeting asks how it went again once the new time has passed.
Also called: reschedule, change the time, postpone a meeting.

### How do I record what came of a meeting?
For a meeting that took place, press **It happened** on its Worklist row, under
**How did it go?**. Write what was said under **Notes**. To add a follow-up task, tick
**Add a follow-up task** and fill its subject and due date. Then press **Save as held**. Leave the box
unticked to record the outcome and notes alone.

The Worklist, timeline and **Meetings** tab ask **How did it go?** with four answers:

- **It happened** opens the notes and next-step dialog and records a held meeting.
- **No-show** records the outcome straight away. Its confirmation offers **Send a new booking link** and **Remind me tomorrow**. Neither happens until you choose it.
- **Canceled** records the outcome straight away. You can then choose who called it off: **Them**, **Us** or **Other**. For a past meeting, this sends no cancellation to the guest or calendar, including when a Margince invitation still holds it.
- **Rescheduled** records that the meeting moved. A Margince booking opens its reschedule page. Other meetings open a message with your booking-page link so the guest can choose another time.

On the **Meetings** tab, the row of the meeting itself offers the next steps after **No-show** or **Canceled**. Its confirmation offers **Undo**, except on a meeting your calendar manages.

A future meeting keeps its existing **Cancel meeting** action through the invitation. A meeting with a date but no time waits until that day is over before asking for an outcome. An outcome question has no **Done** button; answer it or snooze it.

Held and no-show meetings make up the show rate. Canceled and rescheduled meetings have their own counts and do not change that rate. A rescheduled meeting does not count as contact with the customer.

A held meeting shows **Add notes** on the timeline, or **Edit notes** when it has some. On the **Meetings** tab its row shows **Add notes**, or **Notes** once it has some. To change the date or other fields of a held meeting, open its timeline menu and choose **Edit**. Fields held by a calendar invitation stay read-only.

Write the notes the next day if you need to, then press **Save**. Anyone who may change the meeting can do this.

The same notes controls work on calendar meetings. Before saving, the editor explains that the notes are visible to readers who may read the content of the meeting.

On the **Meetings** tab, open the meeting row's **More actions** menu and choose **Notes and transcripts**. It shows the outcome, internal notes and linked transcripts together. Paste a transcript, or drop a `.txt` file on the upload area or click it to choose one, then press **Save**. A file fills the transcript text, so you do not need to paste anything as well. The original file attaches to this meeting.

If its upload fails after the text was saved, the dialog keeps the draft and lets you retry the file without creating another transcript. Notes can be edited without changing a transcript. Read-only participants can read this material and see why they cannot edit it. Google Meet transcripts remain linked separately.

A meeting whose subject only arranges how you get somewhere, such as "Airport drop-off" or "Flug nach Hamburg", does not ask for an outcome. It still asks when it is on a deal, lead or project.

A colleague's meeting that you were in but cannot change shows as **No outcome yet for** the meeting. Its host records the outcome. You can snooze the question until then.
Also called: mark a meeting held, meeting outcome, no-show, meeting happened.

### Where do my Google Meet notes and transcripts go?
Margince links the notes and transcript that Google Meet adds to a calendar event to that meeting in Margince. Google adds them after the call, so they appear after the next calendar sync. A file someone attached to the event by hand is not linked. This works the same for a meeting a guest booked on your booking page. The history of the meeting shows **Meeting notes linked from the calendar**.
Also called: Gemini notes, meeting recording, Meet transcript, call notes.

### What does the top card say about a meeting?
On a contact or company, a meeting you are invited to in the next 3 days leads the top card, before any task or promise. The card offers **Open meeting brief**. A meeting dated with no time counts through the end of that day.

**Not now** puts that meeting off for you alone. You are in a meeting when you host it or are on its guest list. Owning the calendar it sits on does not count, and your agent counts as you.

A meeting only colleagues are invited to never asks you to prepare. When nothing else is yours, the card says who has it, as in "Dana has a meeting here today". With more than one, it counts them: "2 colleagues have a meeting here tomorrow". A colleague you may not see shows as "A colleague".

**Open the meetings** opens the record's **Meetings** tab. That line comes before the line about colleagues' open tasks.
Also called: prepare for a meeting, who has a meeting.

### How do I see every meeting with a company?
To see a company's meetings in Margince, open the company's **Meetings** tab. It lists every meeting filed under the company, its deals or the contacts who work there.
The next meeting leads, with who is in it and **Prepare brief**. **Upcoming** lists the meetings after it, and **Past** the ones already behind you, month by month, newest first. Once a record has three meetings, **Meeting rhythm** above the lists shows them on one line across the year.

Its summary reads, for example, "4 held in the past year · 1 no-show", and counts no-shows only, not meetings your team canceled. The key names **Booked**, **No-show** and **Canceled**. A group of booked meetings shows how many it holds, and a narrow screen opens on **Quarter**.

The other meetings keep their brief in the row's **More actions** menu: **Prepare brief** before it, **Read brief** once past. To book a meeting, open the contact on the **Contacts** tab and use their **Meetings** tab.
Also called: account meetings, company calendar.

### How do I cancel a meeting?
To cancel a Margince meeting, open it from its line on the timeline and choose **Cancel meeting**. Confirm "Cancel this meeting and notify the attendee?".
The time becomes free once your calendar accepts the cancellation, or confirms the event is already gone. A meeting you move or cancel in your own calendar is copied back to Margince within about 15 minutes.
Also called: call off a meeting, delete a meeting.

### How do I offer a contact a few times to choose from?
To offer times in Margince, open the contact's **Meetings** tab, choose **Book a meeting**, then choose **Propose times**.
1. Pick two or three **Times to offer** in the calendar. Two times you offer cannot share a minute.
2. Choose **Review email**, read the email, and send it.

The email fills **Reason for contact** from the booking. A current seat on an open deal gives **Active deal**. Starting from an email gives **Follow-up they requested**. You can change the choice. With no matching context, choose a reason before sending.

The contact gets a personal link with your times. It books one meeting, and runs out after 7 days or at the last time offered.
Also called: suggest times, propose a slot, send options.

The times you offer are not held in your calendar. When the guest picks one, Margince checks your calendar again before it books. The guest may also choose another free time from the same link. A guest who opens a used link again gets back the meeting they already booked, never a second one.

### How do I take back a personal link I sent?
To stop a personal link in Margince, open the contact's **Meetings** tab, open **More actions** on the link, and choose **Withdraw**. Confirm with **Withdraw invitation**.
The guest's link stops working at once. The tab lists only your own links that are not used, not run out and not withdrawn, newest first.
Also called: cancel a proposal, revoke a booking link, withdraw an invitation.

### How do I get a reminder email before a meeting?
To send your guest a reminder in Margince, open **Settings → Meetings**, then **Guest page**, and turn on **Reminder email**. It saves at once.
The reminder goes from your connected mailbox, an hour before each future meeting. It gives the time in your time zone and names that zone. The meeting page shows "Email reminder scheduled.", "Email reminder queued for delivery." or "The reminder could not be sent."
Also called: meeting reminder, remind the guest, notification before a call.

Queued means Margince asked your mailbox to send it, not that it reached the guest. Margince sends a reminder only within 15 minutes of its time, so one it missed shows as not sent. A canceled meeting gets no reminder. The reminder follows the same email rules as any mail you send: a contact who may not get email gets none.

If those rules stop a reminder, Margince does not send it later, because the meeting may change before then. You get a notification that says why. Most often the footer has no company address. An admin adds it under **Settings → Company profile**. You can send it from there once the details are filled in.

## What counts as busy

Your free times in Margince are your bookable hours minus everything your calendars show as busy. Busy means anything booked in the calendar for new meetings, and in your other calendars that block time. Internal meetings, private events, time you blocked to work alone, and all-day events marked busy all count. None of them becomes a record in Margince, and guests never see their titles, guests or text.

Open times start every 15 minutes in your time zone. Guests can choose the time zone they see times in. An invite you send or a meeting you move keeps the local time you picked. That holds even if the time zone's clock rules change later.

If Margince cannot read a calendar it needs, it shows no times at all, rather than times that may be wrong. A search with no times says why: past your booking horizon, or inside your notice.

Margince checks your hours, notice and live calendar again each time a guest books or a meeting moves. It checks your calendar once more right before it writes the event. Another calendar app can still book the same time in the second between that check and the write.

### How do I choose a short address for my booking link?
<!-- opens: settings/meetings -->
To give your booking link a short address in Margince, open Settings → **Meetings**, choose **Edit link** on the link, and fill **Short address**.
1. Type a name such as `alex`: 3 to 30 characters, made of small letters, numbers and `-`.
2. Choose **Save link**. It saves the short address with the rest of the link, and the link becomes `/book/alex`.
Your long address keeps working. Anyone who guesses a short address sees your booking page and your free times.
Also called: custom booking URL, personal booking address, friendly address.

A short address belongs to one booking page at a time. Margince refuses one that another link uses or has ever used. Some words are kept back, such as `preview`.

To remove your short address, empty the field and choose **Save link**. When you change or remove your short address, the old one stops working at once. Margince asks first. You can take your old address back at any time. Nobody else can ever take it, so guests who kept it never reach someone else's page. **Replace address** ends the short address too, and you can choose it again after.

### How do I offer times when several colleagues are free?
<!-- opens: settings/meetings -->
To offer only times when you and your colleagues are all free in Margince, open Settings → **Meetings** and make a team link under **Team links**.
1. Under **New team link with**, choose a colleague. Only colleagues with a connected calendar are offered. The new link gets its own address.
   Its name, such as "Meet Ada and Grace", is the meeting title guests see.
2. To name more colleagues, use **Add a colleague** on that link. You can name up to five on one link.
3. Each colleague gets a notice in the app and an email. Both say who named them on which team link, and open their own **Meetings** settings. There they see your link under **Colleagues' links that name you**, and choose **Confirm**. The email follows their setting for **Approvals waiting on you**.
4. Once all have confirmed, the team link shows **Takes bookings**. Choose **Copy link** on it to share it.
Also called: team booking link, group booking link, shared free time.

Your personal booking link stays as it is: it always offers only your own free times. You can keep several team links beside it, each with its own colleagues and address. A team link uses the calendar and the booking settings of your personal link. That includes how long a meeting takes and the notice it needs.

Each time must fall in the working hours of every colleague, read in that colleague's own time zone.

A booking lands as one meeting in your calendar, and every colleague is invited to it. Margince checks each colleague's calendar again when the guest books. A time a colleague filled since the guest opened the page is refused, and the guest picks another. A time booked through your team link also counts as taken on each colleague's own booking page. Nothing else about a colleague's own link changes. Guests never see a colleague's calendar names, event titles or other guests.

A team link takes bookings only while every colleague on it is ready. A ready colleague has confirmed, is still on the link and in the workspace, and has a calendar Margince can read. Each colleague's row shows where they stand.

Only you change your team link. A colleague on it can choose **Leave** at any time. Remove them from the list to take bookings again. **Delete link** stops the team link's address. Meetings already booked through it stay, and your personal link does not change.

### What tells me a guest booked, moved or canceled?
<!-- opens: settings/notifications -->
Margince sends you a notice each time a guest books, moves or cancels a meeting on your booking page. Each colleague on a team link gets one too. The notice names the guest and when the meeting starts on your own clock, and opens the guest's record. If you may open that record, the notice also comes as an email. To change that, use the row **Bookings on booking pages and team links** under Settings → **Notifications**.

If you may not open it, the notice leaves out the guest and the title of the meeting, and still says when it starts. It is not sent as an email by itself, but your once-a-day email may list it.

A guest's first meeting also gives the host a task, and only the host: "Prepare for your first meeting with" and the guest's name. It is due when the meeting starts. It shows in your Worklist within 14 days of it, and on the guest's record before then; see [Where are tasks due later?](your-day.md#where-are-tasks-due-later). That holds when Margince has no earlier meeting with the guest on record that still stands. A canceled meeting does not count.

The task opens the meeting brief on the guest's record, whether the guest is a contact or a lead. Once the meeting starts, the task leaves your Worklist. If the meeting moves, in Margince or in your calendar, an open task moves with it. If the meeting is canceled, the task closes.
Also called: booking notification, new booking alert, someone booked a meeting.

## What your guest sees

The Margince booking page shows your name from **Settings → Account**, and the name and logo of the company you work for. An Admin sets that company under **Legal entities**. Unless an Admin sets one, that is your company profile. A company with no logo shows its name only. When new meetings get a video call, it names the video app: Google Meet or Microsoft Teams. Guests never see which calendar provider you use, your calendar names, or other guests.

Your booking link has the form `https://<your Margince address>/book/<code>`. With a short address it is `/book/<your short address>`, and the long form still works. A short address works in capital or small letters. A link in the old form, with `/#/book/` in it, still opens the same page.

The page and the guest's own meeting page do not promote Margince. The browser tab names you: "Book a meeting with" and your name. The tab shows the company logo when there is one.

When you paste the link into chat or email, the preview card shows your name and the company name. It also shows the meeting title and how long the meeting takes. It shows the company logo when there is one. Without a logo the card is text only.

A paused page gives a card that names nobody. A replaced or unknown address gives no card. The card never shows guest details.

If your account is suspended or removed, your page and your short address stop working. Nobody else can take your short address, so it never leads to someone else's page.

A page is paused when **Accept bookings** is off. It is also paused when your calendar cannot take bookings: none is set, it is read-only, or it is disconnected. A team link is also paused until every colleague on it has confirmed and has a calendar Margince can read.

A guest who opens a paused page reads that you are not taking bookings through it right now. The page names you and shows nothing else: no free times, no meeting details. **My booking link** in the account menu shows **Paused** while it is. A personal link you sent stays open while your calendar can take its booking, even when **Accept bookings** is off.

Home shows you a card while your page is paused by its calendar, so you can fix it. It shows one more for each team link paused by a colleague on it. Home shows a card only for a page that is on and was used. Your personal page is used once somebody booked through it or you copied its link. A team link counts as used from the start. The card names the reason and opens your booking settings.

Turning off **Accept bookings** stops new bookings on your public page. Personal links you already sent keep working until they run out. **Replace address** stops the old public address once you confirm, but guests keep the private links that let them change their own meetings.

Every calendar invitation carries a private link that lets the guest move or cancel the meeting. Anyone who can read the full invitation, such as a colleague who manages your calendar, can use that link too. Think about who can read your calendar.

What a guest writes in **What would you like to discuss?** on your booking page stays in Margince. It shows on the meeting in the contact's **History** tab, and not on the meeting page. The calendar invitation leaves it out. The invitation holds your **Meeting title** and **Location or meeting link**, any video link, and the guest's private link.

A guest gives consent to the meeting separately from any marketing consent, and does not have to give marketing consent to book.

### Someone whose data was erased wants to come back
Send them the return page of a booking page. No other page in Margince links to it, so they need the address from you.
1. Copy the code from a booking link: the part after `/book/`. A short address works too.
2. Send them `https://<your Margince address>/#/book/<code>/return`.
3. They enter their name and the email address that was erased, and choose **Send me the link**.
4. The page always says "Check your inbox", whatever address they typed. It never tells anyone whether an address was erased.
5. If the address was erased, Margince mails it a link that works for one day. They open it and choose **Store my details again**. Only then is the address stored again.

One address gets at most one link a day. A second request on the same day gets the same answer and sends nothing. A link that was used already or has expired asks them to request a new one on the same return page.

Also called: undo an erasure, unblock an erased address, store a contact again.

## When the calendar adds no video call

Your booking link can use Google Meet or Microsoft Teams as its **Video call**. Then Margince asks your calendar for the link when the meeting is created. You pick it under **Edit link**. Google Meet needs bookings to land in a Google calendar, and Microsoft Teams in a Microsoft 365 calendar.

The link can take a few seconds to appear. Until then the meeting says "The link appears once the calendar accepts the invitation." If the calendar makes no link, the invitation still goes out. The meeting says "The calendar did not add a video link. Add one in your calendar."

The guest's consent box shows the installation's privacy page, or its data protection
contact when no page is set. The consent proof keeps the wording and the address the form
showed. A later change to the address does not change that proof. When neither address is
set, booking still works and the host's booking settings show a warning.
