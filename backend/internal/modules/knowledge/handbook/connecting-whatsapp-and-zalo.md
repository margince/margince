<!-- prose:plain -->
<!-- describes: frontend/src/features/capture/connectors.business.tsx frontend/src/features/capture/connectors.businessmedia.tsx frontend/src/features/capture/connectors.channelrows.tsx frontend/src/features/settings/whatsappsignupapp.tsx frontend/src/features/capture/connectors.businessdialogs.tsx frontend/src/features/capture/connectors.businesssetup.tsx frontend/src/features/capture/connectors.whatsappsetup.tsx frontend/src/features/capture/connectors.whatsappsignup.tsx frontend/src/features/capture/connectors.addchannel.tsx frontend/src/features/capture/connectors.addchannel.telegram.tsx frontend/src/features/capture/connectors.addchannel.account.tsx frontend/src/features/capture/connectors.addchannel.before.tsx frontend/src/features/capture/connectors.addchannel.business.tsx frontend/src/features/capture/connectors.addchannel.firstmessage.tsx frontend/src/features/capture/connectors.addchannel.whatsapp.tsx frontend/src/features/capture/connectors.addchannel.model.ts frontend/src/features/capture/connectors.addchannel.address.ts backend/internal/modules/capture/setupmarks.go frontend/src/features/capture/connectors.addchannel.parts.tsx backend/internal/modules/capture/whatsappsignup.go backend/internal/compose/whatsappsignup.go backend/internal/compose/whatsappsignup/outcome.go backend/internal/modules/contacts/channelphone.go backend/internal/modules/contacts/ensurechanneladopt.go backend/internal/modules/capture/channelwhatsapp.go backend/internal/modules/capture/channelzalo.go backend/internal/modules/capture/chatseat.go backend/internal/modules/capture/chatchange.go frontend/src/features/capture/connectors.botentity.tsx frontend/src/features/mail/scheduledsends.row.tsx backend/internal/modules/activities/channelheld.go frontend/src/features/capture/connectors.conversationhandling.tsx backend/internal/compose/inquiries/chatrouting.go backend/internal/modules/activities/businessreply.go backend/internal/shared/ports/connector/captureonly.go frontend/src/features/mail/compose.reply.tsx frontend/src/features/capture/connectors.zalodomain.tsx backend/internal/modules/capture/zalodomain.go frontend/src/components/oauth-app-steps.tsx frontend/src/components/meta-app-check.tsx frontend/src/features/capture/connectors.whatsappreconnect.tsx backend/internal/modules/capture/whatsapptokenexpiry.go -->
# Connecting WhatsApp and Zalo

WhatsApp Business and Zalo OA accounts capture customer conversations in **History**. Staff answer from Margince or in the provider's app. An administrator connects each company account and chooses its reader team. Several accounts can be connected, with separate threads for each account.

### How do I add a customer channel step by step?
<!-- opens: settings/integrations -->
To add a customer channel step by step, open **Settings → Integrations → Messaging accounts** and choose **Add customer channel** next to **Customer messaging**. Pick how customers reach you: **Telegram bot**, **Telegram Business**, **WhatsApp Business** or **Zalo Official Account**. Each choice says who reads the messages and where staff reply. A channel that Margince cannot connect here says so, for example **Zalo is not available on this installation**. The company has one bot, so once it is set up, **Telegram bot** is off and says "The Telegram bot is already set up."

Under the button, each channel has a card of its own: **Telegram**, **WhatsApp Business** and **Zalo Official Account**. Each account is a row on its card. A channel with nothing connected shows a row marked **Not set up**, unless it is not available on this installation. For a role that may both connect and change messaging accounts, its **Set up** button opens the same steps at that channel. A role that may only connect gets the Telegram bot's own token form instead.

When **Set up** cannot be used yet, the row says why, such as "Set up the Telegram bot first." Only a role that may both connect and change messaging accounts sees that reason. A row marked **Not available** says "Not turned on for this installation. Ask your system operator." Ask whoever runs Margince to turn messaging channels on.

If your role may not change messaging accounts, the **Telegram** card still shows the **Telegram bot** row. Only its **Telegram Business accounts** group says "Only a role that may change messaging accounts sees them." The **WhatsApp Business** and **Zalo Official Account** cards show that line in place of their rows.

