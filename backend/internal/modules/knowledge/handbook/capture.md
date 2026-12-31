<!-- prose:plain -->
<!-- describes: frontend/src/features/mail/mailattention.tsx backend/internal/modules/activities/mailattention.go frontend/src/features/capture frontend/src/components/imap-connect-form.tsx frontend/src/components/imap-send-fields.tsx backend/internal/compose/capturejobs.go backend/internal/modules/capture/stakeholderbackfill.go backend/internal/modules/capture/pending.go backend/internal/modules/capture/senderoverride.go backend/internal/modules/capture/exclusionstore.go backend/internal/modules/capture/sinkproject.go backend/internal/modules/activities/activityrelink.go backend/internal/modules/activities/dealdecline.go frontend/src/components/dealdecline.tsx backend/internal/modules/capture/sinkensure.go backend/internal/modules/capture/sinkdealdecide.go backend/internal/modules/capture/dealrefile.go backend/internal/modules/capture/dealtopic.go backend/internal/modules/capture/dealrecheck.go backend/internal/compose/capturedealtopic.go backend/internal/compose/dealrefiletrigger.go backend/internal/compose/jobs_dealrefile.go backend/internal/modules/capture/threadboundary.go backend/internal/modules/activities/sendthreading.go frontend/src/features/worklist/worklist.domainquestion.tsx frontend/src/features/worklist/worklist.domainreview.tsx backend/internal/modules/contacts/domainquestioncontext.go frontend/src/features/mail/dealstakeholderoffer.tsx -->
# Capture: how conversations get into Margince

Nobody should have to copy an email into a CRM by hand. **Capture** is the part of Margince that connects to your mailbox, your calendar and your chat. It files what arrives against the right contacts, their companies and projects. Connecting a mailbox or calendar, and importing your older mail, is its own page: [Connecting your mailbox and calendar](connecting-mail-and-calendars.md).

### How does email get into Margince?
Email gets into Margince through a mailbox you connect at **Settings → Connections**: Gmail, Outlook or an IMAP mailbox. On each sync, capture reads new mail and files it on the timelines of the contacts on it.
There is no shared address to forward to and no step to copy and paste. Mail between colleagues is not stored by default. Forward a customer's email to your connected address to file it on their timeline as your own, never as a reply.

