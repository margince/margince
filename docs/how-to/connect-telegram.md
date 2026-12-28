<!-- prose:plain -->
# Connect a Telegram bot

The handbook page [connecting-mail-and-calendars.md](../handbook/connecting-mail-and-calendars.md) covers what an admin
does on the screen. This page is for those who run Margince. It says what the installation needs, what each step does on
the server, how to check it, and what each failure means. The REST surface is the contract (`backend/api/crm.yaml`).
How messages come in: [capture-connectors.md](../explanation/capture-connectors.md). How replies go out: [outbound-messaging.md](../explanation/outbound-messaging.md).

> **One company per installation**, so nothing here picks a tenant: `channel_connection` has no tenant column, and
> core tables have no row-level security. "The bot" below means the one bot of the installation.

## What kind of connection this is

A bot binding is **not** a mailbox. A mailbox is the grant of one human over their own mail. A Telegram
bot is an **admin who binds one bot for every user**. That has these results:

- **One live bot, and no more.** `uq_channel_connection_provider` is a unique index over only the live
  rows, keyed on `(provider)`. Every reply that goes out looks up the bot of the installation, so with two
  live bindings the send path refuses to guess. A second bot would remove the way to reply on either one.
- The screen holds this rule too: once a bot has a binding, the **Telegram bot** row has no **Set up** button.
- **Admin and ops bind it; all read it.** The RBAC grants for `channel_connection` give create,
  update and delete to `admin` and `ops` only. `management`, `manager`, `rep` and `read_only` all hold
  read. A rep needs to know whether the channel is live before they expect a reply to come there.
- Every action is also `x-agent-access: human-only`. The bot token can read every message the bot gets,
  so an agent must never bind one on its own.
- **The customer writes to the bot first.** A Telegram bot cannot start a chat. A contact can only be
  reached once a message from them binds a channel identity for them. So the composer offers Telegram
  only for a contact who already has a chat on it.

A mailbox connector has several things that this one does not. There is no OAuth app, no consent
redirect, no callback URI, and no HTTP route for messages that come in. **Messages come in by long poll**: this
installation calls out, and nothing ever calls in.

## Before you start

You need two things:

