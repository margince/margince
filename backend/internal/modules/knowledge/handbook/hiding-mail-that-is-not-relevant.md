<!-- prose:plain -->
<!-- describes: backend/internal/modules/activities/mailhide.go backend/internal/modules/activities/mailhideinherit.go backend/internal/modules/activities/threadmergehidden.go backend/internal/modules/activities/handlers_mailhide.go backend/internal/platform/auth/inheritedscope.go frontend/src/features/mail/hidemailaction.tsx frontend/src/features/capture/hidden-mail.tsx frontend/src/features/capture/hide-rules.tsx frontend/src/features/mail/hidelatermailaction.tsx frontend/src/components/restoremailaction.tsx backend/internal/modules/capture/hiderule.go backend/internal/compose/dealseats/candidates.go backend/internal/compose/chatsync/sync.go -->
# Hiding mail that is not relevant

Some mail is not worth anyone's time: a newsletter, a notice, a thread that has nothing to do with your work. You can hide such a thread without deleting it. A hidden thread leaves timelines, lists, search and briefs. No AI step reads it: not the review, the tasks, the deal signals, the briefs or the digest. It adds nobody to a deal, and nothing new about it is posted to a linked chat channel.

You can undo hiding. Restoring a thread brings it back as it was.

## Hide one thread

Open the email and choose **Hide as not relevant**. The thread leaves the lists at once, and a message offers **Undo** for a few seconds. Only the owner of the mailbox the mail came through, or an admin who may change data tasks, can hide a thread. A later message on a hidden thread in the same mailbox is hidden too.

A new message can show that two threads are one conversation. If one of them is hidden, your mail in the other is hidden too. Mail that was in a thread when you or a colleague restored it stays visible.

Visible mail that a colleague filed, or whose sender a colleague marked as business, stops this. The new message then hides nothing, and later replies stay visible.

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

## Hide later mail from a sender or a domain

A standing rule hides mail that arrives later. It is yours and it reaches your own mailbox only. A message from the sender, or from any address of the domain, is hidden as a thread you hide by hand. A mailbox shared by a team has no owner and takes no rules.

Open Settings, then Connections, then Activity, and choose **Hide rules**. The list shows each rule you have.

- **Add rule** asks for the address of a sender or a domain, such as `example.com`. A domain rule covers every address of that domain. For a free mail provider such as `gmail.com`, that is everyone who writes from it. If you have the rule already, nothing changes.
- The button beside a rule removes it at once, and a message offers **Undo** for a few seconds. The rule then hides no new thread, but another of your rules may still do so. A reply in a thread that is already hidden stays hidden until you restore the thread.

You can also make a rule from an email. Open it and choose **Hide later mail from this sender**. The choice shows on mail someone sent to your own mailbox. The open thread stays as it is, and a message offers **Undo** if the rule is new. When the sender writes again in that thread, the rule hides the new message.

You can keep at most 200 rules. At that number, **Add rule** stays off until you remove one. You need the right to change mail to add or remove a rule. Without it you only see the list.

A rule leaves a thread alone when a colleague filed it under a record or marked its sender as business. A bulk hide has the same protection. A rule does not change mail stored before it; use the bulk hide for that. Removing a rule does not bring back the threads it hides: restore them one by one or in bulk. A message that is fetched again is not hidden a second time, so a thread you restored stays visible. Adding and removing a rule are kept in the audit trail, without the address.

The same actions exist for scripts:

- `POST /v1/capture/hide-rules` makes a rule from a `scope` of `sender` or `domain` and a `value`. Asking again for a rule you have answers the same rule.
- `GET /v1/capture/hide-rules` lists your rules, and `DELETE /v1/capture/hide-rules/{rule_id}` removes one.

## Not yet built

The bulk hide has no screen yet; it is an API call.
