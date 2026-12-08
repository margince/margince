<!-- prose:plain -->
<!-- describes: backend/internal/shared/ports/connector/calendarinterval.go backend/internal/modules/activities/scheduling_policy.go backend/internal/modules/capture/gcal/scheduling_lookup.go backend/internal/modules/activities/workinghours.go backend/internal/modules/activities/scheduling_occupancy.go backend/internal/modules/activities/scheduling_invitation.go backend/internal/modules/activities/scheduling_roster.go backend/internal/modules/activities/scheduling_team.go backend/internal/modules/activities/scheduling_teamlinks.go backend/internal/modules/activities/scheduling_teamlinkmove.go backend/internal/compose/teamrequestnotice.go backend/internal/modules/activities/scheduling_guestnotice.go backend/internal/modules/activities/scheduling_firstmeeting.go backend/internal/compose/bookingnotice/notice.go backend/internal/modules/activities/scheduling_reconcile.go backend/internal/modules/activities/scheduling_teamtime.go backend/internal/modules/activities/scheduling_park.go backend/internal/modules/activities/handlers_proposal.go backend/internal/modules/activities/booking_invitee.go backend/internal/compose/schedulingattendees.go backend/internal/modules/activities/scheduling_secrets.go backend/internal/modules/activities/scheduling_erasure.go backend/internal/modules/activities/scheduling_reminder.go backend/internal/modules/activities/meetingoutcomestart.go backend/internal/modules/activities/meetingmove.go backend/internal/modules/capture/gcal/scheduling.go backend/internal/modules/capture/graphcal/scheduling.go backend/internal/modules/activities/activityintent.go -->
# Scheduling

What a meeting host sees is in the handbook page
[Meetings and booking](../handbook/meetings-and-booking.md). That covers hours, the booking link,
invite states and reminders. This page holds the reasons behind the engine. It says why hours
are personal, how delivery stays safe to run again, and why a failed write never reads as a booked
meeting.

## Hours belong to the host

The hours a host can be booked are a fact about one host, so each host sets their own. No setting for the whole
installation replaces them. Hours a host never set fall back to 09:00 to 17:00, Monday to Friday.
Hours are read in the host's own time zone, which is one setting per user under Settings → Account
and is not part of the hours. A host with no stored zone is read in the installation timezone. An agent acting for someone else may not set them, because when a
host can be booked is that host's call.

## A page with no calendar is paused, and says so

A booking page saved before the profile existed names no calendar, and nothing migrates it. One
rule, `Store.pagePaused`, decides whether a standing page is open: switched on, and `blocker` is
`none`. The guest profile, the free-time read, both booking reads and the link card ask it.

The guest profile of a paused page answers the host's name and `paused: true`, so the guest page
can say whose page is closed. Every other field is empty, zero or false, and shows nothing about
the calendar. The free-time read and the
booking call answer as for an unknown slug, before any body is read, because the slug is the
capability. Only a retry of a booking the page already took is answered, since that caller holds
its own key. A proposal is paused by its calendar only, not by the standing page's switch.

The host's own profile carries `blocker`. It is read from the connection row and the host's
authority, never from a provider call. `no_calendar` is a page that names none, `calendar_read_only`
a connection without the write grant, and `calendar_unavailable` a connection that is gone or
refused.

## A team link waits for every member

A host has one personal booking page and any number of team links, each a `booking_page` row of its
own with `team_link` set. The index `booking_page_one_personal_per_host` keeps one live personal page
per host. The personal page names no team, so it offers its host's free time alone. A
team link stores its name, its switch and up to five colleagues in `team_members`. Its calendar and
every other setting come from the host's personal page (`bookingPageProfile`). Each read of one page
names it by id, or names the personal page (`livePageSQL`).

Each member's answer is their own. The owner's save keeps it, and starts a new member as `pending`.
Only the member writes `confirmed` or `left`, and they answer one team link by its id.

The save that names a new member also gives them a notice of kind `meeting_team_request`, in the same
transaction, through `compose/teamrequestnotice.go`. The notice is keyed by team link and member, so
two links that name one colleague each ask. It sits in the approval class of notices, so it is mailed
as an approval is unless the member chose otherwise. A member kept on the list gets no second notice.
Answering, being taken off the list or a deleted link takes the notice back, and a notice taken
back is never mailed.

