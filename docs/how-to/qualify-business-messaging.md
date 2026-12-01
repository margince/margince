# Qualify business messaging

Qualify each provider with an authorized business test account and synthetic customers. A webhook handshake and a saved connection establish less than a conversation appearing on the right customer.

## Record the test boundary

Record the build, account type, native clients, selected chats, granted permissions, reader team and test start. Record whether provider approval and authorization are complete. Keep credentials and real customer messages out of the record.

## Prove ordinary correspondence

1. Create a contact with the synthetic customer's phone before its first WhatsApp message. Give the WhatsApp profile a different name.
2. Send customer text. Check the existing contact's History, phone and WhatsApp link. Check that no second customer was made.
3. Repeat with two contacts sharing one phone. Capture must create a separate contact and an identity review rather than choose either owner.
4. Reply from the native app. Check one outbound entry in the same conversation. Repeat from each advertised linked client.
5. Repeat with a new customer. For Telegram and Zalo, check stable account matching without a phone or email.
6. Exercise another connected number or OA. Keep conversations separate. Account-scoped user IDs must not bind another account's customer.
7. Redeliver an event on the test boundary. Confirm one message remains. Retry a retained failure after correcting its cause.

## Prove shared reply work

For each account, send a message from an unknown customer. Check the contact ID and scope in **Details** and the timestamp in **Last activity**. Repeat with a same-name contact and review the pair. Run one accepted merge and one rejection. Check where a later message files, and confirm that neither review creates a second open task for the conversation.

Open **Home** and **Worklist** as two members of the account's reader team and as a colleague outside it. Take the task while both teammates have it open. Check that one claim succeeds and that the other reader sees the assignee. Send a second customer message and a delayed native reply to an older message. Check the task still shows the latest preview. Reply in the provider app, then check that a subsequent inbound message opens fresh work. Try explicit completion from a teammate as well.

Repeat after a reader-team transfer, disconnect and contact erasure. Check earlier messages in History under the relevant access rules. Recorded conversations do not create a backlog of reply tasks when the feature is introduced.

## Prove supported content

Send a captioned image, document and voice message in both directions where supported. Check the text and files for WhatsApp and Zalo. Check Telegram placeholders. An unavailable or oversized file must leave readable text and a missing-file notice.

Edit a supported message and check its new text. Exercise deletion notifications and the stated retention behavior. An unsupported content type is not a passing test merely because its webhook returned success.

## Prove colleague filing

Confirm the colleague's account through the profile code flow. Forward a customer message and answer the author question. Check customer filing without a colleague contact. Exercise a hidden author, multiple waiting batches, an unusable card and a quoted answer.

On Zalo, submit unmarked customer material from the verified colleague. Check that it stays held and triggers the question. Inspect a real contact card. If it has no usable customer ID, automatic author resolution is unavailable for that card.

Send a native-app reply to a verified colleague. It must not create a customer contact. Repeat after removing confirmation and record the changed routing. An unconfirmed sender is treated as external.

## Prove visibility and lifecycle

Read each message and file inside and outside the reader team. Move the account to another team and check both readers again. Exercise Held and Shared separately. Posture changes affect future messages; team handover follows the account's held history.

For Telegram, exclude a chat, withdraw the link, link it again and switch bots. Check that approval is required again and excluded or unapproved messages stay out. Check the bot's reply permission for colleague questions.

## Prove recovery

Stop only the test worker. Send messages, restart it and check one copy of each. Separately interrupt the test webhook, restore it within the provider's retry period and check delivery. Record gaps that cannot be replayed.

Replace WhatsApp credentials in place. Check that the verification token stays and new messages arrive. Exercise live Zalo token renewal and a refused refresh. Replace credentials, retry retained failures and check customer History again.

Keep qualification incomplete until every advertised provider and client passes. Fixtures establish behavior under their payloads. They do not establish provider consent, real payload shape or native-client coverage.
