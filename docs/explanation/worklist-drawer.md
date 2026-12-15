<!-- prose:plain -->
<!-- describes: frontend/src/features/brief/home.drawer.tsx frontend/src/features/brief/home.queue.ts frontend/src/features/brief/home.focus.tsx frontend/src/features/brief/home.dial.tsx frontend/src/features/brief/home.draft.tsx frontend/src/features/brief/home.pinned.ts -->
# The Worklist drawer

The Worklist drawer opens from Home. How the day is ranked is in [home-and-worklist.md](home-and-worklist.md).

`Work through N` opens the Worklist drawer on the day Home already holds. Opening the queue reuses that answer. Its queue is built from the `GET /home/deals` answer in `frontend/src/features/brief/home.queue.ts`.

- The queue lists the deals in `Act now`, `Suggested` and `Review` that count for today, and the other work due today. Entries with a deadline come first, earliest first. Entries without one follow in Home's order. A row shows no money.
- Waiting and scheduled deals open from Home in a separate preview with a link to the deal. For the deal owner the preview reads open tasks before offering to add one.
- The focus panel (`home.focus.tsx`) shows the chosen entry. It has the sentence, the source line, notes from colleagues and one action. The deal action is the same component the Home story uses (`homedealaction.tsx` in `frontend/src/components/`). A call and a mail have controls of their own, described below. Under them the record's Focus card shows its facts, with a link to its page (`RecordFocusSlot` in `home.detail.tsx`). A task shows the card of its deal, contact or lead the same way, and any other item links to its record.
- The tabs are Today, Decisions and, when the read counts system issues, System. Decisions is a cut of the queue; with no decision it says "No decisions waiting for you." The address dial is `queue_view`.
- A Home verb that names a tool sets `queue_tool` (`brief`, `plan` or `write`) beside `queue_item`. The drawer reads both once and takes them off the address, so a reload does not open the tool again. `brief` opens the meeting brief, `plan` opens `Add task` on the deal, and `write` opens a lead's composer.
- The up and down keys move the chosen entry, except inside a text field. They act only while the drawer is the top dialog. Opening the drawer puts focus on its title. Escape closes the drawer and focus returns to the button that opened it. On a phone the queue and the panel are two steps.
- An empty queue says "Nothing due now" and names the next commitment. It says "All clear for today" only when every source answered.
- The press on the button sets the mark `home:drawer-press`. The mark `home:drawer` follows after the first frame. The timing check confirms that the gap is under 100 ms and that no `/home/deals` or `/worklist` read runs.

The Home read has no team or owner views, so those still show the Worklist screen inside the drawer (`queue_scope`, `owner`, the redirect from `#/worklist/<owner>`). The System tab draws the read's own `system.issues` (`home.system.tsx`). Issues that read alike are one row with their count (`groupIssues` in `lib/homedeals.ts`). Every count of system issues counts these rows (`systemIssueCount`), the tab's and the agent rail's alike.

Each row names its kind. Its verb names the screen that fixes it, such as **Check account** or **Open System health**. The verb opens that screen, on its record where it has one. A messaging account names its channel and the cause System health counts it under. Its **Check account** opens its row under Messaging accounts. A reader who cannot open that screen gets System health instead (`home.systemfix.ts`).

The reader's own drawer shows no `Optional reconnections`. They are in the full Worklist. The foot link "The full Worklist" sets `queue_scope=mine`, which opens the Worklist screen for the reader's own day. Their panel sits there. An address with a `filter` that the drawer has no tab for opens that same screen with the filter. One example is `filter=customer_waiting`.

Decisions is the Worklist's own category (`lib/worklistviews.ts`), so every decision source is in the tab.

Selecting a row shows its details and the actions the reader can take beside the queue. Meetings show the activity and its outcome choices. Decisions, replies and other items use the Worklist’s own context and controls. Snooze and Dismiss share the Home row’s write and Undo. Selecting a row never submits an answer.

A task can be the action of a deal. When the task is done, the deal leaves the queue and the counts until the next read.

The single "Done for you" read needs backend work. It is not part of this work.

## A call or a mail in the panel

A deal or lead whose action is a call shows a `tel:` link with the number beside it (`home.dial.tsx`). The press dials and records nothing. Without a number the panel shows the link to the record. A lead with no owner is taken first.

A deal whose action is a mail shows the mail itself (`home.draft.tsx`). It is the app's composer, drawn in the panel through its `pane` option. It opens empty, and a model writes a draft only when the seller asks for one. It keeps its recipients, copies, files, saved draft and refusals. Only the Send button sends. `Enter` starts a new line, and `Cmd+Enter` or `Ctrl+Enter` does nothing there.

- A row that cites an email answers that email. Any other row starts a conversation with the deal's contact.
- After Send the deal leaves the queue and the day's list gets a line marked "Sent", which has no Undo. Home is then read again. A deal with another open request stays in the queue.
- When no answer comes to a Send, the composer asks again with the same `Idempotency-Key`. The server answers with the first result, so no second mail leaves. Until then the words are locked and the row reads "Checking whether this was sent".

The panel stays on its buyer from the press on the number, or from the moment the draft shows (`home.pinned.ts`). It lets go when an outcome is recorded, the mail is sent, or the seller picks another row or closes the drawer. If the row is settled elsewhere in that time, the panel keeps the name and the request and says what the row reads now. The outcome is still recorded on that buyer. A call is kept in the browser tab for one hour, so a page that loads again after the phone app shows the same buyer.
