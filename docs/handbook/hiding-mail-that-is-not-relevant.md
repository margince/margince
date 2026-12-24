<!-- prose:plain -->
<!-- describes: backend/internal/modules/activities/mailhide.go backend/internal/modules/activities/handlers_mailhide.go backend/internal/platform/auth/inheritedscope.go frontend/src/features/mail/hidemailaction.tsx frontend/src/features/capture/hidden-mail.tsx frontend/src/features/records/restoremailaction.tsx -->
# Hiding mail that is not relevant

Some mail is not worth anyone's time: a newsletter, a notice, a thread that has nothing to do with your work. You can hide such a thread without deleting it. A hidden thread leaves timelines, lists, search and briefs. No AI step reads it: not the review, the tasks, the deal signals, the briefs or the digest.

You can undo hiding. Restoring a thread brings it back as it was.

## Hide one thread

Open the email and choose **Hide as not relevant**. The thread leaves the lists at once, and a message offers **Undo** for a few seconds. Only the owner of the mailbox the mail came through, or an admin who may change data tasks, can hide a thread. A later message on a hidden thread in the same mailbox is hidden too.

## Bring a thread back

Open Settings, then Connections, then Activity, and choose **Hidden mail**. Each hidden thread has a **Restore** button, shown when you may change mail. You can restore a thread you chose to hide and a thread in your own mailbox. An admin who may change data tasks can restore any thread. A subject shows only on a thread you chose to hide, or own. Who hides it, who restores it, when, and why are kept in the audit trail.

The same actions exist for scripts. `POST /v1/activities/threads/{thread_key}/hide` hides a thread and takes an optional reason. `POST /v1/activities/threads/{thread_key}/restore` brings it back. `GET /v1/capture/hidden-mail` lists hidden threads a page at a time.

## Hide many threads

A bulk change has two steps, a preview and then the change. This needs read and change access to data tasks and a seat that may write.

1. `POST /v1/admin/mail-hide/preview` names one page of threads for a hide or a restore. Choose the threads by id, by one sender address, or by one mail domain. It returns a digest.
2. `POST /v1/admin/mail-hide/activate` sends that digest back with the scope. If the chosen threads or their protection changed since the preview, it answers 409 and changes nothing. A new message in a thread already chosen does not change that.

A page holds at most 50 threads. Every change is audited.

## See hidden mail on a timeline

The filter row above a record's timeline has a **Show hidden mail** switch. Turn it on to list the hidden threads you may restore next to the rest. Hidden mail you may not restore stays out. The switch is off each time you open a record.

A hidden thread there shows a **Hidden** badge and a **Restore** button. The button shows when you may change mail. Restore the thread before you open it or reply to it. Where several hidden newsletters share one row, press **Open** to get the button on each one.

## What a sender or domain hide leaves alone

A thread a colleague filed under a record, or whose sender a colleague marked as business, is not hidden by a sender or domain scope. The preview marks it as protected and the change skips it. A hide that names the thread by id covers it, because you chose that thread yourself.

## Not yet built

A sender or domain hide covers the mail stored now, not mail that arrives later. The bulk hide has no screen yet; it is an API call.
