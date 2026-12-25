<!-- prose:plain -->
<!-- describes: backend/internal/compose/contact360 frontend/src/features/contacts/contactpage.tsx frontend/src/features/contacts/contactopening.tsx frontend/src/features/contacts/contactoverview.tsx frontend/src/features/contacts/contacttoday.tsx frontend/src/features/contacts/contactsourcereview.tsx frontend/src/components/sourcereviewdialog.tsx frontend/src/features/contacts/contactconsentpanel.tsx frontend/src/features/contacts/contactstanding.ts frontend/src/components/latestinbound.tsx backend/internal/modules/activities/latestinbound.go frontend/src/components/contactcase.entry.tsx frontend/src/design-system/recordview.tsx frontend/src/design-system/recordview.fold.ts frontend/src/design-system/timelineentry.tsx frontend/src/design-system/verbvolume.tsx -->
# The contact record page

The Overview tab puts recorded context and real work first. A new contact must not look like an old relationship that is now silent.

## While the record opens

A direct open shows the confirmed contact name and title as soon as the contact read returns.
The title keeps its provider provenance. Before that response, an open from a list can show
its cached name. The loading sentence stays until the 360 sections are ready; record actions
and section counts wait for those sections. A refused read does not supply an opening identity.
Archived records keep their separate read-only page.

The contact summary waits for a read slot before it reads the custom fields.
If the wait times out, the reader can retry without leaving the page.

The sections share one snapshot. Once the page checks who can open an activity,
it can reuse that answer for the same reader in that snapshot. The timeline checks the newest
rows first and looks further back if hidden rows or copies leave the page short. It keeps copies
from the same second together. A caller in a Read Committed transaction checks access in the
statement that returns the rows.

## Reading order

The newest thing the contact sent in the last 7 days that nobody has answered is "Just in". The server reads it (`GET /activities/latest-inbound`, `backend/internal/modules/activities/latestinbound.go`). Mail and messages come from the `waiting_reply` read. A website form counts until a later sent mail or message, a call or a held meeting answers it. An item a task stands for is left out.

`useJustInStep` (`frontend/src/components/latestinbound.tsx`) hands the item to the Focus card on every record type, as a step of kind `inbound`. The card puts it in the step slot unless an urgent step outranks it (`rankFocusSteps`): a late task, a moment or a deal's move. Then it waits under "+1 more". A step that already cites the item leaves it out.

On a deal, lead or project, `useLastExchange` gives the record's last exchange (`last_exchange` on the same read) as the card's evidence. The contact and company cards quote the newest thing said instead, and "What was said" and the "Last contact" signal show that exchange there. The exchange is never the step, because a past meeting is history and not a next step. A `whose_move` of `neither` adds nothing to the line, because a missing reply direction does not show that no work is left.

On a contact, the empty step slot says "No follow-up task recorded." only after the quiet rung. It needs the contact's tasks read, with none hidden from the reader (`answer` in `contacttoday.tsx`). A reader who may log activity also gets **Add follow-up**, which opens the task form.

**Create task** accepts a mail's request when the server says it can (`accepts_request`), so finishing the task settles it. Anything else becomes a task made from the item. "Noticed" hides it in this browser, and no older item takes its place. It writes no record, so a reader who may change nothing keeps it and **Read email**. On the other tabs it is one line under the badges. On a phone those tabs fold the head (`recordview.fold.ts`), and the line stands under the verbs until the reader opens the head.

After it, a moment that needs action, an open task or a promise still owed comes first. Otherwise the relationship brief comes first. When no brief exists, a plain line that states the recorded identity takes its place. Source and the date the record was created show beside the owner in the header. A failed brief has its own retry; a failure does not turn into an empty profile.

For a contact an agent created, the source names the tool and the colleague it worked for, each when the create audit row records it. `captured_by` names only the passport, so `created_by` reads them from that row.

The `thin_relationship` rule needs an activity timeline that loaded and is empty, and no recorded colleague connections. Its label is `No interactions recorded`. It supplies no made-up evidence that the relationship changed. The `thin_relationship` result shows as a short line that states what the record covers, not as a next step. They cover the records the reader can see, not everything anyone knows about the contact.

An empty block, whether for reading, for promises or for a conversation, does not show on the Overview tab. Real tasks still show when a moment is dismissed, and they open the shared task window. The link to the full work queue says that it opens the whole queue. What the system knows about past conversations shows once; the History tab holds the full story in time order. Apart from that one line, the sidebar does not show the newest activity a second time.

A relationship is marked inbound only, outbound only, or both ways. A pulse, colleague list or signal list that loaded but is empty does not show; a limit set by role is still stated. Missing times do not prove that a relationship runs only one way.

Editing identity, choosing the default address and resolving where the contact works stay with the parts that already do them.

While the contact is in an open duplicate case, the record header shows a **Possible duplicates** button with a count (`components/contactcase.entry.tsx`). The count is the number of other contacts of the case that the reader can see. A case too large to list in full shows the listed number with a plus, such as 25+. The button opens the same review the Worklist case row opens, so both places merge through one decision. It does not show when the contact is in no case, or when the case is merged or gone. A merge from this button says so in a message and opens the contact kept.

## Permission to write

The sidebar answers permission per purpose and reach per channel, through the existing consent guard. A reader who decides whether to write needs both answers, and they come from different records. An answer that is still loading, one that failed, and one that loaded but is unknown each look different. Each message still passes its own send check, which decides.