An admin can choose sources for [internal mail about work](who-can-see-an-email.md#mail-between-colleagues). Other mail follows the usual rules, and senders judged to be newsletters, automated tools or spam create no contact.

If your admin enables **My email category**, open an email you imported in the contact’s history to see why it was sorted. With edit access, choose a category or **Clear my choice** to undo it. This leaves sharing and accepted tasks alone. For older mail, choose **Import older email** in the account's menu. To check one message, open **Settings → Connections → Activity**.

### How do I see emails I sent from Outlook or Gmail in Margince?
Emails you send from Outlook or Gmail itself are captured into Margince too. A connected Gmail or Outlook mailbox is read in your inbox and your sent mail. So each sent message lands on the contact timelines of its recipients, marked **Sent**.
1. Connect the mailbox at **Settings → Connections**; mail sent before that comes in with the **Past email** import.
2. Open the contact's **History** tab and pick **Threads** or **All** to see what you sent beside their replies.
Mail sent only to colleagues is not stored unless an admin chose that source for internal mail about work. An IMAP mailbox reads only the one **Mailbox** it was set up with.

## What happens to one message

A captured message passes four stages, in order.

**1. The connector picks it up.** Some things never leave the connector, such as a chat reaction or a message your own mail rules filtered. Those never reach Margince at all.

**2. The first check.** Margince confirms the message follows the expected format,
is within size limits, and comes from a source that stands behind the addresses on it.
It also checks, every time, that the member it belongs to is still allowed to
capture. It ends either *accepted*, or *skipped* with the reason logged.
A skipped message is not tried again.

**3. Filing it.** Margince checks that the address was not erased and that the
message is not only internal. It then stores the message and adds it to the
timelines of the contacts on it, with its links and attachments. The audit log
records that this happened, never the subject or the body. Mail whose text Margince could not read in full is explained in [When a mail cannot be read](when-a-mail-cannot-be-read.md).

When Margince captures a message, it stores passwords, PINs, access keys and tokens in the subject and text as `[masked]` behind their label. A message stored before Margince masked them can still show them. Text inside attachments is not masked.

**4. Deciding about the sender.** See the ladder below.

You can watch all of this in **Settings → Connections → Activity**, in **Last 24
hours**. Under **Messages**, press a message's row, or its **Show every
processing step** button. **How this
message was handled** lists every step in order, each marked Done, Skipped,
Waiting, Failed, Not applicable, or Unknown.

### Why was my email not captured?
To find out why an email is missing, open **Settings → Connections → Activity**, find it under **Messages** and press its row.
**How this message was handled** marks each step Done, Skipped, Waiting, Failed, Not applicable or Unknown, with the reason.
Common causes: every address was on your own domains and the source was not allowed to capture internal mail, so it was not stored. Or the sender is on your **Capture exclusions**, the sender was judged a newsletter or automated tool, or the mailbox shows **Needs reconnect**.
The log keeps 24 hours and shows only your own connections.
Also called: missing email, email did not sync, email not logged.

## Who the message belongs to

Margince decides about the sender with plain rules, checked in order. No AI
model takes part in any of them.

**Is the sender a colleague?** Then judge the outside contact on the message
instead. If *everyone* on it is internal, create nothing.

**Have we sent mail to this address before?** If that can be shown, create
the contact. This wins over every rule below it, including an old decision that
the sender did not matter. Only evidence that *we* sent counts, never the `From`
line, which anyone can make up. One message we sent counts unless its text was a refusal
("not interested", "unsubscribe"); two or more always count.

**Is it a mail system?** (DocuSign, a mail relay.) Keep the message.
Create no contact and no company.

**Have we already decided about this address?** Use that decision again.

**Is it a consumer mail domain?** These are personal mailboxes, and Margince ships with a long
list of them; the **Mail capture** settings page shows the count. A sender on one never makes a company.
They become a contact at once after a meeting, or after mail both ways, with someone at your company.
An older decision that let them in also counts. If not, they become a contact only once Margince has
sorted them.

**Nobody knows who this is.** Create nothing yet, and note the open question.

### Capture never creates a company

Capture creates the contact but not their company. A step of its own reads the
domain's website and proposes the company. So a personal domain such as
`sebastian@kestner.example` does not become a company called "Kestner".

Other recipients and meeting guests follow [the rules for other recipients on a conversation](recipients-on-conversations.md).

### A contact you added without an email

You can add a contact without an email, for example from a business card. When
mail from them is captured, capture does not put the address on that contact.
It creates a new contact for the sender, as it does for any sender.

Margince then lists the two contacts as a possible duplicate, so a colleague can merge them. The pair is listed when the names match, also with "oe" for "ö" ("Bjoern" and "Björn").
It is also listed when the names are close and the mail domain is the employer's or under it (`cloud.example.com`). Two addresses that differ only by a `+tag` are listed too.
So are two Gmail addresses that differ only by dots or by `gmail.com` and `googlemail.com` (`a.b@gmail.com` and `ab@googlemail.com`).

Nothing is merged by itself. The same check runs when an edit or a data provider adds an address.
Colleagues see the pair only once the sender has been judged a business contact. A sender kept private, for example because the message is held, is not shown to them.

A contact kept private because its conversation was held opens to colleagues once nothing holds it any more. That is when the conversation is judged ordinary, or when you share it. A contact you made private yourself stays private. A contact you only wrote to stays yours until the address replies.

### Mail with a lead on it

A captured email or meeting goes on the timeline of each open lead whose exact email address is on it. Case does not matter, and `lena@acme.example.org` is not `lena@acme.example`.
Mail from before the lead goes on it only for an imported lead whose address no other lead ever had. A qualified or disqualified lead gets no mail, and no lead gets mail from a mail system or a sender judged spam or a newsletter. One message goes on at most 25 records, contacts first.
It does not change who may read the mail: a colleague on the lead sees that a limited email exists, not what it says.

## When nothing matches

An unknown sender goes into a queue, which Margince works through every 10 minutes.

**An AI model is asked one question:** what kind of sender is this? It is asked once per *sender*, never per message, and only for senders the plain rules could not sort. The answers it can give:

- **A contact**: create the contact, and check whether the domain should get a company.
- **A role mailbox** or **a company sender**: keep the mail visible, create no contact.
- **A vendor pitch**: a named sender selling you something you never asked for. The mail stays visible and the sender becomes a contact marked **Vendor / marketing**. Default contact lists leave it out, and its brief suggests no next step. A sender you have written to, or who answered your thread, is an ordinary contact.
- **A newsletter**, **something transactional**, or **spam**: hide the mail and mark the domain as not a company.

Calendar notifications and meeting notes from Google are never hidden this way.
They are the record that a meeting took place, so Margince keeps them visible
without asking the model. This holds only for mail Gmail confirmed came from
Google; a message that only claims to come from Google is judged like any other.

**The model never decides what is kept.** It only decides whether
a *contact* is created. If your installation has no model set up at all,
capture works as normal and only this judging step is skipped.

### Low confidence never deletes anything

Below a confidence of 0.7, the sender is asked about once more on its own. If it
is still below, it stays unsure. There is no task or approval to clear.
A low score costs one more question; it never deletes anything by mistake.

Open **Settings** → **Connections** → **Activity** → **Sender decisions** to find a sender
and correct a decision. Search by address, name or domain, or choose **My overrides**.
You can mark a sender as business, exclude them, or withdraw your own override.
Withdrawing an override does not restore mail already destroyed. Leaving an unsure
sender unshared is a valid outcome and needs no action.

### Two limits on the queue

Margince holds at most **500 open sender questions** per company, and at
most **50 from any one sender domain**. When either limit is reached, the log
records *which* one. So you can tell "the queue is full" from "one domain is filling it".

### Why was my email not linked to a deal?
Margince puts a captured email on a deal by itself only when one deal, and no other, fits it:

1. **The project.** An email filed under a project goes on that project's one open deal. If the project has no open deal, or several, the email goes on no deal. The company's deals are not asked.
2. **A deal a colleague chose.** A colleague or an agent put an earlier email of the conversation on an open deal by hand. The reply goes on that deal, whatever company its contacts work at. A partner on a deal at the customer is the common case. If they chose two different deals, the reply goes on neither. A choice that was taken back, or marked **Not about this deal**, no longer counts.
3. **Your thread.** Your own sent email in the thread is on a deal. The reply goes on that deal if it is the reply's company's deal.
4. **The company.** If none of these fits, the company's one open deal is suggested. With several open deals, a stakeholder on only one of them suggests it. An AI check reads the email and files it only when it is fully sure it is about that deal. Without an AI answer, the email waits for a later pass. With a project in delivery too, email without a stakeholder of that one deal asks a colleague.
5. **A stakeholder at another company.** A partner can be a stakeholder on a customer's deal. That seat counts when the partner sent it from a company address the mail server confirms. It also counts when a colleague wrote to them, on To or Cc. A contact only named in the text adds nothing. A contact only on Cc of an email that came in does not file it.
   - If the company has no open deal, one such seat suggests its deal. The AI check applies as in step 4. Seats on several deals ask a colleague without the AI check. So does the seat of a contact who does not count as above, such as one on Cc of an email that came in.
   - If the company has open deals too, Margince looks at the seat's deals and the company's together, each deal once. The company's side is the deal step 4 suggested, or all its open deals when step 4 suggested none. The AI check files the email on the one deal it is sure of. A sure "none" files nothing. When it is not sure, a colleague is asked which of them it is. In the project-in-delivery case of step 4, a colleague is asked without the AI check.

An email stays on no deal when nothing picks one of several open deals, or the AI check is not sure. It also stays off when its contacts work at two companies, or when a colleague said it is not about the deal that fits. An email already on a deal keeps it, and a deal you chose by hand is never changed.

When several deals fit, the AI check reads the email first, unless step 4 or step 5 says it does not. It reads at most 5 deals. With more, it is not asked, and a colleague chooses among them, up to 50. A sure pick files it, and a sure "none" files nothing. Only when it is not sure is one colleague asked once per thread: "Which deal is this about?". The question waits in their **Suggested links** panel on **Home**, one row for each deal that fits, see [Suggested links](suggested-links.md).

That is the colleague who sent the email, or the one colleague it was addressed to. Nobody else is asked. If no colleague is named that way, nobody is asked. An email older than the waiting horizon asks nobody, even when it is captured today.

To answer, choose **File it there** on the row of the right deal. **File under another record…** on any email of that conversation works too. The other emails of the conversation with the same contact go on that deal too, with the promises read from them. An email already on a deal keeps it. The other rows of the question then leave the panel.

Choose **Not there** on each deal the conversation is not about. Margince then never files that conversation on those deals. When an extension filed an email on a deal, its row says **Filed here by**, the extension's name and its reason. **Undo** beside it marks the email **Not about this deal**, so the extension cannot file it there again.

To say an email or a meeting is not about a deal, choose **Not about this deal** under **More actions** on its row. It stays on the deal with that mark, and no longer counts as activity on the deal. Margince never files it on that deal again, or moves it, by itself; **File under another record…** still files it on any record. A project link that came with that deal comes off too, unless its retention rules keep it. **About this deal** takes the mark back. This holds when an agent marks the deal for you as well.

Meetings use the same contact and company rules. They never follow an email thread or ask you to choose a deal. If several deals fit, the meeting stays off them.

Margince checks recent mail and meetings again when a deal opens or changes company, a lead becomes a contact, or a contact's employer changes. A guest found later is checked too. These checks run in the background and ask nobody. Existing deal links stay where you put them.

An hourly pass picks up work left behind; it uses the same waiting horizon as other automatic work. It also checks, once, the deal links Margince suggested on mail of the last 90 days before the AI check existed. A link the AI says is not about its deal comes off. Once, it also files older mail of a deal's stakeholders, from the last `deals.silent_close_days` days, by the rules above. It runs again once after these rules change, and files only mail that is still on no deal.

The AI check may say an email fits none of its deals. If those deals change, an email captured inside the waiting horizon is read again. That includes a deal Margince closed in that time. It may then ask the question above.

An email only its participants can read still appears on the deal's timeline. It moves the deal's last activity date by its date alone, so the deal does not read as stalled. The deal's last email and stakeholder engagement ignore it, as do contact and company dates.
To put an email on a deal yourself, [use **File under another record…**](#how-do-i-move-an-email-to-the-right-contact-or-deal).

## How a message finds its project

If you use projects, a captured message is filed against one by three fixed rules, and the first match wins. No AI model is used in any of them.

**1. The conversation.** A reply to a thread already filed goes under the same project. Matching stays within one channel, so an email cannot be filed under a chat conversation.

**2. The deal.** A message already linked to a deal is filed under that deal's project.

**3. The key in the subject.** Every project gets a short key. A subject
carrying `[ERP-27]` is filed under that project. The brackets are required. `ERP-27`
alone does not count, so a project with the key `RE` does not match every reply in your mailbox.

A message may point two ways: two different keys in one subject, or two deals
in two different projects. Then that rule files nothing, and the next one is tried.

If nothing matches, nothing happens: no link, and no question raised. Margince does not file by guessing. Every rule above is either a true match or
confirmed by a human.

A message that arrives before its project exists is not filed again later on
its own. File it under the project yourself, or let the next message in the thread carry the filing.

### Filing under a project starts a retention clock

In Margince, the German set of rules counts every email linked to a project as
business correspondence. Margince keeps it **six years from the end of the
calendar year in which it was sent or received**. The clock runs from the email's own date, not
the day you filed it.

The mark is set the moment the link is made, no matter how. Moving the email
off the project **does not remove the mark**. An erasure request will then restrict
that message instead of deleting it. It appears on the
Restricted records page, with the project's name as the reason.

To take a wrong filing back, use **Undo filing** on the project's timeline
and give a written reason. Undo is refused while something else keeps the
message. That is a won deal or sent offer, a controller pin, a legal
hold, an erasure request, or a hold the law requires. An assistant cannot undo a filing.

## Fixing a mistake: File under another record

Any message on any timeline has **File under another record…** under **More actions**. The **Relink this activity**
dialog searches contacts, companies, deals, leads and projects, and offers two
choices:

- **Replace existing link**: "Replaces the existing link of the same type
  instead of adding one."
- **Move rest of thread**: "Every message in this thread that you can edit moves in one step."

Relinking *to a project* asks for confirmation first, because of the retention rule above.

### How do I see all emails with a contact?
To see every email with a contact in Margince, open the contact and choose its **History** tab. There is no Mail tab of its own.
1. Under **Timeline filter**, choose **Threads** to see the email conversations, or **All** for every email, call, meeting, note and task.
2. Or set **Activity kind** to **Email**, and use **Search this timeline** to find one message.
You see only the messages whose audience includes you; a held message stays with those who were on it. See [Who can see an email](who-can-see-an-email.md).
Also called: email history, correspondence, all mails with a customer.

### What counts as one email thread?
A reply starts a new conversation only when its subject shares no word with the message it answers. Tags in brackets, reply prefixes, marks, capital letters and words such as "the" do not count. "Signature requested" and "Signature completed" stay together. A reply stays with its parent when either subject has no words left. A conversation you kept private stays private under its new subject.

A reply you send from Margince follows the same rule. It goes out as a new email, so your recipient sees a new conversation too. Margince splits a reply this way when the message it answers is already in Margince. Older mail from a mailbox you connect later can stay in one conversation. Ask whoever runs your Margince to split it.
Also called: thread split, new subject, separate conversation.

### How do I read a whole email thread?
To read a whole thread in Margince, press an email on the **History** tab. The thread opens beside the record, oldest message first.
1. The message you pressed is open. Press any other message to open it, and press its sender to fold it again.
2. Press the "to …" line under a sender to see the whole envelope and where it is filed.
3. At the foot, **Reply** answers in the thread, and **Forward** starts a new email with the message in it. **More actions** holds **File under another record…**.

**Reply** and **Forward** open the composer at the bottom of the page. The thread comes back when you close the composer, and after a reply it says "Sent and added to this thread." A forward does not carry the message's files. A forward keeps its own saved draft, apart from a reply and from a new email to the same contact.
Also called: open an email, read a conversation, forward an email.

### How do I move an email to the right contact or deal?
To move a captured email that was filed on the wrong record, choose **More actions** → **File under another record…** on it in the timeline. Search for the right contact, company, deal, lead or project.

Tick **Replace existing link** to replace the old link rather than add one, and **Move rest of thread** to move the whole conversation. Then choose **Relink**. For a chat, the thread is every message of the chat you may change, the customer's and your team's. A restricted message stays where it is, as does a chat message already filed on another record of that kind. A chat of more than 500 messages cannot move in one step, so move its messages one at a time.

After you put an email on a deal, Margince asks whether to add the email's outside contacts who are not yet stakeholders on the deal. Colleagues are not listed. Untick anyone who is not part of the deal and choose **Add to deal**, or choose **Not now**. As stakeholders, their next new conversation goes on the deal by itself. The question does not show when everyone on the email is already on the deal.
Also called: email on the wrong deal, refile an email, change which deal an email belongs to, remove an email from a deal.

## What capture refuses to do

**Spam, junk, trash and drafts are never captured.** That holds for every
provider:

| Provider | What capture reads | What it never reads |
|---|---|---|
| Gmail | Your mail, and your sent mail | Spam and Trash. Gmail is asked to leave them out, and a message that carries the Spam or Trash label when it is read is still refused. Drafts, by the same label rule. |
| Microsoft 365 / Outlook | Inbox and Sent Items. Older mail imported with **Import older email** can also come from Archive when the administrator enables it; that mail is never marked as sent by you. | Junk Email, Deleted Items and Drafts, which are never opened. |
| IMAP | The one folder you set up (most often INBOX); point it at your Sent folder and its mail counts as sent by you | Every other folder, Junk and Trash included, is never opened. |

Everything else in the folder capture reads does arrive: newsletters, personal
mail, and the Gmail Promotions and Social categories. They are handled after
capture, as *What happens to one message* describes.

**Deleting in your own mailbox can reach Margince.** If you delete a captured message in Gmail or Outlook, Margince notices and acts on it.

In Gmail, the message must be deleted for good. In Outlook, it must be hard-deleted: Shift+Delete, or Delete and then empty Deleted Items. Margince then waits 10 days, and a message you recover in that time stays. Outlook keeps it for 14 days, but if you recover it after day 10, the copy in Margince is already gone. Moving a message to another folder or to the archive never deletes it here. What happens then depends on who else has it:

| Case | What happens |
|---|---|
| Nobody else imported it | Deleted here too: text, the provider's original, attachments, and everything worked out from it |
| A colleague also imported it | Kept. Their copy is theirs, and what you delete does not reach their timeline |
| It is restricted or on legal hold, it is commercial correspondence inside its retention window, or an open privacy request names a sender or recipient | Kept, and the reason is recorded |

The last row matters most. A business letter (Handelsbrief) cannot be deleted
this way while the law requires keeping it, no matter how you delete it at the
provider. The record says why it was kept.

**Mail between colleagues is skipped by default.** If every address belongs to
an own domain, Margince drops the message before storing its content. An Admin
can add a mailbox and its folders under **Internal operational mail** in
**Settings → Mail capture**. The source still follows **Capture exclusions**.
See [Who can see an email](who-can-see-an-email.md) for setup, history and
sharing.

Authorized internal mail stays with its participants unless a participant shares
that one message with named colleagues. It creates no customer contact or
automatic record link. A colleague's report about a client still counts as
internal mail when the client is not on the message.

**Capture cannot send anything.** It only reads. Sending is apart from it: each
message is saved as its own record. It is checked against the current permissions
of the sender at the moment it goes out. See [Writing and sending
mail](sending-mail.md).

**Passwords are never stored in plain text.** This covers app passwords and
mailbox access keys. If a sealed store for them is not set up, the connect screen
refuses the connection.

**IMAP cannot reach your internal network.** An IMAP connection cannot point at
an address inside your own network. This is a security rule.

**Telegram captures private chats only.** Group messages are refused before
anything is stored. Attachments are named (`[photo]`, `[document]`), not
downloaded. Telegram has no history import. The company has one Telegram bot,
because a second bot would stop replies working on both.

**No reply button where a reply would fail.** Margince may not be able to reach
a contact on a channel, or they may have blocked the bot. Then there is no reply
button. A send without consent for that purpose is blocked, with a **Review
consent** link.

**The capture log names the sender.** It keeps one address and one shortened
subject line, never a body, and deletes them after 24 hours. That is how the log
can tell you why a message did not arrive. You see only entries from your own
connections.

Whoever runs your installation can turn this off, for example where a works
agreement requires it. There is no switch in the app, so no member can change it
for their colleagues. When it is off, the log says so once, above its entries.

### How do I stop capturing emails from a domain or address?
To stop Margince capturing mail from a domain or address, open **Settings → Connections → Activity** and press **New exclusion** in **Capture exclusions**. Enter the address or domain, and press **Exclude**.
1. Open **Settings**, then **Connections**, then **Activity**.
2. In **Capture exclusions**, press **New exclusion**.
3. Choose **Applies to** (**Your mailboxes** or **Whole company**) and the **Kind** (**Address**, **Domain**, or **Label, folder or mailbox**).
4. Enter the value and press **Exclude**.
It applies from the next message; captured mail stays. **Whole company** rules belong to an administrator. To take a rule back, open its **…** (**Actions**) menu and choose **Remove rule**; **Undo** on the notice puts it back. **Delete matching mail** in the same menu destroys the mail the rule already matched, after a check.
Also called: block a sender, ignore a domain, blacklist, do not log.

### How do I tell Margince a sender is business, or exclude one?
To correct what Margince decided about a sender, open **Settings → Connections → Activity** and find the address in **Sender decisions**. In its **…** (**Actions**) menu, choose **Mark as business** to let it back in, or **Exclude** to hide its mail for good.
1. Open **Settings**, then **Connections**, then **Activity**, and go down to **Sender decisions**.
2. Find the address; the **Decision** column shows what was decided. **Contact** opens the contact that holds the address. **Messages** counts your stored mail with it. **Last seen** is when the newest of those arrived or went out.
3. Open its **…** (**Actions**) menu and choose **Mark as business**, or choose **Exclude** and confirm **Exclude and destroy**.
**Exclude** creates no contact and destroys the mail that sender sent into your mailbox; copies a colleague imported stay theirs. Margince still receives their later mail, but hides and destroys it, so it never shows. **Capture exclusions** work earlier: they stop new mail before it is stored. What Margince sorts by itself never writes over a decision you make. Once a day Margince removes eligible copies of private and hidden messages whose undo window has passed.

A sender Margince judged personal shows as **Private**. No contact is made for that address again, whoever writes. To undo it, choose **Lift: allow contacts again** in its **…** menu. Their mail stays in your mailbox. A colleague who works with the same address keeps their own contact.
Also called: mark as not spam, whitelist a sender.

## Things you control yourself

**Own email domains** (Settings → Mail capture): the domains that belong to your company. A sales
seat can add one; changing or removing an entry is for Admin and Ops. This is what makes internal
mail internal. Adding one cannot be taken back for mail already skipped: "Mail skipped while
registered is never offered again by any mailbox."

**Your other addresses** (Settings → Connections): an address you send as, a private domain you
read, an address you forward from. Mail between them is not captured, unless it forwards a customer's email to your connected mailbox.
Private to you. Removing one takes effect at once, and **Undo** on the notice puts it back. Removing
an address Margince found also stops Margince finding it again.

**Capture exclusions** (Settings → Connections → Activity): addresses and domains whose messages never
enter the CRM. Your own rules cover only the mailboxes you connected. The company's rules cover
everyone, and only an administrator may change one of those. A rule a member added names that
member. "Applies from the next message. Messages already captured stay."

**Consumer mail domains** (Settings → Mail capture): which domains count as personal mailboxes.
[Who the message belongs to](#who-the-message-belongs-to) says what happens to their senders.

**Refused domains** (Settings → Mail capture): the domains this installation will not create a
company for. Each shows what decided it: an AI model, a fixed rule, or a human. Letting a domain
back in asks the company question again.

**Company questions** (Worklist → Decisions, and **Other work** on **Home**): Margince asks which
company a contact works for when it cannot tell. It says why: the site could not be read, named no
company, forwards to another site, or looks like a mail provider. Hidden contacts are counted, never named.
A company is suggested only when one company you can see and edit fits, with the reason. **Confirm**
with its name links it; contacts at another company keep theirs. A refused link says why.

**Choose another** opens one row per answer: search, **Create company**, read the site again, or
**Not now**. **Stop capturing in your mailboxes** is there and in the row's **⋯** menu.

**Sender decisions** (Settings → Connections → Activity): every address that came in through your mailbox, and
what Margince decided about each. That is a contact, a role mailbox, an
automated tool, a newsletter, an advisor, or personal. You can change any of them.

**Mark as business** lets a sender back in; **Exclude** destroys their mail, also what they send later
([how](#how-do-i-tell-margince-a-sender-is-business-or-exclude-one)). **Waiting on a decision**, under the list, names the contacts
only you see until their sender is decided. Each says if it waits on Margince or on you. Decide the sender there, or remove the
contact, which archives it and keeps its mail. Mail and meetings from before the removal do not create it again. An administrator sees only how many there are.

**Mail not shared with the team** (Settings → Connections → Activity) lists the threads your mailbox holds
back now, with the reason and outside addresses. No action is needed. Each row offers **Share with the team** and **Keep private**; tick rows or **Select all** to answer many at once.
**Review one by one** shows each mail in turn: press **S** to share, **K** to keep private, or the right arrow to skip. **Undo** after a share keeps those threads private again. A contact the share already made visible stays visible.

Three settings decide who may read captured mail. **Mail visibility** is in each mailbox's settings in Settings → Connections. **Private correspondence** is on a contact's or company's page. **Mail sharing and sync** is in Settings → Mail capture, for administrators only. They are explained in [Who can see an email](who-can-see-an-email.md), together with whose capture activity you can see.
