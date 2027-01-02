<!-- prose:plain -->
<!-- describes: frontend/src/features/settings/chatidentities.tsx frontend/src/features/settings/chatcode.ts backend/internal/modules/identity/chatidentity.go backend/internal/modules/capture/chatdestination.go backend/internal/compose/telegramingest.go backend/internal/modules/capture/chatforward.go backend/internal/modules/capture/chatasker.go backend/internal/modules/capture/chatclarifyreply.go backend/internal/modules/capture/chatnotice.go backend/internal/modules/capture/chatasker_notice.go backend/internal/modules/capture/chatclarifycopy.go -->
# Your chat accounts

The code you send only tells Margince who forwarded a customer message to a company account. It does not connect your account to Margince or sync its chats. Confirm each of your own WhatsApp, Telegram and Zalo accounts before you forward customer messages to a company account. Forwarded messages are filed when Margince knows who the customer is. Messages whose writer Margince cannot name wait for your answer instead of creating a colleague contact.

### How do I confirm my chat account?
To confirm your own chat account in Margince, open **Settings**, then **Account**. The rows are on the **Chat accounts for forwarding** card.
1. Find the row for your network: **WhatsApp**, **Telegram** or **Zalo**. It names the company accounts the code can go to. Click **Get code** on it.
2. Margince shows a short code. It works for 10 minutes, and the row shows the end time.
3. Send that code as a message from your own account to an account the row names. The row can open the chat for you:
   - **Open WhatsApp** opens the chat with the code filled in. Send it.
   - **Open Telegram** opens the company's bot. Choose **Copy code** first, then paste it into the chat.
   - For Zalo, or to send from your phone, choose **Copy code**. Then paste it into the chat.

Margince files nothing for that message. While the code waits, the row reads **Waiting for code**. Click **Cancel** to drop the code. If the code arrived just before you canceled, your account stays confirmed.

Once the code arrives, the company account tells you that it worked. The row reads **Confirmed**, with most of your account number hidden. Click **Remove** to take it off.

When its time is up, the code leaves the page and the row says that it expired. Click **Get code** for a new one. Never send an expired, canceled or replaced code: Margince files it as a customer message.

Margince shows a code only once. If you leave the page or load it again while a code waits, the code is hidden. Send it if you copied it, or click **Get new code**. The new code replaces the old one.

An administrator sets up the company accounts you forward to (WhatsApp Business, Telegram Business and Zalo OA) under **Settings**, **Integrations**, **Messaging accounts**. The card's **Messaging accounts** link opens that page, for those who may open it.

Also called: link my WhatsApp, link my Telegram.

### Which company account do I send the code to?
Send it to an account your network's row names. Every member sees these names, and nothing else about the accounts:
- **WhatsApp**: the number of each connected WhatsApp Business account.
- **Telegram**: the company's bot. Telegram Business accounts belong to colleagues, so the row does not name them. A code sent to an approved one works too.
- **Zalo**: the name of each connected OA.

An account that is disconnected or paused is not named, because it does not read your code. If none is left, the row reads **No company WhatsApp account yet** (or Telegram, or Zalo) and offers no code. An administrator can add one.

A Telegram bot you have never written to shows only a **Start** button. Click **Get code** first, then press **Start** and send the code. **Start** also sends the bot the word "/start". Margince does not file it once your code confirms your account. If no code waits when you press **Start**, Margince can file that word as a customer message from you.

While a colleague's Telegram code waits, a customer's **Start** can show up to 10 minutes late. It keeps the time the customer pressed it.
Also called: company WhatsApp number, where to send the code, no company account yet.

### What happens when I pass on a customer's message?
That depends on what the network says about who wrote it.
- When Telegram names the writer, the message goes on that customer's contact. It carries the time the customer wrote it.
- When Telegram hides the writer, or you use WhatsApp or Zalo, the network does not say who wrote it. Margince keeps the message for you alone, makes no contact and asks you who wrote it (see below). It is deleted after 7 days if nobody files it.

If your account is not confirmed, the message is filed as yours, and you appear as a contact.

### How does Margince ask who wrote a message?
Margince asks in the same chat, from the same company account.
1. You pass on one or more customer messages. Messages you pass on within 2 minutes of each other count as one set.
2. The company account answers the first one at once: "Got it. Forward any other messages from this customer now." It also says when the question comes.
3. About 2 minutes after the last one, it asks, for example: "Who wrote the 3 messages you forwarded, starting "price for 20 seats?"?" It quotes the start of the first message. A photo or file shows as its kind, such as [photo].
4. Reply to that question with the customer's contact card or, on WhatsApp, with their phone number. On Telegram and Zalo it asks for the contact card only. Those networks know a customer by account, not by phone number.
5. Margince finds the customer's contact, or creates it, and files every message of the set on it. The account tells you, for example: "Filed 3 messages on Anna Weber."
6. You are recorded as the one who passed them on.

### What if I know more than one contact with that name?
Say no contact holds the customer's number or account yet, but contacts you may see have the same name. Margince then asks which one it is, before it files anything or creates a contact.
<!-- prose:allow caps the bot's own words, quoted as it sends them -->
For example: "I know 1 contact with this name: Anna Weber, COO at Example Ltd. Is it them? Reply 1, or NEW for a new contact." With several, it lists up to 5, numbered, the last active first. Each line holds the name, with the job title and company when the contact has them. When your administrator has set the app's public address, a link to the contact follows.