Each step says what to do and shows what Margince checked. Where a step has a check, **Next** stays off until the check passes, and the text under it says what is missing. The webhook step does not hold **Next**. Its last line waits for a check of the URL and is ticked, with the time, once that check reaches Margince.

- **Telegram bot**: paste the BotFather token, then Telegram is asked whether the bot can read messages.
- **Telegram Business**: the company bot must be connected, read messages and allow Business Mode, and a team must exist. Then the owner follows the numbered steps in Telegram, and **Copy** beside the bot name copies the name they enter. You approve the account with the team that reads it. Until you approve it, Margince keeps none of its messages. For a first approval, the dialog says before you confirm that the account starts **Held**. An account linked again keeps its earlier team and who reads it.
- **WhatsApp Business**: enter the details by hand, then paste the webhook values into Meta. **Connect with Meta** needs no webhook values; see below.
- **Zalo Official Account**: work in the order Zalo sets. Create the app and confirm the domain Margince shows. Then save the webhook URL in Zalo, turn on its events and copy the OA secret key Zalo then shows. Get the tokens in **API Explorer** last, and enter all the values.

Where a step has links, one opens the page for the step, such as **Open Zalo API Explorer**. The other opens the provider's own help for it.

The last step asks you to send a test message and waits for it. Once Margince has filed it, the step shows when it arrived and that it was filed. **Done** then closes the steps and confirms that the channel is set up and captures new messages. If the message arrived but was not filed, the step says why. For the Telegram bot, only a role that can read capture activity sees the test message arrive here. Without it, **Done** is on without that confirmation, and you check that contact's **History** yourself.

For **WhatsApp Business** and **Zalo Official Account**, the step then adds the line **Reply from the app**. Reply to the test message in the WhatsApp Business app or in OA Admin chat. Once the provider sends the reply back and Margince files it, the line shows when you sent it. Any reply from the app on that number or OA ticks the line, not only a reply to the test message. If a new message arrives but no reply is filed yet, the line says so, and why if the message was not filed. If nothing new arrives 3 minutes after the line appears, it says what to turn on.

For WhatsApp, the Meta app's webhook needs the field `smb_message_echoes` on; for Zalo, the webhook needs the events for messages the OA sends. A reply that comes later still ticks the line. **Done** does not wait for the reply, because a number that is not in the WhatsApp Business app has no app to reply from. Without that field or those events on, replies staff send from the app are missing from **History**. Skipping the test reply does not change this.

**Connect with Meta** leaves Margince for the Meta login. When you come back, the steps open again on the **WhatsApp Business** card, where you pick the number. They then skip the webhook step and go on to the test message.

If you close the steps before you pick, opening them again shows the numbers again. **Cancel** leaves the pick and goes back to the ways to connect. Margince holds a Meta login for 10 minutes. After that the step says so and shows **Connect with Meta** to log in again.

For every channel, the page address keeps your place in the steps, so they open where they were when you load the page again. If you close them before **Done**, choose **Add customer channel** again. The steps open on the step you closed them on. If the account you connected or picked, or the bot, is gone, they go back to the step that sets it up. Another channel starts at its first step.
Also called: add customer channel, set up a customer chat, connect a messaging account.

### What is the Meta app for WhatsApp?
<!-- opens: settings/integrations -->
The **Meta app for WhatsApp** is the one Meta app that **Connect with Meta** logs a business in with. It is a row on the **WhatsApp Business** card, under the numbers, and it is optional. A number you enter by hand with **Enter details** uses its own access token and app secret. So it captures without this app, and **Not set up** on the row is no problem.

Set it up when businesses should connect a number by logging in to Meta, with no ID, token or webhook to copy. Whoever runs Margince registers the app in Meta and enters its **App ID**, **App secret** and **Configuration ID**, the words the Meta App Dashboard uses. **Set up Meta app** opens a panel that lists each step in the order Meta asks for it:

1. **Before you start**: Meta must approve the app's business as a Tech Provider and in App Review. Until Meta approves, only users with a role on the app can test **Connect with Meta**.
2. **Create the app**: the app type **Business** and the use case **Connect with customers through WhatsApp**.
3. **Turn on the login settings**: **Client OAuth login**, **Web OAuth login** and **Use Strict Mode for redirect URIs**. Add the address marked **Connect with Meta return** to **Valid OAuth Redirect URIs**.
4. **Create the configuration from a template**: the template **WhatsApp Embedded Signup Configuration With 60 Expiration Token**. A **General** configuration does not work, and its type cannot be changed later. The token it gives a business lasts 60 days.
5. **Subscribe the webhook fields**: `messages`, and `smb_message_echoes` for numbers that stay in the WhatsApp Business app.
6. **Paste the app’s IDs and secret**: the **App ID**, **App secret** and **Configuration ID**. Then choose **Save Meta app**.
7. **Check the app with Meta**: runs once the app is saved. The panel stays open to show it.

