<!-- prose:plain -->
<!-- describes: frontend/src/components/messenger frontend/src/features/settings/messagingproviders.tsx frontend/src/features/settings/messengersignin.tsx backend/internal/modules/chatlinks/messenger.go backend/internal/modules/chatlinks/messengerdelivery.go backend/internal/modules/chatlinks/messengersend.go backend/internal/modules/chatlinks/mergedealrefs.go backend/internal/modules/chatlinks/mergecompanyrefs.go -->
# Messenger on a record

Open **Messenger** beside Email on a company, deal or project to read and reply in its
linked team channel. The channel name and member count show where the message will go.
Select the member count to review recipients. Open other conversations in the messaging app.

For setup and limits by app, read [What you can do with messaging apps](messaging-apps.md).

## Connect your account

Under **Settings**, **Connections**, **Messenger**, sign in to the messaging service your company chose.
This authorizes Messenger to send as you. A shared channel installation is separate and does not
replace your personal access. If no service is chosen yet, the tab says so, and an administrator
chooses one under **Settings**, **Integrations**, **Messaging accounts**.

Replies sent from Messenger use your account. The shared bot controls automatic CRM posts.
If your provider access is revoked, reconnect before reopening the conversation.

## Send a message

Write in the channel or open a thread and use **Reply in thread**. If the members change,
review them again before sending. If the record has no channel, someone who can edit the
record can link one. Use **Confirm channel** if Margince asks to confirm an older link.

## Check delivery

A confirmed provider receipt marks the message accepted. When the result is unknown, first check
the conversation and use the receipt check. The check reads the app's saved attempt record; it
does not search the provider for a lost receipt.

When companies or deals merge, saved delivery results follow the record you keep. If both records
already opened a group with the same colleagues, that record keeps its existing group. A send with
no confirmed result still needs your review.

A send without a result is not retried automatically. A separate confirmation can open the draft for
a new human attempt, which could duplicate a message that already arrived. Review the conversation again before sending.

## Keep a business outcome

Use **Log → Note** on the record to write down a decision or next step. Use
[Team chat channels](chat-channels.md) to choose which channel updates to save
and which CRM updates to send automatically.