The mail reads its team link again, by the link's id, when it leaves. It names the current title,
and it is not sent if the member is no longer pending at that check. The send holds the link while
it is booked in, so an answer, or taking the member off, waits for it. An answer that commits after
the send is booked in cannot stop that mail. Naming a member again opens the same notice, with the
current title.

A team stored on a personal page moves onto a new team link with a new address, through the data task
`core/1795540594_teams_move_to_team_links`. Each member keeps their answer.

Confirming is a consent to share free time with a public page, so an agent cannot give it. Until every member has confirmed
and has a calendar Margince can read, the page's `blocker` is `team_not_ready` and the page is
paused. Home tells the owner through a booking card for that link, which names the link.

A booking reads its page again under the page lock before it commits. A team link switched off since
the guest opened it, or a team that changed since, refuses the booking as a paused page does.

A member's calendar is read through the calendars of their own booking settings. The page keeps
the same free time around their meetings as around the host's. A read-only grant is enough, because a member's
calendar is only read. A free time is free for the host and for every member. It must also fall in
each member's own working hours, read in their own zone.

A booking names the members in `meeting_invitation.team_user_ids`. That holds their time the way a
hosted meeting does. The local hold check (`localMeetingSlots`) counts it for each member, through
an arm of its own on that column's index. A booking, a move and a delivery each take the host lock
of the host and of every member, always in one sorted order. A booking through the page first takes
the page lock and reads each member's answer again under it. So two links cannot book one member
twice, and each member's own page stops offering the time.

Each member is invited on the one event, and the booking closes each member's own open tasks on the
booked record. A meeting records the link that booked it in `meeting_invitation.booking_page_id`. A move
checks every member again who is still confirmed on that link, and none once the link is deleted. A
meeting booked before the column existed checks the members confirmed on any of the host's live links. A member who left the link or
the workspace is left out.

A member whose calendar cannot be read refuses the move, as the host's own calendar would. The member's copy of
the meeting has an event id of its own, so the move knows it by its current time. When a member
leaves the workspace, every link that names them marks them `unavailable` and stays paused.

## Free times are read live, and a failed read shows no times

The invite engine reads the provider's busy time at the moment of the request. Google gets a
free/busy query plus only the event data it needs, and the event read decides where free/busy
cannot find a calendar. Microsoft gets `calendarView`, asked for in UTC.
Margince trusts the times that answer returns, all-day bounds included. It refuses an answer that
ignores the timezone request, rather than reading it in the host's zone. Busy time never becomes a
CRM activity, and the public `/availability` API never returns titles, guests or event text.

A missing calendar, a wrong answer, a failed page, or a page count past its limit makes Margince
refuse to answer with times. Times that may be taken would mislead a guest, so none are shown.

An event that starts and ends at the same time blocks no time, even when the host keeps time
free before and after meetings. An event that ends before it starts still makes Margince refuse
to answer with times.

Local holds, and moves still waiting on the provider, count as booked. The database rule that stops
two holds sharing time counts each one as open at its end. So one meeting can start where another
ends. A hold stored without a length blocks one hour until someone changes it.

Each request or move checks hours, notice, horizon, length and the live calendar again. A lock per
host puts local holds in a line. The delivery worker checks the provider once more right before it
writes. The provider calendar is not part of the database transaction. So another client can still
take the time between that check and the write: the gap is narrowed, not closed.

## A booked time keeps the clock it was picked in

A booking or a move can send the local time and IANA zone the host or guest picked the time in
(`start_intent`). That clock decides the start, and the meeting keeps the length the request gave
it. The meeting stores the clock beside `occurred_at`. `occurred_at` keeps the start worked out
with the zone rules of the day it was saved. The rule that stops two holds sharing time needs that
fixed moment. A read of a meeting that is still booked works the start out again with current
rules.

Both providers get the zone with the event times, so the event keeps the same local time there.
Google gets the IANA name. Microsoft gets the Windows zone that the Unicode CLDR data maps it to.
Graph's event create and update take every Windows zone but only some IANA names.

A zone CLDR maps to no Windows zone goes to Microsoft in UTC. So does a zone that a newer CLDR
release moved to a new Windows zone, because the old Windows zone states the old rules. A move the
provider reports, or a move that names only a UTC time, drops the clock. A whole-day meeting never
keeps one.