The check asks Meta and shows one line for each answer:

- **App ID and App secret belong together**, with the app's name as Meta shows it. If the line says the App secret does not belong to this App ID, copy both values from one app and save again.
- **Webhook field: messages**. When it is missing, no customer message reaches Margince.
- **Webhook field: smb_message_echoes**. When it is missing, the line is a warning: only numbers in the WhatsApp Business app need it, for replies typed in the app.
- **Configuration ID and return address**: Meta does not let these be read, so they are checked when the first business connects.

If Meta does not answer, the app is still saved and the lines say **Not run**: check again in a minute. To check a saved app later, choose **Check Meta app** in the row's **…** menu. Once all three values are saved, **Connect with Meta** shows in **Add customer channel**.

Removing the app does not disconnect a number. Numbers already connected keep their own copy of the secret and keep receiving; only new connections through Meta stop.
Also called: Meta app, WhatsApp login app, what is the Meta app row, Check Meta app.

### How do I connect WhatsApp with Meta?
<!-- opens: settings/integrations -->
To connect a WhatsApp number through Meta, open **Settings → Integrations → Messaging accounts** and choose **Add customer channel**, then **WhatsApp Business** and **Connect with Meta**. On a **WhatsApp Business** card with no number yet, **Set up** on the **WhatsApp number** row opens the same steps. Choose the kind of number, then choose **Continue to Meta**. Nothing is chosen at first, so **Continue to Meta** stays off until you choose:

- **A number for the Cloud API**: a new number, or one not in use in any WhatsApp app. If the number is in WhatsApp on a phone, WhatsApp stops working there.
- **A number in the WhatsApp Business app**: best for a company number. It keeps working in the app, and you scan a code from Meta in the app to connect it. The normal WhatsApp app cannot do this, so move the number to WhatsApp Business first. While the number is connected, new chats on it are filed in Margince, private ones too. Older chats are not imported.

The dialog warns about the kind you chose. **Which number is safe to connect** opens the next answer.

Log in to Meta and pick the business and its number in the Meta window. Back in Margince, the steps open again: pick the number and its reader team and choose **Connect number**. The steps then go on to the test message.

Margince keeps the Meta token sealed and tells Meta to send the account's messages to this Margince. For a number new to the Cloud API, Margince also makes its two-step PIN and registers the number. A number that stays in the WhatsApp Business app gets no PIN and is not registered again. The same holds for a number Meta already lists on the Cloud API.

You type no ID, token or PIN, and there is no webhook to paste. If Meta refuses a step, nothing stays connected and the message says what to fix. The pick expires after 10 minutes; start again from **Connect with Meta**.

When **Connect with Meta** stops before you pick a number, the step says why and what to do:

- You canceled the Meta login, or Meta stopped it: start **Connect with Meta** again and finish every step in the Meta window. If Meta said the app cannot onboard customers, the business that owns the Meta app must first onboard as a Tech Provider with Meta. Until then the login stops at that screen for every business. Whoever runs Margince finds the error from Meta in the server log.
- You left before the end: start again and finish every step in the Meta window.
- The login did not give Margince a WhatsApp Business Account. This happens when Meta says you have linked before and you choose **Continue**. Start again, choose **Edit Settings** on that screen, then pick the WhatsApp account and allow access to it.
- Connecting took longer than 10 minutes, or Margince could not check the return from Meta: start again. If Meta asks you to create a business account or confirm a number, have that ready first.
- Margince could not match the return from Meta to this browser. Meta came back to another browser, you started again since, or the browser does not keep site data. Let it keep data for Margince, start once, and finish in the same browser.
- The Meta login code ran out or was used once already: start again and finish without loading the page again.
- Meta refused for another reason, often a wrong app secret or return address in the **Meta app for WhatsApp**. Starting again most likely fails the same way. Whoever runs Margince finds the reason from Meta in the server log and fixes the cause.
- Meta could not be reached: start again in a minute.
- The **Meta app for WhatsApp** row is no longer set up: enter its configuration ID there, then start again.
- Your role or your read-only seat may not connect channels: ask an admin.
- Margince could not finish: start again. If it stops again, whoever runs Margince finds the cause in the server log.