The guard sends each reason twice. `reason` is an English sentence for an agent. `reason_code` is what the panel says in the reader's language (`consentreason.ts`), with `reason_at` for a dated objection. A seeded purpose is named from the catalog too; an operator's own purpose keeps its label. A code the client does not know yet shows the server's sentence.

`Manage consent & proof history` opens the existing consent ledger. A recorded grant and send permission are different things: other recorded legal reasons can change what the guard says. Recording or taking back consent loads the ledger, the guard, the contact read and the message review again. When only the subject confirmed, it stays recorded as subject-only.

`Ask them to confirm their details` lives in that sidebar panel. It uses the existing endpoint and the recorded recipient. It does not show for a contact the caller cannot write, and it is off when there is no email address. A request in the queue is neither a delivery nor a grant. The existing states for an error, for no mail and for a request past its time limit stay visible.

On a small screen, `Details & permissions` opens the same sidebar content over the page. On desktop it is the normal sidebar panel, which keeps whether it was open. Who can see the record, the privacy of mail, and permission to send stay separate controls.

## Focus and the work queue

Focus chooses and orders entries the normal way, with no pin controls and no stored pins that change it. The separate full work queue keeps its pins as they work today. The backend chooses Focus before it applies personal pins to the queue. So old stored pins cannot pull a note that asks for no action into Focus, or change its order.

The Focus card stays about this contact. With no move, no task and nothing just in, it says whose turn it is. It reads that from `last_exchange` in `GET /activities/latest-inbound`, the contact's newest call, meeting or message. `activities.WhoseMove` decides it, the same function the company page's strip uses, so the two cannot disagree. When several rows share the newest stored time, both read the row `activities.LastWord` picks by the answer rule, not the newest id.

A move whose action opens the composer drafts the message on the press and carries the AI ✦. `momentDrafts` in `contactpage.drawers.tsx` decides both, so the card, the **Meetings** tab and the press cannot disagree. Only the card's first move can have the green fill, and only when it opens a form or a record. A move that drafts has the ✦ and no fill.

The Focus card shows open privacy notice work before relationship suggestions. It reads the same
contact-scoped queue as Home, with the same grants and row scope. **Review privacy duty** opens the
case itself in Settings → Privacy, so the Worklist page limit does not hide it. Closed cases and
notices already queued for delivery do not ask for another notice.

The waiting and gone-quiet cards rest on our last message (`last_outbound_activity_id`). Neither
shows once `last_contact_at` is later than that message: a meeting or call held since, or their
reply, ends the wait (`heardSince` in `momentawaiting.go`). Their
**Done** writes `handled` on it through `PUT /activities/{id}/disposition`, the reader state the
Worklist's Done writes. `activities.OwnMessageDoneState` says whether this reader has hidden the
message, and whether the writer would take a Done from them. The writer takes it when the reader
sent the message and it is still the newest one either way with a contact it went to.
`momentsSection` leaves out both cards when the message is hidden, and sets `moment.done` only where a press changes something
(`backend/internal/compose/contact360/momentowndone.go`).

The **Open tasks** card under the Focus card lists `next_steps` without what the card's step draws. `nextBarChoice` in `contacttoday.tsx` answers both,
so no task shows twice. With nothing left to list, the card is not drawn. A section the reader may not see still draws it, and says so.

The last-touch fields (`last_inbound_at`, `last_outbound_at`, `relationship_direction` and the rest)
come from `contact360.LastTouchFor` in `backend/internal/compose/contact360/lasttouch.go`. It counts
the messages whose content the caller may open: the activity content gate, contact reach, project
narrowing and the human-message rules. `last_touch_basis` says so on the wire. The page's moment,
its relationship changes and the contact rows on the Worklist read the same function. So they agree
with the History the caller can open. The company page's clocks ask the same two rules
(`relstrength.HeardFromSQL`, `relstrength.ExchangeSQL`), so a contact and its company never name two
different last messages.

The query also returns the id of each picked row
(`last_inbound_activity_id`, `last_outbound_activity_id`, `last_live_inbound_activity_id`). A
moment cites that id as evidence and does not match a time against the capped timeline page.

Relationship strength and the colleague network use a different basis. They count only rows the
whole workspace may see (`auth.AudienceWorkspaceOnly`), so every colleague reads the same number.

History names the side that wrote each message through `correspondenceSide` in
`frontend/src/lib/messagevoice.ts`, which follows the same rule as `activities.WroteItOurSide`. The timeline adapter
sets each entry's `side` from it, and the thread lead, the mark and the per-side counts read `side`
before transport direction.

The Reach figure counts colleagues with recorded messages in both directions during the last
90 days. Receiving the same message in several mailboxes does not show a reply.

An unknown source appears in the left column under **Source**, with no duty or legal deadline
claimed. Only readers with privacy access see it. A reader who may change privacy cases presses
**Review source**, and a drawer opens over the contact. Other readers see who confirms the source,
and no button.

The drawer says why the source is asked and what is on record. Then it asks "How did you receive
their contact details?". Each answer maps to one existing source kind. The answer for a meeting
settles the review with no notice duty, because they learned at the meeting who holds their details.
It also records the meeting, which allows personal follow-up mail inside the reply window.
**Another source** opens the six other kinds.

**Not sure** saves nothing, and the review stays open. Saving sends no mail. Only the meeting answer
changes whether the contact may be emailed.
