<!-- prose:plain -->
<!-- describes: frontend/src/features/capture/connectors.business.tsx frontend/src/features/capture/connectors.businessrow.tsx frontend/src/features/capture/connectors.businessmedia.tsx frontend/src/features/capture/connectors.businesssetup.tsx frontend/src/features/capture/connectors.telegrambusiness.tsx frontend/src/features/capture/connectors.telegram.tsx frontend/src/features/capture/connectors.channelrows.tsx backend/internal/modules/capture/chathealth.go backend/internal/modules/capture/chatrotation.go backend/internal/modules/capture/chatretry.go frontend/src/features/capture/connectors.businesshealth.ts frontend/src/features/capture/connectors.telegramsetup.tsx backend/internal/modules/capture/channelbotsetup.go backend/internal/modules/capture/healthmessaging.go frontend/src/features/brief/home.system.tsx -->
# Fix business messaging

A saved business account needs provider setup and a running worker before messages reach **History**. Receiving an event and filing it are separate facts; neither proves that every message was sent to Margince.

### How do I find the webhook settings again?
<!-- opens: settings/integrations -->
To find a WhatsApp or Zalo account's webhook settings, open **Settings → Integrations → Messaging accounts** and choose **Setup guide** in the **…** menu on that account's row. A role that may add accounts gets **Add customer channel** again, at that account's connect step. It asks Meta or Zalo about the account at once, and its webhook step shows whether an event has arrived.

A row whose credentials were refused opens the plain settings steps instead, even for an admin, without the event check. For WhatsApp, copy **Callback URL** and press **Show verify token** to read the **Verify token** field. For Zalo, copy the webhook URL. Only an admin can do this.

If the public address is missing, ask the admin to set it up before turning events on.
Also called: lost verification token, webhook URL, finish setup.

### Why does an account say Waiting for first message?
**Waiting for first message** means no accepted event has reached that account. Connecting an account in Settings, or replacing its credentials, checks them with Meta or Zalo, but does not prove that webhook events reach Margince. For Zalo, the check covers the app and the token pair, not the OA secret key.

Send a test customer message, as the row says. The row stops showing that line once the first event arrives. If it does not arrive, ask the admin to check the provider's events, account IDs, signing secret, public address and running worker. Check which step failed before connecting again.
Also called: connected but no WhatsApp messages, Zalo not receiving.

### Why does an account say Deliveries refused?
**Deliveries refused** means deliveries naming the account reach Margince, but Margince cannot check their signature with the saved secret. Margince turns them away and keeps nothing of them, and the row counts the refusals it recorded since the first one. Most often the app secret of WhatsApp or the secret key of Zalo changed at the provider. If it did, choose **Replace credentials**, the row's own button, and enter the current secret. The count clears once a message from the account is stored, even if filing it fails later.

A count alone does not prove the saved secret wrong, because anyone can send a delivery that names the account. Send a test message. If it is stored, the count clears and deliveries work now, but that does not say where the earlier refusals came from.

If it does not arrive, a higher count still does not prove the secret wrong, because a delivery from somewhere else counts too. Check the provider's delivery result for the test message before you replace the secret.
Also called: signature did not match, wrong app secret, webhook refused.

### Why does an account say files could not be downloaded?
The row says how many photos and files in messages Margince could not download, and since when. The provider refused the file, sent a broken one or an empty one, or no longer had it. Margince may also have failed to reach it through every try. Each message was filed without its file, with a note beside it.

If you may read the last such message, the row links its record; open its **History** to see the message. Ask the customer to send the file again. The count goes back to zero once a later message keeps all its files.
Also called: missing photo, file not downloaded, failed downloads.

### Why does an account say Capturing?
**Capturing** means an event reached the account, and nothing on the row needs a fix. **Last event received** on the row says when the newest event arrived. That event may not be a message: a WhatsApp reaction moves the date too, and Margince files nothing for it. Check the customer conversation in **History** too.