**Connect with Meta** shows once the **Meta app for WhatsApp** row has its app ID, app secret and configuration ID. That row sits in the **WhatsApp Business** card, under the numbers. Whoever runs Margince sets up that one app; each business keeps its own WhatsApp account.
Also called: connect WhatsApp through Meta, WhatsApp onboarding.

### Which number should I connect with Meta?
<!-- opens: settings/integrations -->
Choose the kind that matches where the number is in use today:

- A number with no WhatsApp on it, or one only on the Cloud API: choose **A number for the Cloud API**. Margince registers it with Meta.
- The company number in the WhatsApp Business app: choose **A number in the WhatsApp Business app**. Staff keep using the app on the phone, and Margince files its chats too.
- A number in the normal WhatsApp app: first move it to the WhatsApp Business app on the phone. Then connect it as a Business app number. The normal app cannot stay in use beside Margince.

Never choose **A number for the Cloud API** for a number still in use in WhatsApp on a phone: WhatsApp stops working on that phone.

While a Business app number is connected, every new chat on it is filed in Margince, private chats too. Connect a number used only for work. Meta may offer to share older chats when you scan its code. Margince does not import them, so **History** starts with the first message after you connect.
Also called: which WhatsApp number to use, Coexistence or Cloud API, keep WhatsApp Business app.

### What if Meta ends a number's access?
<!-- opens: settings/integrations -->
Meta ends the access of a number connected with **Connect with Meta** on a day Meta sets, usually 60 days later. When Meta names that day, the number's row shows **Meta access until** and the day. The row shows **Meta access ends soon** 14 days before the day, and gets the button **Connect with Meta again**. A role that may not connect channels gets no button, and the row says to ask an admin. **System health** and **Home** list the number as well.

To keep the number working, choose **Connect with Meta again** before the day. The dialog chooses the kind the number was last connected with through Meta. For a number connected before Margince kept its kind, choose the same kind as the first time. Then log in to Meta.

In the Meta window, pick the same business and number. Back in Margince, the number is marked **Connected** in the list. Choose **Connect number**: Margince renews the number you have, and no second row appears. Its reader team, its messages and its settings stay, so you pick no team. **Connect with Meta again** does not renew a number entered by hand or one connected through another Meta app. The list says so and you cannot pick it; **Replace credentials** on its row changes its token.

If the day passes, the row shows **Meta access ended**. New text messages still arrive, but replies, files in messages and **Check setup** fail until you connect with Meta again.

A number entered by hand with **Enter details** has no such day and never shows this. After **Replace credentials**, the row shows no day either. Margince does not track when a pasted token ends, so paste a system-user token that does not end.

Also called: 60-day token, WhatsApp access expires, reconnect WhatsApp, renew Meta access.

### How do I connect WhatsApp Business by hand?
<!-- opens: settings/integrations -->
To connect WhatsApp Business by hand, open **Settings → Integrations → Messaging accounts** and choose **Add customer channel**, then **WhatsApp Business**. **Set up** on the **WhatsApp number** row opens the same steps. The first step lists where each value is in Meta, in the order Meta sets. When **Connect with Meta** is on offer, these steps are folded under **Where to find each detail in Meta**.

1. In the **Meta App Dashboard**, add the WhatsApp use case to an app of your business.
2. Copy the WhatsApp Business Account ID. In the app, open **Use cases**, **Customize**, then **Step 1. Try it out**; Meta shows it as **Messaging account ID**. It is not the Phone Number ID or the App ID. In the older layout, open the app's WhatsApp **API Setup** page instead.
3. In **Business settings**, open **System users** and add an admin. Give it the app, then choose **Generate token** with **Never** and the permissions `whatsapp_business_management` and `whatsapp_business_messaging`. The token on **Step 1. Try it out**, or on **API Setup** in the older layout, expires within a day.
4. Copy the app secret from **App settings → Basic**.
5. Choose **Enter details**, enter the three values and choose **Find numbers**. Pick the number and a reader team, then choose **Verify and connect**.

Margince asks Meta whether the number is in the account and whether the app gets the account's messages. Meta also checks that the access token and the app secret belong to the same app. Each answer shows as a ticked line. If Meta refuses a step, nothing is connected and the message says what to fix.

