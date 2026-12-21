<!-- prose:plain -->
<!-- describes: backend/internal/modules/activities/mailhide.go backend/internal/modules/activities/handlers_mailhide.go backend/internal/platform/auth/inheritedscope.go -->
# Hiding mail that is not relevant

Some mail is not worth anyone's time: a newsletter, a notice, a thread that has nothing to do with your work. You can hide such a thread without deleting it. A hidden thread leaves timelines, lists, search and briefs. No AI step reads it: not the assessment, the tasks, the deal signals, the briefs or the digest.

Hiding is reversible. Restoring a thread brings it back as it was.

## Hide one thread

Only the owner of the mailbox the mail came through, or an operator who may change data tasks, can hide or restore a thread. Hide a thread by its key with `POST /v1/activities/threads/{thread_key}/hide`. You may give a short reason. A later message on a hidden thread in the same mailbox is hidden too.

Restore it with `POST /v1/activities/threads/{thread_key}/restore`. Who hid it, who restored it, when, and why are kept in the audit trail.

`GET /v1/capture/hidden-mail` lists hidden threads a page at a time. You see the threads you hid and the threads in your own mailbox. An operator with change access to data tasks sees all of them. A subject shows only on a thread you hid or own.

## Hide many threads

A bulk change has two steps, as the admin repairs do. This needs read and change access to data tasks and a seat that may write.

1. `POST /v1/admin/mail-hide/preview` names one page of threads for a hide or a restore. Choose the threads by id, by one sender address, or by one mail domain. It returns a digest.
2. `POST /v1/admin/mail-hide/activate` sends that digest back with the scope. If the mail changed since the preview, it answers 409 and changes nothing.

A page holds at most 50 threads. Every change is audited.

## What a sender or domain hide leaves alone

A thread a colleague filed under a record, or whose sender a colleague marked as business, is not hidden by a sender or domain scope. The preview marks it as protected and the change skips it. A hide that names the thread by id covers it, because you chose that thread yourself.

## Not yet built

A sender or domain hide covers the mail stored now, not mail that arrives later. There is no screen yet; the actions above are API calls.