A recent event does not prove that all earlier messages were filed. A quiet account does not prove an outage either. An admin checks **System health** for failed background work.
Also called: capture health, last event received, last event processed.

### Why does an account say Delayed?
**Delayed** means the newest event arrived more than two minutes ago and no event has been processed for more than 10 minutes. **Needs attention**, **Deliveries refused**, **Paused** and **Bot stopped** each show in place of **Delayed**. Check **System health** that the background worker runs. Received events wait until it does.

The same timing that sets **Delayed** also shows **Last event processed** with its date, if an earlier event was processed. So when no event was ever processed, the row shows **Delayed** with no processed date once the newest event is more than 10 minutes old.
Also called: messages not filed, capture is late.

### Why does an account say Paused?
**Paused** means someone chose **Pause capture** in the row's **…** menu. New messages stay in the messaging app, and History stays. A paused row still shows its **Last event received** date if an event was received. Choose **Resume capture** on the row, or in its **…** menu when the row's button is **Replace credentials**, to capture new messages again.
Also called: capture off, capture paused.

### Why does a Telegram Business account say Bot stopped?
**Bot stopped** means the company's Telegram bot is not reading messages, so nothing arrives from the account. When Telegram refused the bot's token, or another program reads the bot, the account's row says so. The bot's row in **Settings → Integrations → Messaging accounts** says why it stopped, and **Check setup** in the account's **…** menu checks the bot.

When it says Margince has not read the bot's messages, ask your administrator to check the background worker. The account starts again once the bot is read again. For any other cause, fix it, then choose **Replace token** on the bot's row or in its **…** menu. The account starts again once Margince checks the token.
Also called: Telegram Business paused, Telegram bot stopped, bot not reading.

