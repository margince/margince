# Connect a WhatsApp Business number

An admin connects one WhatsApp Business phone number, and Meta then posts the number's messages to this installation.
Each customer message, and each message the business types in the WhatsApp Business app (a Coexistence echo), files in
the customer's history through a team seat, as a shared mailbox's mail does. This page is for whoever runs the
installation; [connecting-whatsapp-and-zalo.md](../handbook/connecting-whatsapp-and-zalo.md) covers the screen.

## What you need

- A Meta app with the WhatsApp product, and a WhatsApp Business Account that holds the number. Meta's [get-started
  guide](https://developers.facebook.com/documentation/business-messaging/whatsapp/get-started) sets them up.
- The WhatsApp Business Account id, the phone number id, and the number in display form. In the app, **Use cases**,
  **Customize**, **Step 1. Try it out** shows the account id, as **Messaging account ID**. In the older layout,
  the WhatsApp **API Setup** page shows the account id and the numbers.
- A system-user access token for the account, and the app secret from **App settings → Basic**. The token
  needs the provider permissions for the account operations, media reads and colleague questions. Check
  `whatsapp_business_management` and `whatsapp_business_messaging` for those operations. Meta's
  [access token guide](https://developers.facebook.com/documentation/business-messaging/whatsapp/access-tokens/)
  makes one in Business settings under **System users**. The token on **Step 1. Try it out**, or on **API Setup** in the older layout,
  expires within a day.
- A team that reads the number's messages.
- A credential store on this installation, because both secrets are sealed in it.
- `--api-base-url` or `--public-base-url` set, so Meta can reach `<api_base_url>/v1/channel-events/whatsapp`. Here
  `<api_base_url>` is `--api-base-url`, or `--public-base-url` when that is unset.
- A worker running. The API stores each item and queues its job; the worker files it.

## Connect the number

In **Settings → Integrations → Messaging accounts**, an admin chooses **Add customer channel** and then
**WhatsApp Business**. On a **WhatsApp Business** card with no number yet, **Set up** on its **WhatsApp number** row
opens the same steps. Their first step lists where in Meta each value is, with a link to the page and to Meta's guide. When **Connect with Meta**
is on offer, that list is folded under **Where to find each detail in Meta**, which the admin opens first. The admin then chooses
**Enter details**, enters the WhatsApp Business Account id, the access token and the app secret, and chooses **Find numbers**. The server reads
`GET /{waba-id}/phone_numbers` from Meta, page by page, with that token (`POST /v1/channel-connections/whatsapp/phone-numbers`).
Nothing is stored by the lookup. The admin picks a number and a reader team, then chooses **Verify and connect**.

**Verify and connect** sends `POST /v1/channel-connections/whatsapp` with `verify: true`. A blank field, a missing
reader team or a number that is already connected is refused before Meta is called. The server then checks with Meta,
and writes nothing when a step fails:

1. The number must be in the account's list for that token. The display number is then the one Meta lists.
2. It reads the app the token was issued for (`GET /app`) and the account's `GET /{waba-id}/subscribed_apps`.
   Each of these calls carries `appsecret_proof`, made from the app secret, so Meta refuses a secret of another app.
3. When that app is missing, it subscribes it with `POST /{waba-id}/subscribed_apps` and reads the list again.
   The subscription is per account, so the second number of an account finds it in place and makes no second one.

A refusal answers `422`, or `502` when Meta could not be reached, with a `code` that names the step:

| Code | What to do |
|---|---|
| `whatsapp_token_rejected` | Meta refused the token: it is wrong, expired or revoked. Create a new system-user token. |
| `whatsapp_app_secret_mismatch` | The app secret is not the secret of the token's app. Copy it from that app. |
| `whatsapp_permission_missing` | Grant `whatsapp_business_management` and `whatsapp_business_messaging` for the account. |
| `whatsapp_account_not_readable` | The token cannot read that account id. It may belong to another business. |
| `whatsapp_number_not_in_account` | The number is not in that account. Find the numbers again and pick one. |
| `whatsapp_subscription_unconfirmed` | Meta accepted the subscription but does not list it yet. Try again. |
| `whatsapp_unreachable` | Meta could not be reached. Try again. |

A retry is safe. Meta treats a repeated subscription as a success, and a second connection of a live number answers
`409`.

When the checks pass, or when `verify` is left out, the server does four things in one transaction:

1. It makes a random verify token.
2. It seals the access token, and the app secret together with the verify token, in the credential store.
3. It makes the number's team seat, read by the reader team and starting `held`.
4. It writes one `channel_connection` row with `provider = whatsapp`, the phone number id in `account_id`, and the
   status `connected`, together with its audit row. The admin is the approver, so there is no waiting state.

Without `verify` the server makes no call to Meta, as connections made before **Verify and connect** existed were
made. The answer carries the verification token. A human admin can retrieve it again through
`GET /v1/channel-connections/whatsapp/{id}/verification`. The response is not cached. The access token and app
secret are never returned or written to the audit row. Connecting a number that already has a live connection answers `409`. Only a human admin can connect,
list, check, change the visibility of or disconnect a number.

**Check setup** in the account menu (`POST /v1/channel-connections/whatsapp/{id}/setup`) runs the same checks for a
connected number with its sealed token, and subscribes the app when the subscription is missing. It works for a number
connected by hand before this check existed. It never changes the connection: a failed check leaves a working number
receiving, and the admin runs it again after fixing the cause. The result is not stored; each check reads Meta again.

The check also names the number's platform from its `platform_type` and `is_on_biz_app`. A `CLOUD_API` number
with `is_on_biz_app` set is `coexistence`, any other `CLOUD_API` number is `cloud_api`, and every other number is
`neither`. Meta delivers no message for a number on neither, so the screen leaves that step open and says to register
the number or connect it with **Connect with Meta**. The check still passes, because the number and the subscription
are right.

**Check setup** makes a missing subscription with this installation's webhook address as the account's
`override_callback_uri`, checked by Meta with the number's verify token. A shared Meta app's own callback address may
be another installation's, so the account's events must name this one.

Two installations can both pass the signup refusal below in the same seconds. The later subscription then replaces
the earlier one's `override_callback_uri`, and no lock can stop it, because each installation has its own database and
Meta has no conditional write. So **Check setup** also reads the account's `override_callback_uri` each time it runs.
When it names another address, the check answers `409` with `code: whatsapp_account_taken_over`, and the admin decides
which installation keeps the account. The check runs when an admin starts it; nothing runs it on a schedule.

## Connect with Meta (Embedded Signup)

One Meta app can serve every business, and several installations. The business logs in to that app and picks its
number in Meta's window; nobody types an id, a token or a PIN.

What whoever runs the installation sets up once:

1. A Meta business app with the WhatsApp product and Facebook Login for Business. Its app review must grant
   `whatsapp_business_management` and `whatsapp_business_messaging` before businesses outside the app's own can sign up.
2. In Facebook Login for Business, a configuration for WhatsApp Embedded Signup with those two permissions. Keep its
   configuration id.
3. The callback address listed under the app's redirect URIs in Margince
   (`<api base>/v1/channel-connections/whatsapp/signup/callback`) in **Valid OAuth Redirect URIs**.
4. In Margince, the app id, app secret and configuration id in **Meta app for WhatsApp**, the row under the
   numbers of the **WhatsApp Business** card
   (`PUT /v1/installation/oauth-apps/meta` with `client_id`, `client_secret` and `config_id`). The secret is sealed.
5. A connector state key (`--connector-state-key`) and `--public-base-url`, as every OAuth connect needs.

The flow:

1. `POST /v1/channel-connections/whatsapp/signup` answers the address of Meta's login dialog with the app id, the
   configuration id and a signed `state`. The state names the admin, expires after ten minutes, and matches a nonce
   cookie of the admin's browser. `coexistence: true` asks Meta to onboard a number that stays in the WhatsApp Business
   app. The browser opens the dialog as a full page, so the app's CSP and COOP headers stay as they are.
2. Meta returns to the callback. The callback refuses a state that does not verify, has expired, or does not match the
   browser's nonce cookie, and clears the cookie, so a state works once. It checks that the admin it names is still an
   admin. It trades the code for the business's token (`GET /oauth/access_token`) and reads the accounts the token may
   manage from `GET /debug_token`. A token of another app is refused. The token and accounts are held, sealed with a
   key derived from the state key, in an `HttpOnly`, `SameSite=Strict` cookie for ten minutes. It names the admin and
   the company and is read by no one else. Nothing is written to the database.
3. `GET /v1/channel-connections/whatsapp/signup/numbers` lists the numbers of those accounts.
4. `POST /v1/channel-connections/whatsapp/signup/connect` connects the picked number. It refuses an account the token
   does not manage and a number not in the account. Meta keeps one `override_callback_uri` per account, so it also
   reads the account's current one from `GET /{waba-id}/subscribed_apps`. When another address is set, for example by
   another installation that shares the Meta app, it refuses with `409` and `code: whatsapp_account_received_elsewhere`
   before it writes anything. An account the app is subscribed to with no override sends its events to the app's own
   callback, which it reads from `GET /{app-id}/subscriptions` with the app's token (app id and app secret). When that
   callback is not this installation's, it refuses the same way. It writes the connection like a hand connect, with the token and the app secret sealed.
   For a number to register, it makes a random six-digit registration PIN, used for the registration call only and
   kept nowhere. Then it subscribes the app with `override_callback_uri` set to `<api_base_url>/v1/channel-events/whatsapp` and the
   number's verify token; Meta checks that address before it answers. It confirms the subscription, and registers the
   number with the PIN (`POST /{phone-id}/register`). It registers no number when the signup was for Coexistence, or
   when Meta already lists the number's `platform_type` as `CLOUD_API`. When a step on Meta's side fails, the
   connection is disconnected again and the answer names the step; start the signup again.

A callback that connects nothing logs one line that names its outcome, at error level for `failed` and at warning
level otherwise. When Meta refuses the code exchange, the line adds the setup code, Meta's error code, subcode and
`meta_message`. A `denied` return adds what Meta put on the return address: `meta_error`, `meta_error_reason` and `meta_error_description`, never the code or the state. It returns the admin to `#/settings/integrations/telegram?whatsapp_signup=<outcome>`, where the connect step says what to do next:

| Outcome | Cause |
|---|---|
| `expired` | The signed state ran out (after ten minutes), does not verify, or another connect flow signed it. |
| `other_browser` | No nonce cookie in this browser matches the state: the signup started in another browser, a second signup here replaced the cookie, or the browser blocks it. |
| `denied` | Meta returned an `error`: the admin canceled the login, or Meta stopped it. Meta stops every login with "can't onboard customers right now" until the Meta app's business onboards as a Tech Provider, and closing that screen returns here. No documented `error_reason` tells that stop from a cancel, so it has no outcome of its own: the message names the Tech Provider step, and the log line holds Meta's words. |
| `no_code` | Meta returned with neither a code nor an error. |
| `no_access` | The admin the state names may no longer connect channels. |
| `read_only_seat` | The admin's seat cannot write. |
| `no_app` | The Meta app or its configuration id is gone. |
| `code_refused` | Meta refused to trade the code because it ran out or was used (OAuth subcode 36007 or 36009). |
| `app_refused` | Meta refused the code exchange for any other reason. Common causes are a wrong app secret, the callback address missing from **Valid OAuth Redirect URIs**, or a token another app issued; the log line holds Meta's reason. Retrying fails until the cause is fixed. |
| `meta_unreachable` | Meta could not be reached. |
| `no_account` | The token manages no WhatsApp Business Account. **Continue** on Meta's screen that says the app was linked before reuses an earlier grant that holds none; the message tells the admin to choose **Edit Settings** there and pick the WhatsApp account. |
| `failed` | This installation could not finish, for example with no credential store; the log line holds the cause. |

`whatsappsignup.Outcomes()` lists them, and `backend/gates/frontendvocabularymirrors_test.go` holds the browser's list to it. An outcome a browser does not know shows the `failed` message.

Every webhook is signed with the shared app's secret, so the webhook edge checks each item against the number and
account it was connected under.

## Complete Meta onboarding

Follow Meta's [Business app onboarding](https://developers.facebook.com/documentation/business-messaging/whatsapp/embedded-signup/onboarding-business-app-users).
Keeping the existing Business app requires Coexistence onboarding. Complete the supported Embedded Signup flow
under the app that will sign deliveries to Margince. Check Meta's provider-program requirements and account
eligibility before promising a connection. A number merely registered with Cloud API does not establish Coexistence.

The app owner must finish required verification, app review and permission grants. A test number proves less
than a live customer-owned business number. Do not ask a business to paste another provider's private app secret.
An external onboarding provider must arrange delivery compatible with Margince's signature verification under
an app the installation's owner controls, or this credential flow cannot connect that setup.

**Verify and connect** and **Check setup** subscribe the token's app to the account through
[the account's subscribed-apps edge](https://developers.facebook.com/docs/graph-api/reference/whats-app-business-account/subscribed_apps).
Configuring the callback URL and webhook fields in the app dashboard is a separate step. Meta sends replies typed in the WhatsApp Business app only to an app whose webhook takes `smb_message_echoes`, and sets the fields per app. So **Check setup** on a Coexistence number also reads the app's fields from `GET /{app-id}/subscriptions` with the app's token (app id and the number's sealed app secret). Without the field it answers `422` with `code: whatsapp_echoes_off` and changes nothing; a Cloud API number is not asked.

Meta's [pricing page](https://developers.facebook.com/documentation/business-messaging/whatsapp/pricing)
sets provider charges. Check current account restrictions and native-client coverage with the owner.
Margince does not quote or collect those charges through the connector.

## Who reads the messages

A held seat shows its messages to the reader team only. `PATCH /v1/channel-connections/whatsapp/{id}/visibility`
with `mail_visibility: shared` and `confirm: true` makes the next message follow the sharing of the contact it is
filed on, as for a shared mailbox. Sharing needs the workspace setting `capture.shared_posture_allowed`, and
`classified` is refused. Messages filed before the change keep their audience. The shared-mailbox routes answer `404`
for this seat, so the visibility route is the only way to change it.

An optional `readerTeamId` on the visibility request moves the account to another reader team through the shared
mailbox handover. It affects that seat's held history too. Omit it to keep the current team.

## Subscribe the webhook in Meta

1. In Margince, use the webhook step after **Verify and connect**, or reopen **Setup guide** from the account menu. In
   the [Meta App Dashboard](https://developers.facebook.com/apps/), open this number's app, then **Use cases →
   Customize → Step 2. Production setup → Configure Webhooks**. In the older layout, open **WhatsApp → Configuration →
   Webhook**. With Meta's test number, a message from any phone reaches the webhook, and a reply only the phones on
   its recipient list.
2. Copy **Callback URL** and **Verify token** into the corresponding Meta fields, then choose **Verify and save**
   in Meta. For a saved account, select **Show verify token** in the guide. If the callback URL is missing,
   configure the public HTTPS address first. Meta calls the callback with `hub.challenge` and receives the challenge
   as plain text when the token belongs to a connected number. A mismatched token answers `403`.
3. Subscribe to `messages` for incoming customer messages. It also carries edits, revokes, reactions and delivery
   statuses. Only messages, edits and revokes are stored. For replies typed in the WhatsApp Business phone app,
   complete Coexistence onboarding and subscribe to `smb_message_echoes` as well.
4. Choose **Check setup** in the account menu. It confirms the number and the app's subscription to the account,
   and makes the subscription when it is missing.
5. Send a new message from a separate customer phone and look in **History** on the sender's contact. You can first
   try incoming capture using Meta's test number. For a Coexistence number, also reply from the WhatsApp Business
   phone app and check that both messages appear once on that contact. In **Add customer channel**, the test
   message step asks for that reply once the test message is filed. It ticks when the number's `lastEchoAt`, the
   send time of the newest echo Margince filed through it, is later than the test message's `lastReceivedAt`. Any
   echo on the number counts, not only one in the test conversation. While a newer receipt waits unfiled, the line
   says a message arrived, with the filing error if the account has one. If nothing newer arrives 3 minutes after
   the reply line appears, it names `smb_message_echoes` and keeps waiting.

**Close** dismisses the guide. **Setup guide** in the account menu opens it again.

Other fields, such as `history`, `smb_app_state_sync` and `account_update`, are acknowledged and change nothing.

## What the webhook does with a delivery

- It checks `X-Hub-Signature-256` against the app secret of every connected number before it trusts anything in
  the body. A body that no secret signs answers `403` and stores nothing of itself. It is decoded only to find the
  live numbers it names, under the business account each was connected with. Each of those counts one refused
  delivery. So does a number whose saved secret cannot be read, and a number named in a signed body that its own
  secret did not sign. The count is `refusedDeliveries` on the connection, with `refusedSince` and `lastRefusedAt`.
  It sits on the one `capture_sync_state` row of the number's seat, so repeated refusals cannot grow a table. A
  stored message sets the count back to `0` and clears `refusedSince`; `lastRefusedAt` stays. Anyone can name a
  number, so a count only shows that deliveries naming it fail.
- A secret covers only its own numbers. Items for a number that the verified secrets do not cover are skipped, so
  two numbers under two Meta apps cannot file under each other.
- Each message, echo, edit and revoke that passes is one `raw_capture` row (`source_system = whatsapp`) and one
  `whatsapp_ingest` job, written in one transaction. A redelivered item refreshes its row and queues no second job.
- A delivery status and a reaction store nothing. A `failed` status that names the number, message id and customer
  of a sent reply marks that reply bounced, so **History** reads it as not delivered.
- An item from an erased customer is dropped before anything is stored. A customer with a phone is keyed by the phone
  digits, and one with only a business-scoped user id by that id inside the WhatsApp Business Account.
- An item that cannot be decoded is skipped and counted, and the rest of the batch is kept.
- The call makes no request to Meta, so it answers inside Meta's time limit. A `503` means the delivery or a failed
  status could not be stored, and Meta retries it.

## How a message is filed

The `whatsapp_ingest` job files the item through the same entry as every chat network, while the connection is still
live: `capture.FileChatMessage` for a message, and `capture.ChangeChatMessage` for an edit or a revoke. The gate
`TestChatNetworksShareOneReceiveFileChangeAndSendPath` (`backend/gates/chatonepath_test.go`) fails when another path
builds a chat record, writes its activity row or calls a provider's send API.

- A customer message and a business echo are one thread per customer on one contact, in either order of arrival. The
  thread key names the phone number id, so two numbers never share a thread, even when the customer and the message
  id repeat.
- The audience follows the contact as for mail. A held seat keeps a message from colleagues outside the reader team
  until the contact is shared or an admin shares the seat.
- A reader of the seat can reply from Margince for 24 hours after the customer's last message, to their `wa_id` or,
  without a phone, their business-scoped user id. Meta echoes only Business app sends, so the reply is its one copy.
  Later, the reply answers `422` with `business_reply_window_closed`. An agent's reply is refused as `needs_human`.
- An edit changes the text of the filed message, and an older edit changes nothing. A revoke removes nothing on a
  company number, because any member of the team may delete there. A revoke that arrives before its message is noted,
  so a copy that arrives after it is not filed.
- The worker keeps the files of a message. It downloads them from Meta over https, from allowed hosts only, and it
  checks each redirect. The limits are 25 MiB for a file, 20 files and 50 MiB for a message. A file that is too large,
  is refused, fails its checksum, or stays unavailable after retries is not kept. The message is still filed with a
  note that the file was not kept, as for mail. A caption stays the message text. Each file that is refused, fails its
  checksum, stays unavailable or arrives empty adds one to the number's `failedMediaDownloads`, which the account's
  row shows with `failedMediaSince` and the latest such message, when the reader may read it. A file over a limit does
  not count, and leaves the count as it is; a later message that keeps all its files sets it to zero. A media token
  Meta rejects files nothing and counts nothing: the number needs new credentials.
- A number disconnected, or a customer erased, between storing and filing leaves nothing: the stored item is destroyed.
- Erasing a contact destroys the raw originals of its messages. An erased phone or user id is not stored again, and
  an erased business-scoped id is erased only under its own account.
- A job that runs twice, or at the same moment in two workers, files the message once. A job that fails after part of
  its work leaves nothing, and its retry files the message once.

## Observe and recover

The API status `connected` means configured and admitted for capture. The screen shows **Waiting for first message**
until an authenticated event arrives, then **Capturing** with **Last event received**. It adds **Last event processed**
only while processing lags, once an earlier event was processed. Both stamps measure events: a reaction moves both
and is discarded. Neither proves complete coverage. Unless a fault of the connection comes first, it shows **Deliveries refused** while `refusedDeliveries` is
above `0`. A count alone does not prove the secret is wrong: choose **Replace credentials** only if the app secret
changed at Meta, then send a test message. Follow [qualification](qualify-business-messaging.md) and [recovery](recover-business-messaging.md).

`PATCH /v1/channel-connections/whatsapp/{id}/credentials` replaces `accessToken` and `appSecret` in place.
It first runs the checks of a verified connect: the token reads the number's account, the app secret belongs to
the token's app, and the app is subscribed to the account. A missing subscription is made. A refusal keeps the
number on the credentials it had, though Meta keeps a subscription it accepted before the refusal.
It keeps the verification token and seat. Update a changed signing secret in Meta too. Retry retained failed
events after fixing the cause. Margince imports no chat history that Meta shares at Coexistence onboarding: the `history` and `smb_app_state_sync` fields are acknowledged and dropped.

## Disconnect

`DELETE /v1/channel-connections/whatsapp/{id}` archives the connection, ends its seat and destroys the sealed secrets.
The route then stores nothing for the number, and what it filed stays. Connecting the same number again makes a new
connection and a new verify token, and the thread keys stay the same. Use the same reader team, or the answer is
`409`.

## What the tests prove, and what needs a live account

The tests use the real routes, the real signature check, the real job worker and the real filing path. Only Meta is
simulated, with the delivery shapes the Graph API documents. They cover these cases:

- connect, list, visibility change and disconnect, with the secrets staying sealed;
- the number lookup over several pages, and one subscription for two numbers of one account;
- a failed subscription and its retry, and a token that expired, lacks a permission or belongs to another business;
- a check of a number connected by hand, and a failed check that leaves the number receiving;
- Embedded Signup: the code exchange, a token of another app, and a business that reaches only its own accounts;
- Embedded Signup: the override address checked with the number's verify token, no PIN kept with the connection, and a Coexistence
  signup that registers nothing;
- Embedded Signup: a failed subscription, address check or registration that leaves no live number and can be retried;
- Embedded Signup: an account whose events another installation receives, refused before anything is written;
- a `denied` return that logs Meta's `error`, `error_reason` and `error_description`, and a Coexistence **Check setup** that fails until the app takes `smb_message_echoes`;
- two businesses whose numbers share one app secret, each item filing only under its own number and account;
- the verify challenge, a bad signature, a secret that covers only its own numbers, and an unknown number;
- one thread on one contact for a customer message and an echo, in either order;
- a held seat, and sharing opening the next message;
- edits, revokes, reactions and statuses;
- an erased phone or user id, and the erasure of a contact destroying its originals;
- the same message id on two numbers, a reconnect that keeps its thread, and a disconnect between storing and
  filing;
- a job that runs twice or at once, and a job that fails after part of its work.

These need a live number and a Meta app before you trust them:

- That Meta posts `smb_message_echoes` for a Coexistence number, and what it sends for an edit made in the Business
  app.
- The real fields of an edit and a revoke, and whether an edit arrives with the new text.
- What Meta puts on the return address when it stops a login with "can't onboard customers right now".
- Embedded Signup with a live Meta app: the dialog's extras, the token and accounts it gives, the registration of a
  new number, and Meta's check of the override callback address.
- Business-scoped user ids, and what Meta sends when a customer hides a phone number.
- The retry timing of Meta after a `503`, and the size limit of a batch.
- Media download from Meta, and the real size and host of each file.
- That Meta's `is_on_biz_app` is `true` for a number in the WhatsApp Business app that the Cloud API also reaches. The platform **Check setup** names reads it so.

## The question to a member

The number sends one kind of message: the question to a member who forwarded messages that name no author. It
asks "Who wrote this?" in the member's chat with the number, and the member answers there. The question is a free-form
text, so Meta allows it only within 24 hours after the member last wrote. After that the batch stays held until it
expires. The number sends nothing to a customer, and a reply into a customer's conversation is still refused.

`whatsapp_business_messaging` must be on the token. A refusal leaves the batch held. Have the app owner grant
the required permission, then replace the credentials. Known unsent questions are rearmed after replacement; a
question with an uncertain delivery outcome is not repeated. Check the question and answer before relying on filing.
