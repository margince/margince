<!-- prose:plain -->
<!-- describes: frontend/src/features/brief/home.drawer.tsx frontend/src/features/brief/home.queue.ts frontend/src/features/brief/home.focus.tsx frontend/src/features/brief/home.dial.tsx frontend/src/features/brief/home.draft.tsx frontend/src/features/brief/home.pinned.ts -->
# The Worklist drawer

The Worklist drawer opens from Home. How the day is ranked is in [home-and-worklist.md](home-and-worklist.md).

`Open Worklist` opens the Worklist drawer on the day Home already holds. Opening the queue reuses that answer. Its queue is built from the `GET /home/deals` answer in `frontend/src/features/brief/home.queue.ts`.

- The queue lists the deals in `Act now`, `Suggested` and `Review` that count for today, and the other work due today. Entries with a deadline come first, earliest first. Entries without one follow in Home's order. A row shows no money.
- The reader's own deals in Waiting are not in the queue. The Waiting tab lists them after the sent mails still without a reply. A deal no tab lists opens in a separate preview with a link to the deal. For the deal owner the preview reads open tasks before offering to add one.
- The focus panel (`home.focus.tsx`) shows the chosen entry. It has the sentence, the source line, notes from colleagues and one action. The deal action is the same component the Home row uses (`homedealaction.tsx` in `frontend/src/components/`). A call and a mail have controls of their own, described below.
- The tabs are Focus, Today, Deals, Leads, Decisions, Waiting and, when the read counts system issues or did not answer in full, System (`home.drawer.tsx`). Deals, Leads and Decisions are cuts of the queue. The address dial is `queue_view`, and an address without it opens Today.
- Focus is a round of up to five rows (`daily.round.ts`): Home's recommended rows first, then the queue's order. Opening Focus begins the round, and this browser keeps it for the day. A row that leaves the queue is cleared and no other row takes its place. A finished round offers the next one.
- A row the reader settles in the panel gives way to the next one down (`home.drawerplace.ts`). A row that leaves the list any other way is never replaced on its own: the panel says "No longer on your list" and names the next row.
- The up and down keys move the chosen entry, except inside a text field. They act only while the drawer is the top dialog. Escape closes the drawer and focus returns to the button that opened it. On a phone the queue and the panel are two steps.
- An empty Today says "Nothing due now" and names the next commitment. It says "All clear for today" only when every source answered. Every other empty tab says what it lists, such as "No leads need you right now.", and offers Today while Today holds rows.
- The press on the button sets the mark `home:drawer-press`. The mark `home:drawer` follows after the first frame. The timing check confirms that the gap is under 100 ms and that no `/home/deals` or `/worklist` read runs.

The Home read has no team or owner views, so those still show the Worklist screen inside the drawer (`queue_scope`, `owner`, the redirect from `#/worklist/<owner>`). The System tab draws the read's own `system.issues` (`home.system.tsx`). Each issue names its kind, and **Fix** opens the screen that fixes it, on its record where it has one. A messaging account names its channel and the cause System health counts it under. Its **Fix** opens its row under Messaging accounts. A reader who cannot open that screen gets System health instead (`home.systemfix.ts`).

The reader's own drawer shows no `Optional reconnections`. They are in the full Worklist. The foot link "The full Worklist" sets `queue_scope=mine`, which opens the Worklist screen for the reader's own day. Their panel sits there. An address with a `filter` that the drawer has no tab for opens that same screen with the filter. One example is `filter=customer_waiting`.

Decisions is the Worklist's own category (`lib/worklistviews.ts`), so every decision source is in the tab.

Selecting a row shows its details and the actions the reader can take beside the queue. Meetings show the activity and its outcome choices. Decisions, replies and other items use the Worklist’s own context and controls. Snooze and Dismiss share the Home row’s write and Undo. Selecting a row never submits an answer.

A task can be the action of a deal. When the task is done, the deal leaves the queue and the counts until the next read.

The single "Done for you" read needs backend work. It is not part of this work.

## A call or a mail in the panel

A deal or lead whose action is a call shows a `tel:` link with the number beside it (`home.dial.tsx`). The press dials and records nothing. Without a number the panel shows the link to the record. A lead with no owner is taken first.

A deal whose action is a mail shows the mail itself (`home.draft.tsx`). It is the app's composer, drawn in the panel through its `pane` option. It keeps its recipients, copies, files, saved draft and refusals. Only the Send button sends. `Enter` starts a new line, and `Cmd+Enter` or `Ctrl+Enter` does nothing there.

- A row that cites an email answers that email. Any other row starts a conversation with the deal's contact.
- After Send the deal leaves the queue and the day's list gets a line marked "Sent", which has no Undo. Home is then read again. A deal with another open request stays in the queue.
- When no answer comes to a Send, the composer asks again with the same `Idempotency-Key`. The server answers with the first result, so no second mail leaves. Until then the words are locked and the row reads "Checking whether this was sent".

The panel stays on its buyer from the press on the number, or from the moment the draft shows (`home.pinned.ts`). It lets go when an outcome is recorded, the mail is sent, or the seller picks another row or closes the drawer. If the row is settled elsewhere in that time, the panel keeps the name and the request and says what the row reads now. The outcome is still recorded on that buyer. A call is kept in the browser tab for one hour, so a page that loads again after the phone app shows the same buyer.
