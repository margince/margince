# Video walkthrough: messaging accounts say what is stuck

`walkthrough.gif` (6 MB, 860 pixels wide, 0:53) is one continuous Playwright session against a
local `make dev` stack with `make seed-dev` data, played at 1.33 times the speed. Nothing is cut or
re-ordered. The dark strip at the bottom is a caption the recording script adds; everything above
it is the application. The times below are those of the recording, before the speed-up.

## How the stack was set up

- The API and worker are the binaries `make dev` builds from this branch.
- Telegram is a local fake of the Bot API, served over TLS on `api.telegram.org` through a hosts
  entry, with a throwaway certificate authority the API was started to trust. It answers `getMe`,
  `getWebhookInfo`, `deleteWebhook` and `getUpdates` like Telegram, so the real client, poller and
  setup check run unchanged.
- The bot was connected with `POST /v1/channel-connections`. Business accounts arrive as
  `business_connection` updates that the real poller collects.
- Two states have no fake to cause them, so the script writes them with SQL: the bot's status
  `error`, which the poller sets when another reader holds the bot, and old receipt and filing
  times in `capture_sync_state`.

## Timeline

| Time | What is on screen |
|---|---|
| 0:04 | **1** The Telegram bot row with its new **Check setup** button. |
| 0:08 | The check dialog: the token is accepted, a webhook is set, 37 updates wait, Business Mode is off. Each open line says what to do. |
| 0:14 | **2** The fake now answers as a fixed bot. **Check again** shows four done lines. |
| 0:20 | **3** Minh linked the bot. Margince stores the waiting account with its audit row, and keeps none of its messages until approval. The row says to approve before testing. |
| 0:28 | **4** Lan's newest message arrived 15 minutes ago and nothing was filed for 40: **Delayed**, and the row points at the background worker. |
| 0:36 | The script waits for the next poll, which collects Minh's link again with changed rights. |
| 0:46 | **5** Minh, approved before, waits again. The row says Telegram sent the link again and why. |
| 0:56 | **6** The bot shows **Sync error**, and its row names another reader and the fix. |
| 1:02 | Both Business accounts under the bot show **Paused** and say to fix the bot above. |