On the next step, paste the **Callback URL** and **Verify token** into Meta. Choose **Verify and save** there and turn on incoming messages. With the test number from Meta, a message from any phone reaches Margince, and a reply reaches only the phones on its recipient list. Once a check with the **Verify token** reaches Margince, the step shows a ticked line with its time.

If you load the page again during this step, choose **Show verify token** to see the token again. An admin can choose **Check setup** in the account's **…** menu. It asks Meta again and never disconnects the number. If Meta refuses the access token, the row shows **Needs attention** until you replace credentials or Meta accepts the token in a later check. That clears it even when another step of the check fails. If the account is set to send its messages to another address, such as another Margince installation, the check says so.

**Check setup** also says how Meta serves the number. **Cloud API** means Meta lists the number on the Cloud API. **Coexistence** is a number that stays in use in the WhatsApp Business app. If it shows **neither the Cloud API nor Coexistence**, no message of the number reaches Margince yet. Register the number for the Cloud API in WhatsApp Manager, then check again. To have **Connect with Meta** register it, disconnect the number first, then connect it with **Connect with Meta**.

For a **Coexistence** number, **Check setup** also asks Meta whether the Meta app's webhook includes the field `smb_message_echoes`. Without it, replies staff type in the WhatsApp Business app never reach Margince, so the check fails and names the field. Ask the Meta app admin to turn it on, then check again. A **Cloud API** number has no app to type replies in, so its check does not ask. **Close** ends the setup steps.

To return to them, choose **Setup guide** in the account's **…** menu. It opens these steps again at the connect step and asks Meta about the number at once. A webhook Meta checked in the last 24 hours shows as done, and **Enter the webhook in Meta again** shows its values. The step to choose the messages to receive stays in view, as the check by Meta does not cover it. Select **Show verify token** when you need the token again.
Also called: connect a company number, WhatsApp Coexistence.

### How do I connect a Zalo OA?
<!-- opens: settings/integrations -->
To connect a Zalo OA, choose **Add customer channel**, then **Zalo Official Account**. On a **Zalo Official Account** card with no OA yet, **Set up** on the **Official Account** row opens the same steps. The steps follow the order Zalo sets:

1. **Zalo app**: create an app in **Zalo for Developers** and link the OA. Copy the App ID and app secret key. Under **Official Account API**, turn on the groups for OA details, messages and **Quản lý người dùng**. Wait for Zalo to approve them. Add the domain Margince shows under **Domain verification** and choose the HTML file. In Margince, choose **Enter Zalo’s file**, paste its name and save, then choose **Verify** in Zalo.
2. **Webhook**: save the webhook URL on the app's **Webhook** page. Search the events for `user_send`, then for `oa_send`, and turn on every one you find. Zalo has one event per kind of message, so with photo or file events off, those never reach Margince. Zalo then shows the OA secret key. Saving the URL sends a check. Once a check of the URL reaches Margince, the step shows a ticked line with its time.
3. **Connect**: in **API Explorer**, choose the app, **Version 4** and **OA Access Token**, pick the OA and allow access. Copy the OA ID as well: OA Admin shows it in the OA information. The OA administrator must allow it. Then choose **Enter values**, enter the values and pick the reader team.

Margince checks the tokens with Zalo before it saves them. In **Add customer channel**, one ticked line shows that Zalo accepted the tokens. A second names the OA they open, as Zalo shows it, or gives its OA ID when Zalo shows no name. Check that it is the right one.

If the tokens belong to another OA, or Zalo refuses them, nothing is saved and the message says what to fix. After a message that the tokens belong to another OA, connect with a new pair, because Zalo may have used up the refresh token. If Zalo may have used up the refresh token, the save may have finished: open the page again before you connect with a new pair. A message that the OA is already connected does not use up the tokens, but an earlier connect of this OA may have.

**Setup guide** in the account's **…** menu opens these steps again at the connect step and asks Zalo about the OA at once. The webhook step, with its URL and events, is one step back. Other tools must not use the same refresh token, because each renewal uses it up. Margince checks the secret key only when a signed message arrives, so send the test message.
Also called: connect Zalo OA, Zalo customer chat.

### How do I check that setup worked?
To check a business account, send a test message from a separate customer phone. For a WhatsApp Coexistence number or a Zalo OA, also reply in the provider's app. Open that customer's **History** and check that each message you sent appears once.