## A guest's change tells the host

A booking, move or cancel through the public page gives a notice of class `meeting_booking`. It
goes to the host and to each colleague on a team link. `tellOfGuestChange` writes it in the same
transaction as the meeting, so a change that fails tells nobody. The host's own changes come
from another source and tell nobody. The notice is keyed by meeting, change and version, so a
repeated request does not tell twice. The class is mailed as it lands by default, and the mail
worker sends it only while the reader can still open the guest's record.

A reader who may not open it when the notice is written gets one that says "A guest". It leaves
out the meeting's title, which often names the guest too. It opens no record and is not mailed on its own, but a daily digest may list it.

No meeting with the guest's contact or lead may start before this one and still stand. Then the
booking also files a task for the host, with source system `first_meeting_prep`. A meeting still being
canceled no longer stands. The task is due at the start. While open, it moves
with the meeting and closes when the meeting is canceled. That holds for a change by the guest, by
the host, or in the provider calendar, which `reconcileInvitation` reads.

## Delivery is a command, not a call

Creating an invite commits one activity, its delivery command, and the audit and outbox rows, all
together. The answer is `pending`. The worker creates the provider event and asks the provider to
tell the guests. The outbox event for the write wakes a delivery pass at once
(`cg:meeting-delivery-wake`); the `meeting_delivery` sweep every 15 seconds still sends any it missed. Only the provider's accept moves the state to `confirmed`. Confirmed proves the
provider accepted the invite, not that the guest read it or agreed.

Every write has to be safe to run again, because the worker cannot always tell whether the last
attempt landed:

- Google gets an event ID Margince works out the same way every time. Microsoft gets a transaction
  ID that never changes, and an added field on the event that Margince can search for.
- When an answer does not show whether a write worked, Margince looks the event up before it
  writes again.
- Delivery takes a lease with a version number and makes a limited number of attempts. After
  that, the meeting shows `needs attention` with the reason `delivery_failed`, and a retry works on
  the same invite.
- Each saved calendar ID points to the real calendar behind it. If the host connects a different
  account, an event Margince cannot find does not turn into a wrong cancel.

A move holds the new time while it keeps the old hold, and the activity moves when the provider
accepts. A cancel frees the time once the provider accepts it, or confirms the event does not
exist. Version checks refuse changes made from an old copy. A direct edit to the activity cannot
change a managed invite behind the host's back.

Provider capture matches the host's copy of the event to the existing activity, even before the
first copy is committed. A provider check every 15 minutes copies changed times and cancels back to
the same activity.

## A refused calendar parks the whole queue

A calendar that refuses Margince refuses every invite of that host, so trying each one five times
spends the attempts for nothing. `calendarAuthFailure` decides it, whichever provider call failed.
The first refusal parks the finishing invite. It also parks every queued invite of the same host and
calendar that no worker holds under lease. A held invite parks itself when its own attempt ends.
All of them share one `attention_episode`, and the host gets one notice for it, keyed on that id.

Parking and resuming write the domain row, the audit row and the outbox event together. Each
delivery pass first resumes a parked queue under the host's lock. The host must have granted the
calendar again since the disconnect, and the `blocker` the booking page reads must be `none`. The
latest disconnect of each host and calendar stays in `meeting_calendar_episode` after its invites
resume. So a refusal that was in flight during the resume parks nothing, and a later one is a new
disconnect. A trigger clears the reason each time the status moves on,
so no writer has to do it.

## Video links come with the create

A new meeting asks the host's calendar for a video link, unless the host turned the setting off. A
profile saved before the setting existed reads it as on. Google gets a call request keyed to the
invite's request ID, which never changes. So a create that runs again cannot ask for a second Meet.
Graph adds no link by itself. So for Outlook, Margince reads the calendar's default meeting
provider and sends it as `onlineMeetingProvider` with `isOnlineMeeting` set.

Only a create asks for a link. A move keeps the event's call and never writes an Outlook event's
body again, because Outlook keeps the join text there. A link Google is still making, or a read
that fails, leaves the delivered meeting without one; the meeting does not fail.

## One engine, and an invite only when asked