- **A bot token from BotFather.** Write to [@BotFather](https://t.me/BotFather) on Telegram, send
  `/newbot`, and keep the token it gives you. It has the shape `<bot id>:<secret>`. The server checks
  that shape before it spends a network call on it. So when you paste the *user name* of a bot, it comes
  back refused, without a call.
- **The vault key**, `MARGINCE_KEYVAULT_ROOT_KEY` (`base64` of 32 bytes), on **both** the API and the
  worker. The API seals the token on connect, and the worker opens it on every poll.

Without a vault, the list still answers `200`. An already connected bot still lists, and its row shows no **Set up**.
Only an installation with no bot shows **Set up** on the **Telegram bot** row and offers the bot in **Add customer channel**.
A connect there fails with `channel_credentials_not_configured` (503), as does every path that changes data, so the
API stores no token that nothing could open. And the worker registers **neither** Telegram job: `telegram_poll` and `telegram_poll_sweep` declare `registration: {when: [ChannelVault], absent: registers_nothing}`.

```sh
export MARGINCE_KEYVAULT_ROOT_KEY="$(openssl rand -base64 32)"  # base64 of exactly 32 bytes
```

This surface does **not** need or read any of these:

| Not needed | Why |
|---|---|
| An OAuth app, or a client ID and secret | There is no consent step; the token *is* the credential. |
| `MARGINCE_CONNECTOR_STATE_KEY` | There is nothing to sign: no redirect, and no state that goes out and comes back. |
| `MARGINCE_PUBLIC_BASE_URL` | Nothing needs to know where to reach this installation. |
| A callback or redirect URI | The same. `WithChannelSurface()` takes no deployment config at all. |
| A webhook route for messages that come in | The poller calls `getUpdates`. The connect step **clears** any webhook the bot already has, because Telegram refuses `getUpdates` while one is registered. |

> Start again with `make dev` after you set the vault key.

## What connect does

Connect queues the first `telegram_poll` of the binding in its own transaction, and so does a new token.
A poll of the old token that still runs or retries holds that job back. Its retry reads the new token, and so does a sweep turn after it ends.

That first poll asks Telegram with no wait, so the bot shows as polled within seconds while the worker runs.
If the answer is empty, the same job then holds a long poll, so a test message need not wait for the sweep.
After it, the `telegram_poll_sweep` dispatcher of the worker runs every `30s` and starts a long poll on each turn.
The cursor starts at `0` ("whatever Telegram still holds"), so a new bot gets the messages that already wait for it.

**A failed connect leaves no part done.** Connect runs in a fixed order:

1. `getMe` checks the token, and returns the bot ID and the @ user name.
2. `deleteWebhook` clears any webhook that is registered. Connect does not send `drop_pending_updates`, because those
   waiting updates are the messages of the customer.
3. Margince seals the token in the vault.
4. Margince adds the row as `connected`, with a cursor of 0, in **one transaction with its audit row**.

Nothing comes after that write, because a poll calls out, and there is nothing to register. No server
makes the `pending` status of the schema. The screen still shows it as **Pending confirmation** if one
comes from an older server, so it never looks live.

A failure at any step before the commit leaves nothing behind but a vault entry. The path deletes that
entry itself when another write takes the unique index first.

## What each status means

| Badge | Status | Meaning |
|---|---|---|
| **Capturing** | `connected` | Live. Polled on every turn of the dispatcher. |
| **Needs attention** | `connected` | Polling has stopped. The row says when Margince last read the bot; check that the worker runs. |
| **Needs attention** | `reauth_required` | Telegram refused the sealed token. No retry can repair it. |
| **Needs attention** | `error` | Another reader holds the updates of this bot. Find it and stop it: a second installation, a staging stack, or some other integration. |
| **Disconnected** | `disconnected` | Archived, and not in the list. |

Margince does not poll either stopped status again. The scan for due rows picks only `connected` rows,
and that ends the retry loop. A checked new token writes `connected` and resumes polling.
For a other reader, stop that reader before replacing the token. The audit log records
the reason in `poll_stopped_because`, because the row itself has no column for it.

## Rotate the token

**Replace token** on the bot's row rotates **in place**; it is never a disconnect and then a reconnect. Here is what stays, and
what starts again:

- **The row stays**, and with it every channel identity binding and all captured history. Telegram user
  IDs are the same for all bots, and the unique key of the identity leaves out the bot ID. So identities
  still match after you rotate, even after a swap to a *different* bot.
- **The poll cursor starts again** (`poll_offset = 0`). `update_id` is a count for each bot. Say the new bot
  kept the place of the old bot in that count. Then the poll would ask it for numbers past any it has
  sent. Every message sent to it would be skipped, and no one would know.
- **Rotation never takes the connection down.** A poll calls out, so only the row decides which token the next poll
  uses. To point the row at the new token is the whole change.
- **Margince deletes the old token** from the vault once the row names the new one. Nothing else would
  ever remove it.
- Margince clears the webhook of the new bot, for the same reason connect clears one. The old bot needs
  nothing: it stops being polled as soon as the row stops naming it.

Say you rotate while a poll or a send is in the middle. A fence keeps it safe. The step where the poll
moves its place forward carries a `channel_id = <the bot it actually spoke to>` check. The send path
reads the version of the binding again right before it uses the credential. If they do not match, it refuses for
a short time, so the delivery looks up the binding again and does not stop.

## Disconnect

Three kinds of state have three different results:

| | What happens |
|---|---|
| The binding row | **Archived**, status `disconnected`. That stops the poll (the scan for due rows picks only live `connected` rows). It also frees the unique index on live rows, so the same bot, or another one, can connect here again later. |
| The bot token | **Deleted** in the vault. To take back a connection removes the credential, and the row too. |
| Captured activities, contacts, channel identities | **Kept.** To disconnect stops capture; it does not erase history. (To erase is the job of Art. 17; see [explanation/privacy-and-consent.md](../explanation/privacy-and-consent.md).) |

Like connect and rotate, this needs the vault. Without one it refuses, so it does not archive a row whose
sealed token nothing could then delete.

## Check it from end to end

1. **The bot has a binding.** **Settings → Integrations → Messaging accounts** shows the **Telegram bot** row as **Capturing**.
2. **A customer message turns into an activity.** From a **second** Telegram account, open a private chat
   with the bot and send a message.
3. **The contact was created.** The Sink sends the sender through the one place that finds copies, in
   the contacts module. It does the same for the sender of a mail.
4. **Grant consent.** Open the contact, find the **Consent** section, and **Grant** the purpose you mean
   to send under.
5. **Reply from the timeline.** Click **Reply** on the entry from the customer, pick a **Consent purpose**, and
   confirm.
6. **The reply is filed on its chat.** The activity that goes out carries the `thread_key` of the first
   message.
7. **The token never shows.** No read returns it: not the list, not the connect response, and not the
   audit log.

More on step 2: within about one turn of the dispatcher, the message appears on the timeline as an
activity. It has `kind: message`, `channel_provider: telegram` and `direction: inbound`, and the stamp
`connector:telegram`. Every captured channel message files as the one `message` kind, and
`channel_provider` names the transport. So to ask for Telegram means `channel_provider=telegram`. A
message with media and no words reads as a short label inside `[ ]`, such as `[photo]` or
`[voice message]`. So the
timeline still shows that the customer wrote.

More on step 3: the contact has **no owner**. A bot for the whole workspace works for no one human, and the
`connected_by` of the connection is for the audit only. So the admin who connected the bot never becomes
the owner. **Margince makes no company**, because a channel identity has no mail domain to make one from.

More on step 4: some purposes need a double opt-in token first. Sending is refused by default *for each
purpose*: a grant for one purpose never allows another.

More on step 5: what the user sees in the composer is in
[sending-mail.md](../handbook/sending-mail.md). On the server:

- **You never name who gets the message.** The entry you replied to *is* the chat, and its
  `channel_provider` names the channel. The server finds the channel identity of the contact that chat is
  with. The request carries only the body, the consent purpose, and if you want, files already stored
  in Margince. It names them by ID, and you do not add them here.
- Without a grant, Margince holds the send back, and the composer links back to the contact's consent.
- **Reply does not appear** for a contact the channel cannot reach. That is an identity with no binding,
  or one that Telegram has reported as blocking the bot. Margince does not offer a button that could only fail.

More on step 6: so the reply check of capture matches the next message from the customer against it. It
sends the `engagement.reply` event, which names `telegram` as the channel.

More on step 7: the audit images carry the provider, bot ID, label and status, and never a vault reference.

## When connecting fails

Every refused call answers with RFC 7807, and a fixed `detail`. The connect form shows that `detail` word for word, in a warning
box, and does not turn it into `couldn't connect`. The `description` text from Telegram never reaches
the wire: it stays in the error that the server logs. The `code` column is what you will find in
a log or an audit row.

| What the warning box tells you | `code` (status) | What to do |
|---|---|---|
| The token was refused, or cannot be a BotFather token at all | `channel_token_rejected` (400) | Check the token BotFather gave you, and that no one revoked it. |
| A bot is already connected here | `channel_workspace_already_bound` (409) | Disconnect it first, or use **Replace token** to point the binding at a different bot. |
| Someone else changed this connection while it was open for you | `version_skew` (409) | Open the page again and try again; nothing was written. |
| Telegram could not be reached | `channel_provider_unreachable` (502) | Nothing was changed; try again once the provider is back. |
| Telegram read the request and refused it | `channel_provider_rejected` (502) | Nothing was changed; check that no one has limited or deleted the bot in BotFather. |
| No credential store is set up | `channel_credentials_not_configured` (503) | Set `MARGINCE_KEYVAULT_ROOT_KEY`, and restart. |
| The **Telegram bot** row says **Not available** | `channel_connections_not_configured` (503) | The list itself was refused: this server role has no channel store, and says so with a 503 and not a 500. `cmd/api` always has one (`WithChannelSurface`), so a missing vault never shows this. |
| You may not change this | `permission_denied` (403) | Every role can read; only admin and ops can bind. |
| No such connection | `not_found` (404) | This keeps it secret whether the row exists: an archived binding reads the same. Open the page again. |
| (no warning box) | `conflict` (409) | This binary has no code for that provider, or some unique index other than the rule on live rows refused the write. Margince has code only for `telegram`. This is the last answer, and adds no second rule for bindings. |

## Telegram Business accounts

A company can also link a Telegram Business account to the bot. The owner of the account picks the bot in the
Telegram app, and the bot then sees the private chats of that account. The steps for an admin on the screen are in
the handbook page. This section is for those who run Margince.

- Customers write to the account, not to the bot. Messages in both directions file in the history of the customer,
  including the replies the owner types in the Telegram app.
- The poller asks Telegram for the business updates that `AllowedUpdates` lists
  (`backend/internal/modules/capture/telegram/subject.go`). No webhook and no extra credential is needed.
- The link of the owner comes in as a `business_connection` update. It makes a `channel_connection` row with
  `provider = telegram_business` and the status `pending_approval`. No message of the account is stored before approval.
- A message can name a link the poller never read: Telegram dropped the update, another program read it, or the bot was
  connected again. The poller then asks `getBusinessConnection`, for at most five links per batch and each once in 10
  minutes (`backend/internal/compose/telegramlinks`). A batch stops before a link not asked yet, and that part comes back
  on the next poll. So does a batch whose ask failed. An outage or a cancelled poll retries, and a `429` waits the time
  Telegram names, at most five minutes. A link switched on waits for approval; a message of one switched off is lost.
- `POST /v1/channel-connections/telegram-business/{id}/approve` approves it and makes the team seat of the account. The
  first approval needs `readerTeamId`, or the answer is `422` with `reader_team_required`. The seat starts `held`. A
  `409` has two causes: the owner switched the link off in Telegram, or the approval names another team. For the second
  the code is `chat_account_readers_differ`, and `details.reader_team_id` names the team reading the account. If the
  account was approved before, its link lists the seat's team in `readerTeamId`, and an approval without one keeps it.
- `PATCH /v1/channel-connections/telegram-business/{id}/visibility` with `mail_visibility: shared` and
  `confirm: true` makes the next message follow the sharing of its contact. It needs the workspace setting
  `capture.shared_posture_allowed`. Messages filed before the change keep their audience.
- A reader-team member can reply from Margince through the account's link, within 24 hours of the last message from
  the customer; `connector.AllowChannelSend` decides. A refusal answers `422` with `business_reply_not_reader`,
  `business_reply_needs_human`, `business_reply_no_reply_right` (the owner did not let the bot reply),
  `business_reply_window_closed` or `business_reply_account_offline`. A forward kept under its source key answers
  `conversation_capture_only`, and so does a chat with a member's own confirmed account. An agent's staging check refuses it the same way.
- The account also asks a confirmed member who wrote what they forwarded. It asks in the thread,
  through the bot and the link's `business_connection_id`.
  `connector.AllowChannelSend` decides who may be asked; `ChatSenders.For` then needs a connected link that lets the bot reply. A refused credential is shown as needing a new connection.
- A reply from Margince shows to the customer as a message from the owner's account, with no bot name.
- An edit changes the text of the filed message. A delete in Telegram removes nothing on a company account, because
  every member of that team may delete there (`deleteChatMessage` in `capture/sinkchatchange.go`). That holds for a
  delete on both sides and for a message Telegram removes after a set time. On a member's own account, a delete that
  comes in before its message is noted. A copy that comes in after it is not filed.
- The owner can stop the bot in one chat, and Telegram stops sending it. A reported change puts the account back in
  approval; a link turned off shows as Disconnected (`businessStatusFor` in `capture/channelbusiness.go`).
- `DELETE /v1/channel-connections/telegram-business/{id}` archives the link. It holds no credential, so nothing is
  destroyed, and what it filed stays.
- A message from an erased customer is accepted and stores nothing.
- The limits of the bot hold here too: one reader per bot, private chats only, and no history from before the link.

### What the tests prove, and what needs a live account

The tests use the real routes, the real poller, the real ingest job and the real filing path. Only the Bot API is
a fake. They cover these cases:

- approval and the reader team, and changes to who reads;
- one thread on one contact, and a reply that comes in before the customer message;
- a refused reply, edits, and deletes;
- links that are off, and a link switched off between the poll and the filing;
- a message on a link the poller never read, and a bot disconnected and connected again;
- two accounts that use the same chat and message ids;
- a job that fails in the middle of its work, and then runs again in several workers at once.

These need a live Telegram Business account and a bot before you trust them:

- The bot shows in the Telegram Business settings of the account, and Business Mode is on for it in BotFather.
- The real shape of each business update, because the tests use the one the Bot API documents.
- Telegram sends the replies the owner types in the Telegram app to the bot.
- What Telegram does when an owner links the bot twice, or removes it while updates wait.

## Prepare a Business account

Before the account owner links the bot, enable its Business Mode in BotFather and connect the bot in Margince.
The owner links it under **Settings**, **Edit**, **Chat Automation** in the Telegram app, or under **Settings**,
**Telegram Business**, **Chatbots** in an older app. Telegram calls the current bot
capability **Secretary Mode** in its [bot features](https://core.telegram.org/bots/features#business-bots).
Follow the current [connected business bot rules](https://core.telegram.org/api/bots/connected-business-bots)
instead of using the rules for another Telegram Business feature.

The account owner chooses the chats the bot may see in Telegram. Grant reply permission if colleague author
questions must work. Margince does not grant itself that permission. An admin checks the selection,
approves the company account and chooses its reader team. Messages before approval are not kept or queued.
No Bot API history endpoint can recover them.

A business connection change Telegram reports returns the account to approval; a link turned off shows as Disconnected. The account's row warns when Telegram reports that the bot cannot reply to colleagues. **Disconnect** on the bot ends all its business links. Switching to another bot removes the old bot's
business links. Rotating the token of the same bot keeps its links. Check replies from the Telegram app, allowed-chat changes,
file notes and colleague questions using [the live procedure](qualify-business-messaging.md).

## Limits

- **No backfill, ever.** The Bot API has no history endpoint. Telegram keeps updates that no one has read
  for only about 24 hours, so there is nothing to page back through. The Telegram connector is not a
  `Backfiller`; capture starts when you connect.
- **Messages wait up to one dispatcher turn.** `telegram_poll_sweep` runs every `30s`, and queues one `telegram_poll`
  job for each live binding. Each job holds a long poll open for 25 seconds. A first poll asks once with no wait before
  that. The time limit of a `telegram_poll` job is `2m`, which must be more than both asks plus some time for the client.
- A poll that comes back *with* updates ends its job. So when many messages wait, they clear at one Bot API answer per
  turn. Telegram allows one reader per bot. The rule that keeps one job per bot is declared on the type of the job values
  (`TelegramPollArgs.InsertOpts`). So no code that adds a job can leave it out.
- **A short outage waits.** A poll that cannot reach Telegram waits `30s` and asks again, and a wait spends none of its
  three tries. The brief daily outage of Telegram passes this way. From `15m` after the job was queued, an outage spends
  the tries. So a long outage still ends the job, and the alert fires.
- **A block is a problem with the user.** Telegram answers `403` for "bot was blocked by the user", and for an account
  that is turned off. A staged delivery **stops at once**, and does not spend the retry ladder. The reason says that to
  try again or to reconnect the channel both change nothing.
- On its own path, Telegram reports the block as a `my_chat_member` update. That sets `blocked_at` on the channel
  identity of the contact, and from then on Margince does not offer the **Reply** button at all. When the user ends the
  block, that clears it. The `update_id` of the update sets the order, so two changes cannot apply in the wrong order.
- **Private chats only.** Margince refuses messages from group and `supergroup` chats before it stores any data.
  A bot in a group runs in the default privacy mode of Telegram, and would see only parts of the chat. A
  reply finds who gets it through the *private* chat of the sender. So a message filed from a group could
  never be answered where it started.
- **Margince names media; it does not get files.** The body carries the text or the `caption`. A message
  with no words reads as `[photo]` / `[document]` / `[attachment]`. To get the file itself is out of scope.
- **A reply goes to the whole chat.** So a channel delivery that goes out is staged on
  its own. It does not guess at how the capture provider keys its messages.

## Where the code lives

| | |
|---|---|
| The workspace binding: the order of connect, the write shape, the RBAC gate | `backend/internal/modules/capture/channelconn.go` |
| Rotate and disconnect (point in place, archive, delete the credential) | `backend/internal/modules/capture/channelconnedit.go` |
| The `/channel-connections` transport, and how it maps wire codes | `backend/internal/modules/capture/handlers_channel.go` |
| The reads and writes of the poller: due scan, poll target, cursor move, stop | `backend/internal/modules/capture/channelpoll.go` |
| How a send finds the bot, and the fence for a new token | `backend/internal/modules/capture/channelsend.go` |
| How a channel contact is created, and how it waits for an erase | `backend/internal/modules/capture/sinkchannel.go` |
| Where Margince meets the Bot API, the error values, the token shape check | `backend/internal/modules/capture/telegram/api.go`, `auth.go` |
| How an update turns into an activity, and how a block, or its end, is read | `backend/internal/modules/capture/telegram/normalize.go`, `membership.go` |
| The registered connector, and its `MessageSender` seam | `backend/internal/modules/capture/telegram/send.go` |
| Setup: the connect surface, the poll dispatcher and worker, the worker that takes messages in | `backend/internal/compose/channelconnect.go`, `telegrampoll.go`, `telegrampollscope.go`, `telegramingest.go` |
| Whether a contact can be reached (`blocked_at`), and the identity binding | `backend/internal/modules/contacts/channelidentity.go` |
| The reply and its rules: how it finds who gets it, the order of gates, staging | `backend/internal/modules/activities/channelsend.go` |
| The tables | `channel_connection`, `contact_channel_identity`, the channel rows of `erasure_suppression`, and the channel shape of `comms_outbound` |
| The REST contract | `backend/api/crm.yaml` (`/channel-connections*`, `/activities/{id}/send-message`) |
| Where jobs are declared | `backend/api/jobs.yaml` (`telegram_poll_sweep`, `telegram_poll`, `telegram_ingest`) |
| The **Telegram** card, its rows, the form to connect or replace, and the words for each status | `frontend/src/features/capture/connectors.telegramchannel.tsx`, `connectors.telegram.tsx`, `connectors.telegrambusiness.tsx`, `telegram-connect-form.tsx`, `frontend/src/lib/connector-status.ts` |
| The reply composer, and the **Reply** button on the timeline | `frontend/src/features/mail/compose.tsx`, `contacttransports.ts` |

## Where to go next

- To connect a mailbox in place of a bot (Gmail, IMAP, Graph, Calendar):
  [how-to/connect-a-mailbox.md](connect-a-mailbox.md).
- The consent model that the reply gate reads:
  [explanation/privacy-and-consent.md](../explanation/privacy-and-consent.md).
- Every flag and environment value, with the vault key:
  [reference/configuration.md](../reference/configuration.md).
