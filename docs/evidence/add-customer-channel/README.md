# Video walkthrough: adding a customer channel step by step

`walkthrough.gif` (4.4 MB, 800 pixels wide, 1:02) is one continuous Playwright session against a
local `make dev` stack with `make seed-dev` data, played at 1.8 times the speed. Nothing is cut or
re-ordered. The dark strip at the bottom is a caption the recording script adds; everything above
it is the application. The times below are those of the recording, before the speed-up.

## How the stack was set up

- The API and worker are the binaries `make dev` builds from this branch.
- Telegram is a local fake, served over TLS on `api.telegram.org` through a hosts entry, with a
  throwaway certificate authority the API and worker were started to trust. The real Bot API client
  runs unchanged, and the worker polls the fake with `getUpdates`.
- The fake answers `getMe` with the Business Mode flag and `getWebhookInfo` with a webhook URL,
  both read from a file the script changes between scenes. The script adds updates to the fake's
  queue: a customer message, an account link, and a message to the linked account.
- No API answer of Margince is mocked. Each check, link, approval and filing on screen is the
  product's own answer.
- WhatsApp Business and Zalo OA are not in this recording. Their steps are covered by the unit
  suites `connectors.addchannel.business.test.tsx` and the stories in
  `connectors.addchannel.stories.tsx`.

## Timeline

| Time | What is on screen |
|---|---|
| 0:03 | **1** **Add customer channel** on Settings → Integrations → Messaging accounts. |
| 0:06 | How do customers reach you: four cards, each saying who reads and where staff reply. |
| 0:10 | **2** Telegram bot. **Next** is locked until a bot is connected. |
| 0:13 | The existing **Connect Telegram bot** dialog takes the token, and Telegram answers `getMe`. |
| 0:15 | The step reads **Bot @acme_sales_bot is connected**. |
| 0:18 | Checks: a webhook is set on the bot, so polling would fail, and **Next** is locked. |
| 0:22 | The webhook is removed at the fake; **Check again** clears the step and opens **Next**. |
| 0:25 | First message: **Listening…** |
| 0:28 | A customer sends `/start` to the bot. The worker polls it, and capture files it. |
| 0:45 | **Received … and filed**, with the capture outcome. **Done** opens. |
| 0:51 | **3** Telegram account. Before you start: the bot reads, a team exists, Business Mode is off. |
| 0:59 | Business Mode is turned on at the fake; **Check again** shows it on and opens **Next**. |
| 1:02 | Owner links the bot: the steps and the bot name, then **Listening…** |
| 1:15 | The fake delivers the link; the step reads **Link received: Lan Pham**. |
| 1:18 | The existing approve dialog, with the team that reads the account. |
| 1:21 | **Lan Pham is approved**, read by the chosen team. |
| 1:23 | First message: **Listening…** |
| 1:26 | A customer writes to the linked account. |
| 1:46 | **Received … and filed**, and **Done** opens. |