For a Zalo OA, also send a photo and a file each way. The test message steps pass on text alone, so they cannot tell that a photo or file event is off. Each file should show under its message, as the next answers describe. Keep the OA connected while you test. Zalo does not send a message again if it arrived while the OA was disconnected, so that message is never filed.

Repeat with a customer already in Margince. **Waiting for first message** means no message has arrived, and the row says how to send a test message. **Capturing** means an event reached Margince, not that every message did. The row then shows **Last event received** with its date. That event may be a WhatsApp reaction, which Margince does not file, so check **History** for the message itself. Check with teammates inside and outside the reader team too.

**Deliveries refused** means events naming the account arrive, but Margince cannot check them with its saved secret. If the WhatsApp app secret or the Zalo OA secret key changed at the provider, choose **Replace credentials** on that account's row. Anyone can send such an event, so a count alone does not prove the setup is wrong.

When a photo or file in a message could not be downloaded, the account's row counts those files and says since when. The message was filed without the file. If you may read that message, the row also links the record of the last one, so you can open its **History**.

The count goes back to zero when a later message keeps all its files. A file left out because it is too large, or one too many, is not counted and does not set the count back to zero. If Meta refuses the account's access instead, the message is not filed and nothing is counted.
Also called: test WhatsApp capture, check Zalo setup, failed downloads.

### Who can read the messages?
Business accounts start **Held**, so only their reader team reads the messages; one connected again keeps its setting. A colleague outside that team may still see the contact and its phone numbers. **Shared** makes future messages follow the contact's sharing and needs the company's opt-in. Messages held before the change stay held. A reader-team handover also changes who may read held messages captured through that account.
Also called: who sees WhatsApp chats, Zalo privacy, held messages.

### How do I change the reader team?
<!-- opens: settings/integrations -->
To change a business account's reader team, open **Settings → Integrations → Messaging accounts**, find the account's row and choose **Change who reads** in its **…** menu. Pick the reader team and visibility, then confirm with **Change access**. This keeps the account and its History. Check a member of each team after the handover. An account you connect again keeps the team that read it before: if you choose another, the dialog names that team and selects it again.
Also called: transfer WhatsApp to another team, change Zalo readers.

### Can I reply from Margince?
A member of the account's reader team can, for a Telegram Business, WhatsApp Business or Zalo OA account. Press **Reply** on a message of the chat in **History**, or on its reply task in **Worklist**. The reply goes out as the account, to the customer of that chat. Once it is sent, it closes the reply task. A reply into WhatsApp or Zalo carries text only, so its reply box offers no way to attach a file. A Telegram reply can carry files.

A file you upload for a Telegram reply shows on the sent reply in **History**. **Documents** lists it with you as the sender. A file already on the record, sorted there or uploaded by a colleague, is not filed again. The reply carries it, and it stays on the record, not on the reply. Your own earlier upload from the composer that no one sorted yet moves onto the reply, as a new one does. A file you added in **Documents** stays there.

The reply shows once in **History**, also when the network reports it back. The team that reads the account reads it, as it reads the chat. You keep reading a reply you sent after you leave that team. The send checks consent as a bot reply does.

When the network refuses a reply for good, **History** says it was not sent and shows the reason under it. Its reply task stays open. While Margince still tries again, the reply reads as waiting to send, with no reason. **History** updates by itself once the reply goes out.

Meta can take a WhatsApp reply and only later fail to deliver it. **History** then says it was sent and not delivered, with the reason under it. On Telegram and Zalo, such a reply still reads as sent.

The WhatsApp test number from Meta may message only the phones on its recipient list. To reach another phone, add it in Meta under **API Setup**, then **Manage phone number list**, and send the reply again. Or reply from a real number.

A message a colleague forwarded shows no **Reply**. Neither does a chat with a colleague's own confirmed account. Write to the customer in their own chat.

In other chats, **Reply** stays visible but is off when the reply cannot go, and it says why:

- you are not in the team that reads the account;
- the owner did not give the bot the right to reply in their Telegram Business settings;
- no customer message is recent enough: the customer must have written in the last 24 hours on Telegram and WhatsApp, or 48 hours on Zalo;
- the account is not connected.

A WhatsApp customer who writes once with their phone number and once without it has two chats on the same number. The later message counts as recent for both.

