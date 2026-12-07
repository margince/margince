<!-- prose:plain -->
<!-- describes: frontend/src/features/capture/connectors.business.tsx frontend/src/features/capture/connectors.businesssetup.tsx frontend/src/features/capture/connectors.telegrambusiness.tsx frontend/src/features/capture/connectors.telegram.tsx frontend/src/features/capture/connectors.channelrows.tsx backend/internal/modules/capture/chathealth.go backend/internal/modules/capture/chatrotation.go backend/internal/modules/capture/chatretry.go frontend/src/features/capture/connectors.businesshealth.ts frontend/src/features/capture/connectors.telegramsetup.tsx backend/internal/modules/capture/channelbotsetup.go -->
# Fix business messaging

A saved business account needs provider setup and a running worker before messages reach **History**. Receiving an event and filing it are separate facts; neither proves that every message was sent to Margince.

### How do I find the webhook settings again?
<!-- opens: settings/integrations -->
To find a WhatsApp or Zalo account's webhook settings, open **Settings → Integrations** and choose **Setup guide** in the **…** menu on that account's row. For WhatsApp, copy **Callback URL** and press **Show verification token** to read the **Verify token** field. For Zalo, copy the webhook URL. Only an admin can do this. If the public address is missing, ask the admin to set it up before turning events on.
Also called: lost verification token, webhook URL, finish setup.

### Why does an account say Waiting for first message?
**Waiting for first message** means no accepted message has reached that account. Connecting an account in Settings, or replacing its credentials, checks them with Meta or Zalo, but does not prove that webhook events reach Margince. For Zalo, the check covers the app and the token pair, not the OA secret key.

Send a test customer message, as the row says. The row stops showing that line once the first message arrives. If it does not arrive, ask the admin to check the provider's events, account IDs, signing secret, public address and running worker. Check which step failed before connecting again.
Also called: connected but no WhatsApp messages, Zalo not receiving.

### Why does an account say Deliveries refused?
**Deliveries refused** means deliveries naming the account reach Margince, but Margince cannot check their signature with the saved secret. Margince turns them away and keeps nothing of them, and the row counts them since the first one. Most often the app secret of WhatsApp or the secret key of Zalo changed at the provider. Choose **Replace credentials** on the row, enter the current secret and send a test message. The count clears once a message is stored.

Anyone can send a delivery that names the account, so send a test message. If it arrives, the count clears and the refusals came from somewhere else. If it does not arrive and the count goes up, the saved secret is wrong.
Also called: signature did not match, wrong app secret, webhook refused.

### Why does an account say Capturing?
**Capturing** means a message reached the account. **Last message** on the row says when the newest one arrived. Check the customer conversation in **History** too.

A recent message does not prove that all earlier messages were filed. A quiet account does not prove an outage either. An admin checks **System health** for failed background work.
Also called: capture health, last message, last filed.

### Why does an account say Delayed?
**Delayed** means the newest message arrived more than two minutes ago and nothing has been filed for more than 10 minutes. Only then does the row also show **Last filed** with its date. Check **System health** that the background worker runs. Received messages wait until it does.
Also called: messages not filed, capture is late.

### Why does an account say Paused?
**Paused** means someone chose **Pause capture** in the row's **…** menu. New messages stay in the messaging app, and History stays. Choose **Resume capture** on the row, or in its **…** menu when the row's button is **Replace credentials**, to capture new messages again.
Also called: capture off, capture paused.

### Why does a Telegram Business account say Bot stopped?
**Bot stopped** means the company's Telegram bot is not reading messages, so nothing arrives from the account. The bot's row in **Settings → Integrations** says why it stopped. When it says **Not polling**, ask whoever runs Margince to check the background worker; the account starts again once the bot is read again. For any other cause, fix it, then choose **Replace token** on the bot's row or in its **…** menu. The account starts again once Margince checks the token.
Also called: Telegram Business paused, Telegram bot stopped, bot not reading.

### How do I replace expired credentials?
<!-- opens: settings/integrations -->
To renew WhatsApp or Zalo access, open the **…** menu on the account's row in **Settings → Integrations** and choose **Replace credentials**. When access expired, the row shows **Needs attention** and "Access expired. Replace credentials to renew it." On that row, and on one that shows **Deliveries refused**, **Replace credentials** is the row's own button. Enter new credentials for the same account and confirm.

Margince checks them with Meta or Zalo first; for Zalo that covers the app and the token pair, not the OA secret key. With a wrong key, events that reach Margince fail their signature check, and the account's row can show **Deliveries refused**. If the checked credentials are refused, Margince saves nothing, and the message says what to fix or to try again. Only a Zalo message that the refresh token may be used up can follow a finished save; try again with a new pair. The account, readers, conversation keys and WhatsApp verification token stay.

For Zalo, get a new access and refresh token pair together in **API Explorer**. A check that reached Zalo may have used up the refresh token. For WhatsApp, Meta keeps a subscription it accepted during the check. Then send a test message and check History again.
Also called: renew Zalo token, new WhatsApp credentials.

### How do I retry failed events?
<!-- opens: settings/integrations -->
To retry failed business messages, first fix the cause shown in **System health**, then choose **Retry failed events** in the **…** menu on the account's row. The menu offers it only while the account has failed work that Margince kept. A short message then says how many events were sent again. Margince queues retained failed events from the account's current capture period. **Pause capture** and then **Resume capture** starts a new period. While capture is paused, the menu offers no retry.

Retry cannot fetch a message the provider never sent to Margince. A Telegram Business retry selects only that account. A parent-bot retry skips business accounts waiting for approval or switched off.
Also called: retry WhatsApp capture, recover a failed Zalo job.

### Can Margince recover messages missed during an outage?
Margince can retry events it retained. Events that never reached Margince depend on the provider's remaining delivery retries. There is no chat-history import to fill a gap after those retries end. Tell the admin when the problem started and check those conversations in the provider app. Record missing customer information on the contact before using its History for your work.
Also called: missing chat messages, recover old messages, worker outage.

### How do I replace a Telegram bot?
Replacing the token of the same Telegram bot keeps its business links. Switching to a different bot removes the old bot's business links. Each owner must link the new bot in Telegram, and an admin must approve the account again. Messages before approval are not kept. Test the customer's message and the owner's reply from the Telegram app after approval.
Also called: new BotFather token, change Telegram bot, relink business account.

### How do I check the Telegram bot's setup?
<!-- opens: settings/integrations -->
To check the company's Telegram bot, an admin opens **Settings → Integrations** and chooses **Check setup** in the **…** menu on the **Telegram bot** row. Margince asks Telegram and changes nothing. It shows whether Telegram accepts the token, whether a webhook is set, how many updates wait at Telegram, and whether Business Mode is on. When the row shows **Sync error** because another program reads the bot, the check names that first, with the same fix as the row.

Telegram refuses Margince while a webhook is set or another program reads the same bot. The background worker tries to clear a webhook the next time Telegram refuses it. If a webhook comes back, another program sets it. If Telegram still refuses with no webhook set, another program reads the bot.

If more updates wait each time you check, more updates arrive than are read, or nothing reads the bot. Then check that the background worker runs and that no other program reads the bot. Only Telegram Business accounts need Business Mode. Each line that is not right says what to do, and **Check again** asks once more.
Also called: test the Telegram bot, Telegram bot health, Business Mode check.