### What does System health say about messaging accounts?
<!-- opens: settings/system-health -->
**System health** lists each kind of messaging account problem an admin must fix, with how many accounts have it. An account counts once, under the cause its row shows:
- **Messaging accounts whose credentials the provider refused**: the provider refused the saved token or credentials. Choose **Replace credentials** on the account's row, or **Replace token** on a Telegram bot's row; **Retry failed events** cannot fix this. A WhatsApp number whose **Meta access ended** counts here too; choose **Connect with Meta again** on its row.
- **Messaging accounts that stopped receiving messages**: the account stopped, for example because another program reads the Telegram bot.
- **Messaging accounts missing a permission they need**: the provider, or a role in Margince, refused a permission the account needs. For WhatsApp that is often `whatsapp_business_messaging` for questions to colleagues; grant it in the provider's app settings.
- **Messaging accounts whose deliveries fail the signature check**: see **Deliveries refused** above.
- **Messaging accounts with unfiled messages**: some events reached Margince and failed after their retries, or a question to a colleague could not be sent. Choose **Retry failed events** on the account's row. A paused account is not counted here, because it offers no retry.
- **Messaging accounts waiting for an admin’s approval**.
- **Telegram bots that stopped checking for messages**: the bot has not checked for messages for a while, which most often means the background worker stopped.
- **WhatsApp numbers whose Meta access ends soon**: Meta ends the number's access within two weeks, and it works until then. Choose **Connect with Meta again** on its row; see [What if Meta ends a number's access?](connecting-whatsapp-and-zalo.md#what-if-meta-ends-a-numbers-access).

Each one's button, **Open Messaging accounts**, opens **Settings → Integrations → Messaging accounts**. The account's row there says why and what fixes it. Once fixed, the warning goes at the next check.

New credentials or a new bot token end a refused credential and a missing permission at once. A **Check setup** the provider accepts ends a refused credential too. On a WhatsApp number it also ends a missing permission; on a Telegram bot or a Zalo OA it does not. A missing permission also ends once the account files a message again. It stays while a question to a colleague still fails on it. A Telegram bot whose token is refused counts once, not once more for each business chat it serves.

On **Home**, the **System** card names a workspace account's channel, such as WhatsApp or Zalo OA, and the cause above. Its **Fix** opens **Messaging accounts** at that account's row. For a reader who may not change messaging accounts, it opens **System health** instead. An account you connected yourself shows once: as your own capture issue while its capture also fails, and its **Fix** then opens **Settings → Connections**.
Also called: messaging health, chat account warning, System health messaging.

### How do I replace expired credentials?
<!-- opens: settings/integrations -->
To renew WhatsApp or Zalo access, open the **…** menu on the account's row in **Settings → Integrations → Messaging accounts** and choose **Replace credentials**. When access needs renewing, the row shows **Needs attention** and says why, such as "Meta refused this number’s access token" for WhatsApp. On that row, **Replace credentials** is the row's own button. A WhatsApp row moves there when **Check setup** finds that Meta refuses the token. A later check that finds it accepted clears that reason, unless the account changed while Meta checked; then check again. Enter new credentials for the same account and confirm.

On a row that shows **Deliveries refused**, **Replace credentials** is the row's own button too. Use it there only when the WhatsApp app secret or the Zalo OA secret key changed at the provider. A count of refused deliveries alone does not prove the saved secret wrong.

Margince checks them with Meta or Zalo first; for Zalo that covers the app and the token pair, not the OA secret key. With a wrong key, events that reach Margince fail their signature check, and the account's row can show **Deliveries refused**. If the checked credentials are refused, Margince saves nothing, and the message says what to fix or to try again. Only a Zalo message that the refresh token may be used up can follow a finished save; try again with a new pair. The account, readers, conversation keys and WhatsApp verification token stay.

For Zalo, get a new access and refresh token pair together in **API Explorer**. A check that reached Zalo may have used up the refresh token. For WhatsApp, Meta keeps a subscription it accepted during the check. Then send a test message and check History again.
Also called: renew Zalo token, new WhatsApp credentials.

### How do I see whether Zalo renews the tokens?
<!-- opens: settings/integrations -->
Margince renews a Zalo account's token pair by itself once the access token expires within 6 hours. A connected Zalo row in **Settings → Integrations → Messaging accounts** says when the token renews next and when it was last renewed.

When the last renewal failed, the row says why and what to do next:
- Zalo refused to renew the access token. The row shows **Needs attention**; choose **Replace credentials** and enter a new token pair.
- Zalo renewed the tokens, but Margince could not keep the new pair. Choose **Replace credentials** and enter a new token pair.
- Zalo did not answer, or asked Margince to wait. Margince tries again every half hour; nothing is needed from you.
- The renewal failed before Zalo renewed the tokens, so they still work. Margince tries again every half hour. If the message stays, ask whoever runs Margince to check the server log.

To check now, an admin chooses **Check setup** in the **…** menu on a connected Zalo row. Margince renews the token pair at once and asks Zalo which account it opens. A pair renewed in the last 10 minutes is not renewed again; Margince checks it as it is. If Zalo refuses the tokens, the row then shows **Needs attention**, and the check says to choose **Replace credentials**. If a renewal is already running, check again in a minute.

The row also counts the sets of colleague forwards on this account. One count is the sets that wait for the colleague to name the customer. The other is the sets Margince can no longer ask about.

Zalo allows a question for 48 hours only, and it may refuse the question. The colleague can still file those by hand until they are deleted after 7 days. See [Your chat accounts](chat-accounts.md).
Also called: Zalo token renewal, Zalo check setup, colleague forwards waiting.

### How do I retry failed events?
<!-- opens: settings/integrations -->
To retry failed business messages, first fix the cause shown in **System health**, then choose **Retry failed events** in the **…** menu on the account's row. The menu offers it only to a role that may change messaging accounts, and only on these rows:
- the **Telegram bot** row while it shows **Capturing** or **Needs attention**, but not while another program reads the bot;
- a Telegram Business row that is approved and not **Disconnected**, while its capture is on and Margince has failed work on record for it. An account in **Waiting for approval** has no retry;
- a WhatsApp or Zalo row that is connected or needs reconnect, while its capture is on and it has failed work on record. A **Disconnected** row or one in any other state has no retry.

A WhatsApp, Zalo or Telegram Business row with failed work shows **Needs attention**. Margince tries each message up to five times over a few minutes. It tries a question to a colleague up to eight times over about two hours. Until those tries end, the row keeps its state, says Margince is trying again and offers no retry, and System health does not count it. Then the row shows **Needs attention** and asks for **Retry failed events**. A refused credential or permission shows **Needs attention** at once, because trying again cannot fix it.

When the provider refused the saved credentials, choose **Replace credentials** first. A Telegram Business account uses its bot's token, so choose **Replace token** on the bot's row instead. The row still offers retry while failed work is on record; choose it once the new credentials or token are saved.

A connected **Telegram bot** row whose own messages could not be filed shows **Needs attention** too, and says to choose **Retry failed events**. A linked Telegram Business account's failed work shows on that account's row, so the bot row can still show **Capturing** and offer retry.

Retry takes only events that failed since capture last resumed. So retry before you pause an account. A line on that row then says how many events were queued again. That may be none, when the problem on record held no event back.

Margince queues retained failed events from the account's current capture period. **Pause capture** and then **Resume capture** starts a new period. While capture is paused, the menu offers no retry. A row with failed work then says those events cannot be filed again, unless it first says how to reconnect. After **Resume capture**, **Retry failed events** still sends again colleague questions with no answer yet.

Retry cannot fetch a message the provider never sent to Margince. A Telegram Business retry selects only that account. A parent-bot retry skips business accounts waiting for approval or switched off.
Also called: retry WhatsApp capture, recover a failed Zalo job.

### Can Margince recover messages missed during an outage?
Margince can retry events it retained. Events that never reached Margince depend on the provider's remaining delivery retries. There is no chat-history import to fill a gap after those retries end. Tell the admin when the problem started and check those conversations in the provider app. Record missing customer information on the contact before using its History for your work.
Also called: missing chat messages, recover old messages, worker outage.

### Why does a Dispact bot say Needs attention?
When the service refuses a team chat bot's token, Margince stops reading it. Its row in **Settings → Integrations → Messaging accounts** says so. Create a new token in the service, then choose **Replace token** on the row.
Also called: Dispact token refused, chat bot stopped.

### How do I replace a Telegram bot?
Replacing the token of the same Telegram bot keeps its business links. Switching to a different bot removes the old bot's business links. Each owner must link the new bot in Telegram, and an admin must approve the account again. Messages before approval are not kept. Test the customer's message and the owner's reply from the Telegram app after approval.
Also called: new BotFather token, change Telegram bot, relink business account.

### How do I check the Telegram bot's setup?
<!-- opens: settings/integrations -->
To check the company's Telegram bot, an admin opens **Settings → Integrations → Messaging accounts** and chooses **Check setup** in the **…** menu on the **Telegram bot** row. Margince asks Telegram and clears no webhook or waiting update. When Telegram accepts the token, a refused token ends, and a bot stopped by that refusal checks for messages again. It shows whether Telegram accepts the token, whether a webhook is set, how many updates wait at Telegram, and whether Business Mode is on. When the row shows **Needs attention** because another program reads the bot, the check names that first, with the same fix as the row.

**Check setup** on a Telegram Business account's row runs the same check of its bot. **Setup guide** there opens **Add customer channel** at the Telegram Business steps, which check the bot first. A role that may not add and change channels gets the owner's steps in Telegram instead, with no bot check.

Telegram refuses Margince while a webhook is set or another program reads the same bot. The background worker tries to clear a webhook the next time Telegram refuses it. If a webhook comes back, another program sets it. If Telegram still refuses with no webhook set, another program reads the bot.

If more updates wait each time you check, more updates arrive than are read, or nothing reads the bot. Then check that the background worker runs and that no other program reads the bot. Only Telegram Business accounts need Business Mode. Each line that is not right says what to do, and **Check again** asks once more.
Also called: test the Telegram bot, Telegram bot health, Business Mode check.