Then reply in the network's own app: Telegram, the WhatsApp Business app or OA Admin chat. Margince captures that reply when the network delivers it. A WhatsApp number used only through the Meta API has no app. Once its window has closed, you can reply when the customer writes again. An assistant cannot send the reply; a member of the reader team sends it.
Also called: reply to Telegram Business, reply to WhatsApp, reply to Zalo, Reply is off, reply window, reply not sent, recipient list.

### Which legal entity is the Telegram bot for?
When your company has more than one legal entity, the bot's row shows **Legal entity of Telegram**. A new bot is for your default entity.
Messages customers write to the bot count for that entity, and your replies through the bot go out for it. So you can answer a customer who wrote to the bot first, and the consent check does not read your reply as marketing.

To change it, press the entity on the bot's row, choose another one, and save. A message that already has an entity keeps it. Older messages without one get the bot's entity when a background task reaches them. A bot moved before then gives them the new entity. Consent counts per entity, so after a move a reply to an earlier customer can be refused.
Also called: which company the bot belongs to, bot legal entity, second company.

### What if Margince refuses a reply through the bot?
When the send check refuses your reply, the bar above **Send** names the reason, as it does for an email. Margince keeps the reply, so you do not type it again.

When your reason may lift the refusal, the bar asks for it. Write your reason and press **Send anyway**. Margince sends the exact words you were shown, to the customer of this conversation. When the refusal cannot be lifted with a reason, the bar says "Edit the message to send it."

The kept reply waits in **Scheduled messages** under **Needs you** as **Channel reply**. From there you open its review to send it, or delete it. You cannot edit or reschedule it there.
Also called: bot reply refused, held channel reply, Telegram reply blocked.

### Which messages and files are kept?
WhatsApp and Zalo capture supported customer messages and native-app replies. Photos and files are downloaded within the capture limits; a missing file or one over the size limit leaves a notice beside the message. A file the network serves empty, as it can while the upload is still finishing, is downloaded again later. Content the provider cannot read here can appear as a file note. Group chats and old-chat imports are outside these capture steps. Check the file types your team uses during setup.

In **History**, a chat's thread is titled by its chat app and contact, such as "WhatsApp · Lan Pham". A photo shows under its message, a voice message has a button to start it, and any other file is a card you can open. A file Margince kept by name only is a card with no picture and nothing to open. A voice message that cannot be started, such as one kept before Margince could tell its kind, is a card too.

A photo or voice message most often comes with no name. Then Margince names it as it captures it, by its kind and the second it was sent, in the **Company time zone**, such as `Photo 2026-12-11 08-45-30.jpg`. A later file in the same message adds its place, such as `(2)`, before the dot. A file captured before Margince named files this way keeps the name it had. On the **Documents** tab a photo shows as a small picture.
Also called: WhatsApp photos, Zalo documents, missing attachment.

### How does a message find an existing customer?
A network account already linked to a contact finds that contact again. A phone-based WhatsApp sender can also match one existing contact by phone. If several contacts share that number, Margince creates a separate contact and raises an identity review instead of choosing an owner. Telegram and Zalo account IDs do not give a phone number, and a name alone does not prove two records are the same customer. Review possible duplicates when connecting a new network.
Also called: duplicate WhatsApp customer, match a Zalo contact.

### Why does a Zalo customer have a number for a name?
A Zalo customer is named `zalo_oa:` and their user ID when Zalo refuses to give Margince their profile. The message is still filed on that contact. Zalo refuses when the Zalo app has no approved **Quản lý người dùng** group.

Turn the group on under **Official Account API** and wait for Zalo to approve it, so new customers get their Zalo name. A customer Margince already knows keeps the name, because their later messages do not ask Zalo again. To fix it, open the contact and press the **Full name** at the top to change it.
Also called: Zalo contact with no name, Zalo customer ID as name.

### Where do I see customer messaging IDs?
Customer messaging IDs show under **Reach** on the customer's contact, one row for each handle. A row shows the handle the app sent, such as `@name`, or else the ID, with a + before a WhatsApp number. A WhatsApp ID without a scope is the customer's phone number, so it shows only if you may see phone numbers. An ID that holds only inside one business account cannot be dialled or searched, so it gets no row of its own. Only an app with no other row gets one row that names the app.