Browser and agent invite writes use the same activities store and the same provider code.
`invite_meeting` asks for approval first and needs send scope. The approval names the guest, the
time, subject, place and the full event text that goes outside. The delivery worker checks the
host's live rights again, and the send right of any passport the request came from.

`/bookings` uses the same engine. The guest is the first contact link, else the first lead link,
else a contact that one of its `attendee_emails` names. Every other address joins the same event.
A booking with no guest is refused with `invitee_required`. To record a meeting without a guest,
log it. Agents book with `invite_meeting` only.

Each further address is matched under the host's row scope. A contact comes first, then a live
colleague, then a lead. An address that matches none of them counts as typed by the host.

The provider save matches it again. It asks the consent gate only about addresses a contact or lead
holds. A colleague and an address no record holds get the invite without that check.

The approval preview and the staged summary mark an address as typed when no record the host can
read stands behind it. They mark it the same way when a hidden record holds it, so the marker tells
the host nothing about records they cannot see. Only a contact's or colleague's row keeps a name: a
lead's row is an address row that no lead scope guards.

`/availability` without `reliable=true` stays a read of CRM data only, and the agent answer
says so. No email or ICS file stands in when a provider write fails. So a failed write never turns
into a claim that the meeting is confirmed.

The activity carries `invitation_status` apart from `meeting_status`. So delivery state and the
held or no-show outcome never write over each other.

`held` and `no_show` say the meeting took place. So `meetingoutcomestart.go` refuses them while its start
is still ahead, on every write: log, replay, update and import. A move keeps the outcome only when the new
start has passed too, and otherwise sets the meeting back to `booked`. The invite engine, a move copied from
the provider (`meetingmove.go`) and the repair task in `meetingnoonrepair.go` all follow that rule. A move
sent through the invite also drops the outcome when it changes the start, because the outcome described
the old time.

Provider contracts: [Google: create an event](https://developers.google.com/workspace/calendar/api/v3/reference/events/insert),
[Google free/busy](https://developers.google.com/workspace/calendar/api/v3/reference/freebusy/query),
[Microsoft: the event type](https://learn.microsoft.com/en-us/graph/api/resources/event?view=graph-rest-1.0),
and [Microsoft: `calendarView`](https://learn.microsoft.com/en-us/graph/api/calendar-list-calendarview?view=graph-rest-1.0).
Provider account tests should include all-day events in a calendar that is not on UTC, and both
clock changes in the year.

## Links hold no secret in the clear

The host name comes from the host's current Account on every read, public pages and proposals
included. No stored name set to replace it, and no `host_name` in a request, is used. Company name
and logo come from the current anchor company. So replacing its mark changes every public page
without each host saving again. The public logo route serves only the PNG made from that company's
logo.

Manage and proposal tokens are random keys stored only as hashes. A manage or proposal URL is also
kept in the vault, because the delivery worker must put it in the invite. Public answers leave out
calendar IDs, provider event URLs, guest addresses and internal record links. Access logs leave out
the key part of the path, and public answers turn off caching and the `Referer` header.

The server links each personal proposal to the recipient's address and contact. A used proposal
stays a key the recipient holds until it would have run out. Opening it again returns the existing
meeting's manage link, for the case where the first answer never reached the guest. It never books
a second meeting.

Public clients may send a random `UUIDv4` `Idempotency-Key` for each booking, and send it again on
each retry. For 24 hours a retry returns the same invite and the same manage key. Margince stores
only the key hash and a hash of the request, so a changed form cannot use the key again. Host HTTP
replay records leave out proposal URLs and manage tokens.

## Erasure cancels what it cannot see

Erasure deletes proposals and their vault data. A small cancel record keeps the provider request and
event IDs. So a delivery that runs at the same time as the erasure can still be cancelled, and later
provider copies are not captured again. That record holds no guest, subject, event text or manage
key. An export for a data subject's access request includes the meeting data, without tokens or
delivery IDs.

## The reminder commits with its mark

The worker reads the provider event again before it builds a reminder, so provider moves and
cancels reach the meeting first. The reminder goes through the existing email engine. That engine
checks the rights of the sender, whether the sender can see the recipient, and whether the recipient may
get email. Delivery and its lasting mark commit together, so two workers cannot queue it twice. A
later meeting change cannot pull back mail already queued.