- Reply with a number to file every message of the set on that contact. If you may change that contact, Margince also adds the customer's number or account to it. The next time you name that customer, the set is filed there without asking which contact.
- Reply **new** to create a new contact. No duplicate review is queued, because you decided. **neu** and **mới** work too.
- Send another contact card, or on WhatsApp a phone number, to give a new answer to the first question.
- Any other reply repeats the choices once. On Zalo, only a reply to the question counts; any other message is a customer message you pass on.
- If you never answer, the messages wait and are deleted after 7 days, as with any question.

You may see the contact you chose but not change it? Then the messages are filed there without the number or account, and the account says so. Contacts you may not see are never listed. If all of them are hidden from you, Margince creates the contact as before.

A contact merged since the question is followed to the contact it was merged into. A contact archived since is not used, and Margince asks again with the contacts left. Reply to that newer question: a number in reply to the older one is not used, and Margince asks once more. A reply to a question whose set is filed already tells you so and files nothing else.

Send messages from one customer at a time. Wait for that question before sending another customer's messages.

The question, your reply and any copy of them that the network sends back are not customer messages. They never show in a customer's history and never create a contact. Margince deletes the stored copies once it has used them.

If you have passed on several sets and answer without replying to a question, Margince files nothing. It sends you one message that lists the sets, each with the time and the start of its first message. Then reply to the question you mean. If only one set is waiting, your reply goes to that one.

On WhatsApp and Telegram, a confirmed colleague's own messages are not customer messages. Replies to that colleague from the provider app are excluded on all three networks. Margince deletes the stored copy when it is no code, forward or answer.

If you file the messages by hand in Margince first, the set is closed. A later contact card or phone number for its question changes nothing, and the account tells you that the set was already filed.

A message you forwarded offers no reply in Margince, because a reply there would reach you and not the customer. Write to the customer in their own chat.

WhatsApp lets a company account write to you for 24 hours after you last wrote to it, and Zalo for 48 hours. After that Margince cannot ask, and the messages wait until they expire. A forward still held after 7 days is deleted, also while the installation is locked. If the network refuses the question for another reason, such as a limit, Margince tries again after a pause. It never sends the same question twice when it does not know whether the first one arrived.

The question and every answer are in your language in Margince: English, German or Vietnamese.

### What does the company account write back to me?
Once your account is confirmed, the company account answers what you send it. The answer comes a short time later, in the same chat.

| You send | You get |
|---|---|
| Your confirmation code | A note that you can forward customer messages now |
| Customer messages whose writer the network does not name | One note for the set. It asks for the rest of that customer's messages now and says when the question comes |
| A Telegram forward that names the customer | "Filed on" and the name of the contact |
| A Telegram forward from a colleague | How to file a message |
| A contact card or words of your own before the question comes | A note that says when the question comes. Reply to the question with the card |
| A contact card or phone number that files the set | "Filed on" and the name of the contact, with the number of messages when there are several, and a link to the contact when the app's public address is set |
| A contact card or phone number of a customer with a name you already know | The contacts with that name, to reply with a number or new |
| A second reply to the same question, or a reply after you filed the set by hand | A note that it was already filed, and how to change it |
| Words of your own while no question waits | How to file a message |
| Words that are no answer, or a colleague's card, while a question waits | "Nothing was filed", and what to reply with instead. It comes for each such reply, up to three times for a set |

If the question comes before the note about a new set, you get the question only. Messages you send close together that need the same answer get it once.

Some answers come at most three times each in an hour. They are how to file a message, the note that a set was already filed, and the list of sets.

The account names a contact, and links it in Margince, only if you may read that contact there. If you may not, or the messages are not on one contact, it says they are filed and names nobody.

To change where a message is filed, find it in **History**. Open **More actions** on it and choose **File under another record…**.

On Zalo, words of your own count as a customer message, unless you reply to a message from the company account. You get the note about a new set, and then the question.

An account that no member confirmed gets no answer. No answer comes after those 24 or 48 hours have passed.
Also called: no reply from the company number, forwarded message was ignored.

### Can someone else confirm my account?
No. One account belongs to one member. A member has one Zalo account, and it counts for one Zalo company account.

### How do I send customer messages through Zalo?
Zalo does not mark forwards. After you confirm your Zalo account, new messages you send to that company OA wait for you to say who wrote them. Use that chat for customer messages rather than ordinary colleague chatter. Reply to the question about who wrote it with a customer contact card carrying the account ID. A card without that ID cannot file the set.

Record the customer information on the contact if the card cannot name them.
Also called: Zalo forwards, missing writer, contact card with no account ID.

### Why does my row still read Waiting for code?
Margince checks for confirmation while a code is waiting. After sending the code to the company account, keep the page open until the row reads **Confirmed**. If the row says that the code expired, check that you used the right network and company account. Then click **Get code** and send the new code before its end time. Never send another colleague's code.
Also called: chat confirmation waiting, link my account, my profile still shows a confirmation code.

### Which accounts can I confirm?
WhatsApp confirmation needs the network to give your phone number; a business-scoped user ID alone cannot confirm your account. Telegram confirmation uses the account ID. A Zalo confirmation covers the company OA you sent the code to. Confirm through the OA you will use for customer messages; another OA does not know you from that code.
Also called: WhatsApp account without a phone, confirm Zalo for another company account.