When a new sender has the same name as an existing contact, review the proposed duplicate before merging. While it waits for review, the new sender has their own contact and History. A colleague who forwards a customer's messages is asked instead. That happens when no contact holds the customer's number or account yet, and contacts they may see have that name. They pick one, or reply new for a new contact. See [Your chat accounts](chat-accounts.md).

### Where do I pick up a customer reply?
The account's reader team sees one open reply task on **Home** and **Worklist** for each conversation awaiting an answer. Open **History** to read the conversation and use **Take it** to show who is replying. New customer messages update the same task. Press **Reply** on the task, reply in the provider's app, or complete the task in Margince. The next customer message opens a new task.

An email to the same customer leaves the chat task open. If WhatsApp reports that a reply failed, check the conversation again. Margince can reopen the task when that reply closed it and no other reply answered the customer.

A reader of the account can reopen a task completed by mistake, as long as no newer task is open for that conversation. Whoever holds the task can pass it to another reader of the account by changing its assignee.

Earlier chats stay in History when reply tasks are introduced or the account is disconnected. Disconnecting the account closes its open reply tasks.

### Who answers a new conversation?
<!-- opens: settings/integrations -->
Without a plan, a new conversation's reply task waits for a reader to press **Take it**, and a new customer's contact has no owner. An administrator then sees "Nobody is assigned new conversations" on the row of a connected account. While the plan is paused, the row says "Conversation handling is paused, so nobody is assigned new conversations". To name who answers, open **Settings → Integrations → Messaging accounts**, find the account's row and choose **Conversation handling** in its **…** menu. Only an administrator can save a plan, and the change is kept in the audit log. Telegram Business, WhatsApp Business and Zalo OA accounts have a plan; a plain Telegram bot does not.

The plan works like **Inquiry handling** on a website form. The customer's owner comes first, as the steps below say; the mode decides who gets the rest:

- **One colleague** gets the new conversation.
- **Rotate between selected colleagues** gives it to the chosen colleague who holds the least open reply tasks of this account.
- **Coordinator reviews first** gives it to the colleague you pick as **Coordinator**.

You can only pick members of the account's reader team, whether the account is **Held** or **Shared**. The plan never lets someone read a conversation they could not read before.

When a customer writes, Margince fills in the conversation's own reply task. It adds no second task. **Take it** and passing the task on work as before.

1. If the customer's contact has an owner who reads the account, that owner gets the task and keeps the customer.
2. Else a colleague of the plan gets the task. In the first two modes, a customer with no owner gets that colleague as owner. This needs the plan's owner to still have the right to change contacts.
3. If none of them can take it, the **Coordinator** gets the task, and the customer keeps the owner they had.

Whoever gets the task also gets a notice, **Customer chats handed to you**, which opens the customer. An away or greeting message the account sends by itself does not count as a reply, so the task stays open until someone answers. Margince reads that mark on Telegram Business.

Someone who left the reader team or the company gets no new work: the next step is tried. If nobody can take the task, it waits for **Take it** with no due date, and the plan tries again each time the customer writes. A task the plan hands out is due at the end of the day the plan sets. The days count from the customer's message, in the plan's time zone. WhatsApp and Telegram take a reply for only 24 hours after that message, so the task is due no later than that.

While the plan is off, **Save paused** keeps it without using it and **Turn on this handling** starts it. While it is on, **Save** keeps it on and **Pause this handling** stops it. The account's row says who takes new conversations, or that the plan is paused.
Also called: assign Zalo chats, share out WhatsApp chats, owner for chat customers, conversation plan.


### Where is the customer's WhatsApp number?
A WhatsApp phone shown by a customer message fills **Phone** and the WhatsApp chat link. Existing numbers stay. A business-scoped user ID is not a phone number and fills no phone field. A number given only by a colleague does not prove the customer's WhatsApp phone. The contact's sharing controls phone visibility; the message's reader team controls its body.
Also called: missing WhatsApp number, customer phone.

### What happens to edits, deletions and old chats?
WhatsApp edits update the filed text. Deleting a message on a company account keeps the CRM copy. Zalo gives no way to edit here. Capture starts after setup without importing earlier chats; disconnecting keeps filed History. Erasing the customer destroys retained originals and stops later messages from creating that customer.
Also called: deleted WhatsApp message, import old Zalo chats.

For colleague forwards, see [Your chat accounts](chat-accounts.md). For errors and credential changes, see [Recover business messaging](business-messaging-recovery.md).
