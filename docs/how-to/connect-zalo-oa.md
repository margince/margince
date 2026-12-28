# Connect a Zalo Official Account

An admin connects one Zalo Official Account (OA), and Zalo then posts the account's chat events to this
installation. The account's messages file as conversation entries through a team seat, as a shared mailbox's mail
does. The REST surface is the contract (`backend/api/crm.yaml`, `/channel-connections/zalo-oa*` and
`/channel-events/zalo-oa`).

## What you need

- A Zalo app that the OA has authorized, and its app id and app secret key.
- The OA id and the OA secret key that signs webhook events.
- An access token and a refresh token for the OA, from the OAuth grant.
- A team that reads the OA's messages.
- A credential store on this installation, because every secret is sealed in it.
- `--api-base-url` or `--public-base-url` set, so Zalo can reach `<api_base_url>/v1/channel-events/zalo-oa`. Here
  `<api_base_url>` is `--api-base-url`, or `--public-base-url` when that is unset.
- A worker running. The API stores each message and queues its job; the worker files it and renews the tokens.

## Create the app

Create the app in the [developer console](https://developers.zalo.me/) and link the OA to it. Zalo's
[setup guide](https://developers.zalo.me/docs/official-account/bat-dau/khoi-tao-ung-dung) covers each screen. Check
the app's message-event grants and the OA's current API plan, quota and account requirements there. The app's page
shows the app id and the app secret key.

Under **Official Account API**, turn on the permission groups that cover each call Margince makes. Zalo must approve
each group before its calls answer, so wait for the approval before the connect:

| Call | What Margince does with it |
|---|---|
| `GET /v2.0/oa/getoa` | Checks that the tokens open this OA, at the connect and at a credential replacement. |
| `GET /v3.0/oa/user/detail` | Reads a new customer's name. It is in **Quản lý người dùng** (user management), with the call "Lấy thông tin cơ bản của người dùng". |
| `POST /v3.0/oa/message/cs` | Sends a reader's reply to a customer, and the question, notes and short answers to members. |

Without user management, Zalo refuses the profile read, and a new customer's contact is named `zalo_oa:<user id>`.
The message is still filed. A customer Margince already knows keeps the name their first message gave them, because
later messages do not read the profile again. So turn the group on, then rename each such contact by hand.

## Verify the domain and set the webhook

Zalo fixes the order. It refuses a webhook URL until the app has verified the domain, and it shows the OA secret key
only once the webhook URL is saved. So the webhook comes before the connect:

1. In the app's **Domain verification**, add the host of `<api_base_url>` and choose the HTML file. Zalo names the
   file `zalo_verifier<code>.html`. Paste that name, or the meta tag Zalo shows, into **Enter Zalo’s file** on the
   setup's domain step and choose **Save file**. Then choose **Verify** in Zalo. The DNS TXT record also works, and
   Margince takes no part in it.
2. On the app's **Webhook** page, save `<api_base_url>/v1/channel-events/zalo-oa`. Search the event list for
   `user_send` and then for `oa_send`, and turn on every event each search finds. Zalo sends one event per kind of
   message, so with `oa_send_image` or `oa_send_file` off, a photo or file sent from OA Admin never reaches
   Margince.
3. Copy the OA secret key that the page now shows.

The api answers `GET /zalo_verifier<code>.html` at the root of its host for the one code saved in
`capture.zalo_domain_verifier`, with the page that holds Zalo's meta tag. The file is checked in front of the api's
routes. Any other code, method or path goes on to them, as does a caller past 60 requests a minute from one address,
so an unknown file gets the api's usual `404`. A failed read of the saved code answers `503`. The front server must
send that path to the api even when `<api_base_url>` has a path of its own; the
[deploy guide](deploy-margince.md) has the route.

`PUT /v1/channel-connections/zalo-oa/domain-verification` saves the code and needs a human with
`channel_connection.update`. `GET` on the same path returns the file name and its address and needs
`channel_connection.read`. The installation holds one code, so a second Zalo app's file replaces the first. Setting
`MARGINCE_CAPTURE_ZALO_DOMAIN_VERIFIER` locks the value. A save of that same code then answers `200` and changes
nothing, and a save of any other code, or of text with no code, answers `409`. A locked value also answers `409` to a
JSON object without `value`. An empty request body answers `422` before the lock is read. While nothing locks the
value, an object without `value`, or with `null`, answers `422`, and empty text stops serving the file.

`GET /v1/channel-connections/zalo-oa` returns the webhook URL as `webhookUrl` before any OA is connected. Until the connect,
there is no key to verify an event by. Zalo's registration test answers `200` and nothing of it is stored. It is the
`user_send_text` event with the message id "This is message id" and the text "This is testing message". An empty body
or `{}` answers `200` too. Every other event that no key signs answers `403`.

## Get the tokens

Margince does not run the OAuth grant. Get the pair last, right before the connect, because the connect spends the
refresh token. In Zalo's [API Explorer](https://developers.zalo.me/tools/explorer), choose the app, **Version 4** and
**OA Access Token**, pick the OA and allow access. The OA administrator must allow it. The page then shows the access
token and the refresh token. Zalo's
[authorization guide](https://developers.zalo.me/docs/official-account/bat-dau/xac-thuc-va-uy-quyen-cho-ung-dung-new)
covers the grant.

Obtain a fresh access and refresh token pair together. Once pasted, leave renewal to Margince. Testing the same
refresh token in another tool spends it. Keep the app and OA secrets separate; the webhook uses the OA secret
key. Verify real signed payloads and native OA Admin replies before qualifying the account.

## Connect the account

An admin connects the account on the screen, as
[Connecting WhatsApp and Zalo](../handbook/connecting-whatsapp-and-zalo.md#how-do-i-connect-a-zalo-oa) shows. The
screen sends `POST /v1/channel-connections/zalo-oa` on the admin's behalf, and an API client may call it too. The request
carries the values above, a display name and `readerTeamId`, and runs at the dialog's third step, **Connect**.
The server first answers what it can decide alone: a missing value, an OA that is already connected, a reader team
it would refuse. Then it checks the tokens with Zalo:

1. It reads the OA profile with the pasted access token. An access token of another OA is refused here, before the
   refresh token is spent. Zalo refuses an expired access token, and the check goes on to step 2.
2. It renews the pair once with the refresh token, the app id and the app secret. Zalo spends the pasted refresh
   token, so the renewed pair is the one sealed, with the expiry Zalo stated.
3. It reads the OA profile with the renewed access token, so a refresh token of another OA is refused as well.

A refusal names what to fix in its `code`, and saves nothing unless it is a failure while saving. The codes are
listed in the description of `POST /v1/channel-connections/zalo-oa` in `backend/api/crm.yaml`. Get a new token pair
after any `zalo_oa_mismatch` or `zalo_token_spent`. A `409` comes before step 1 and spends nothing, but an earlier connect of the same OA may have spent the pair.
A connect that loses to another connect of the same OA after step 2 answers `zalo_token_spent`. The response does not say whether step 1 or step 3 found the
mismatch, and after step 3 the renewal has used up the pasted refresh token; after a spent token it may have. A failure while saving also answers `zalo_token_spent`, though the save may have finished. Retry with a
new pair either way: a connect that did save is refused as already connected before Zalo spends it, and a replace
can be repeated, since a reload cannot show which secrets it saved. The OA
secret key cannot be checked this way; signed events check it.

When Zalo accepts, the server does four things in one transaction:

1. It seals the renewed access and refresh tokens together in the credential store.
2. It seals the app secret and the OA secret key together in the credential store.
3. It makes the OA's team seat, read by the reader team and starting `held`. An OA connected before wakes its
   earlier seat instead, which keeps its reader team and its `held` or `shared` posture.
4. It writes one `channel_connection` row with `provider = zalo_oa`, the OA id in `account_id`, the app id in
   `channel_id` and the status `connected`, together with its audit row. The admin is the approver, so there is no
   waiting state.

No secret is returned, logged or written to the audit row. Connecting an OA that already has a live connection
answers `409`. Only a human admin can connect, list, change the visibility of or disconnect an OA.

Once the connect succeeds, the dialog's last step, **Test message**, asks for a message to the OA from a personal
Zalo account and waits for it to be filed. It reads the account's `lastReceivedAt` and `lastProcessedAt`: a new
receipt shows as received, and as filed once `lastProcessedAt` reaches it. **Done** cannot be pressed until then. Only
a receipt that `lastProcessedAt` has not reached, while the account has a `lastErrorClass`, shows as not filed; a
processed receipt shows as filed even when the account has an error class.

Once the test message is filed, the step asks for a reply in OA Admin chat and waits for the account's
`lastEchoAt` to be later than the test message's `lastReceivedAt`. `lastEchoAt` is the send time of the newest
`oa_send_*` message that Margince filed through the OA, in any of its conversations. Nothing Margince sent counts.
The copy of a reply sent from Margince is filed onto that reply, which is already filed, and Margince consumes the
echo of its own question to a colleague before filing. While a newer receipt waits unfiled, the line says a message arrived, with the filing error if the
account has one. If nothing newer arrives 3 minutes after the reply line appears, the line names the webhook events
for messages the OA sends and keeps waiting. **Done** does not wait for the reply.

A text from the customer and a text reply pass both checks. Neither check sees an event that is off, such as
`user_send_image` or `oa_send_file`. So send a photo and a file each way, and check that they reach the thread.

## Who reads the messages

A held seat shows its messages to the reader team only. `PATCH /v1/channel-connections/zalo-oa/{id}/visibility` with
`mail_visibility: shared` and `confirm: true` makes the next message follow the sharing of the contact it is filed on,
as for a shared mailbox. Sharing needs the workspace setting `capture.shared_posture_allowed`. Messages filed before
the change keep their audience.

## What Zalo expects of the webhook

Zalo expects a `200` within two seconds and retries a failed delivery after 30 seconds, 5 minutes,
15 minutes, 30 minutes and one hour. Zalo does not send a `403` again. An event for an OA with no live connection
answers `403`, as no key signs it, so a message sent while the OA is disconnected is never filed.

## What the webhook does with an event

- An unsigned POST with an empty body or an empty JSON object returns `200` without recording an event.
  The route checks readiness, the rate limit and the body size first.
- Zalo's registration sample returns `200` without recording an event, signed or not. It is the `user_send_text`
  event with the message id "This is message id" and the text "This is testing message", which Zalo posts when the
  webhook URL is saved. It arrives before the admin has the OA secret key.
- It checks `X-ZEvent-Signature` against the OA secret key of every connected OA before it trusts anything but the
  `app_id` and `timestamp` the signature covers. An event that no key signs answers `403` and stores nothing of
  itself. It is decoded only to find the live account whose OA id and app id it names. That account counts one
  refused event. So does an account whose saved key cannot be read, and the account a signed event names when its
  own key did not sign it. The count is `refusedDeliveries` on the connection, with `refusedSince` and
  `lastRefusedAt`, on the one `capture_sync_state` row of the account's seat. A stored message sets the count back
  to `0` and clears `refusedSince`; `lastRefusedAt` stays. Anyone can name an OA, so a count only shows that events
  naming it fail. What the account's row then shows, and when an admin replaces the credentials, is in
  [Fix business messaging](../handbook/business-messaging-recovery.md#why-does-an-account-say-deliveries-refused).
- A key covers only its own OA: the event's OA id and app id must both be those of the connection whose key
  verified. Any other event is skipped.
- The OA id is the recipient of a `user_send_*` event and the sender of an `oa_send_*` event.
- Each message that passes is one `raw_capture` row (`source_system = zalo_oa`, keyed by OA id and `msg_id`) and one
  `zalo_oa_ingest` job, written in one transaction. A retried delivery refreshes its row and queues no second job.
- Follow, unfollow, seen and reaction events are acknowledged with `200` and stored nowhere.
- A message from an erased customer is dropped before anything is stored. The customer is keyed by the OA id and the
  customer's user id, because Zalo user ids are treated as scoped to one OA.
- The call makes no request to Zalo, so it answers inside Zalo's time limit. A `503` means the event could not be
  stored, and Zalo retries it.

## How a message is filed

The `zalo_oa_ingest` job files the message through the same entry as every chat network, while the connection is
still live. A customer's message and an OA Admin reply are one thread per customer on one contact. A reader of
the seat can reply from Margince within 48 hours after the customer's last message, the free consultation window.
Zalo reports the sent reply back as an OA message, and capture files that copy onto the reply. The worker keeps the files of a
message. It downloads them over https, from the hosts in `DefaultMediaHosts`
([`zalo/download.go`](../../backend/internal/modules/capture/zalo/download.go)) only, and it checks each redirect.
A file from any other host is not kept. The worker logs the link's own host, which may have redirected to the refused one. The limits on
a file, on the files of a message and on their total are `MaxInboundFileBytes`, `MaxInboundFiles` and
`MaxInboundMessageBytes` in [`pkg/extension/files.go`](../../backend/pkg/extension/files.go). A file that is too
large, is refused, fails its checksum, or stays unavailable after retries is not kept. A download that answers with
no bytes is retried, because a file can be served before its upload has finished. The message is still filed with a
note that the file was not kept, as for mail. A caption stays the message text.

Zalo sends events only for messages from the moment the webhook is set. Margince asks Zalo for no earlier
conversation, so a chat from before the connection is not filed. A connection disconnected between storing and filing, or a customer erased
in that time, leaves nothing behind.

- The thread key names the OA id, so two OAs never share a thread, even when the customer and the message id repeat.
- A reply that comes in before the customer message files in the same thread on the same contact.
- A job that runs twice, or at the same moment in two workers, files the message once. A job that fails after part of
  its work leaves nothing, and its retry files the message once.
- Erasing a contact destroys the raw originals of its messages.
- The gate `TestChatNetworksShareOneReceiveFileChangeAndSendPath` (`backend/gates/chatonepath_test.go`) fails when
  another path builds a chat record, writes its activity row or calls a provider's send API.

## Token renewal

The access token lives 25 hours and the refresh token is single use. The `zalo_token_renew` job runs every 30 minutes
and replaces the pair of every connected OA that has under six hours left.

- The new pair is sealed before the row names it, and the old pair is destroyed after the row does.
- A run holds the connection's row lock from the Zalo call until the new pair is committed. A second run skips a
  locked row, so two runs never spend one refresh token.
- If sealing fails after Zalo issued the new pair, the new pair is lost and the old refresh token no longer works.
  The next run then sees Zalo refuse it, and the connection becomes `reauth_required`.
- When Zalo refuses the refresh token, the connection becomes `reauth_required`. An admin replaces the credentials with
  a fresh token pair, as
  [Fix business messaging](../handbook/business-messaging-recovery.md#how-do-i-replace-expired-credentials) shows. A
  `reauth_required` connection still receives and files messages, because their signature does
  not use the access token. Only sending and calls that need the token fail.

## Disconnect

`DELETE /v1/channel-connections/zalo-oa/{id}` archives the connection, ends its seat and destroys the sealed secrets.
The route then stores nothing for the OA, and what it filed stays. Connecting the same OA again makes a new connection.

## Multiple accounts and recovery

Customer identities are unique within their account scope. A repeated user ID under another OA can bind a
separate customer. The account ID also keeps its conversation and message keys separate.

A member's profile confirmation still names one Zalo OA. A colleague submitting through another OA must first
confirm that OA's account. Do not assume confirmation on one OA recognizes the colleague through another.

`PATCH /v1/channel-connections/zalo-oa/{id}/credentials` replaces the access token, refresh token, app secret and
OA secret key without disconnecting. It runs the connect's check against the OA and app id the connection already
names. A refusal leaves the connection on the credentials it had, except `zalo_token_spent`, after which the
replacement may have been saved. The account and reader team stay. The optional `readerTeamId` on its
visibility request moves that seat to another team. Follow [recovery](recover-business-messaging.md) for retained
failures and [qualification](qualify-business-messaging.md) for the live procedure.

## What the tests prove, and what needs a live account

The tests use the real routes, the real signature check, the real job worker and the real filing path. Only Zalo is
simulated, with the event shapes its documents give. They cover these cases:

- connect, visibility change and disconnect, with the secrets staying sealed;
- a bad signature, a key that covers only its own OA, an unknown OA, and an event that names another app;
- follow, unfollow, seen and reaction events storing nothing;
- one thread on one contact for a customer message and an OA Admin reply, in either order;
- a held seat, and sharing opening the next message;
- an erased customer, and the same user id under two OAs;
- a disconnect between storing and filing, and a reconnect that keeps its thread;
- a job that runs twice or at once, and a job that fails after part of its work;
- token renewal, including a refused refresh token and a failed vault write.

These need a live OA and a Zalo app before you trust them:

- The registration sample for the other events that Zalo's webhook page can test. Only the `user_send_text`
  sample is known.
- The real event shapes, and the exact `timestamp` that the signature covers.
- That Zalo user ids are scoped to one OA, as the keys here assume.
- What Zalo sends for an OA Admin reply typed in the Zalo app, compared with one sent through the API.
- The renewal of tokens against the live OAuth service, and its limits.
- Media download from Zalo, and the real size and host of each file.

## Members who forward messages

A member confirms one Zalo account, and that account is tied to one OA: Zalo user ids are per OA. A member who forwards
customer messages through two OAs can have only the account for one of them recognised. A forward through the other is
filed as the member's own message.

## The question to a member

Besides a reader's reply to a customer, the OA sends the question to a member who forwarded messages that name no
author. The question also uses Zalo's customer-service message endpoint (`/v3.0/oa/message/cs`), so it spends the
OA's customer-service quota, and Margince sends it only within 48 hours after the newest forward in its batch. A
forward in a later batch does not reopen an earlier batch's window. Outside that window, or with no quota left, the
batch stays held until it expires.

The OA also sends a note about each new batch and a short answer to a member's code or reply. These messages use the
same endpoint and the same quota. One goes out only within 48 hours after the member's message. A member
gets the how-to answer, the "already filed" note and the list of waiting batches at most three times each in an hour.
An answer that Zalo refuses is not sent again.

Zalo's webhook does not mark forwards. Unquoted submissions from a verified colleague are therefore held for an
author through the shared forwarding path. This chat is a submission channel for that colleague. A quoted answer
or contact card goes through the clarification handler first. A usable card must identify the customer's account;
a phone-only card cannot invent a Zalo identity. Test real cards before advertising automatic author resolution.
