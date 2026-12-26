<!-- prose:plain -->
<!-- describes: frontend/src/features/settings/notification-settings.tsx frontend/src/features/settings/notifications.queries.ts backend/internal/modules/notices/preference.go backend/internal/compose/bookingnotice/notice.go backend/internal/modules/notices/centre.go backend/internal/modules/notices/centreundo.go backend/internal/modules/notices/handlers.go frontend/src/app/settings/settings.tsx frontend/src/features/brief/briefdelivery.tsx frontend/src/features/brief/routinedelivery.tsx frontend/src/app/notificationcentre.tsx frontend/src/app/notificationrow.tsx backend/internal/compose/morninghome.go backend/internal/compose/morningmailview.go -->
# Notifications

The **Notifications** page in Settings, under **You**, decides how each kind of notice reaches you. The choice is yours alone. No colleague, and no admin, can change it for you.

Every notice also stays in the notification center under the bell, whatever you choose here. A notice leaves the center once somebody else settles what it asked for, such as an approval a colleague decided.

### What does the notification center show?
The bell's number counts the notices you have not read. A kind you set to **Off** still lists in the center, but it adds nothing to the number and shows no dot.

Choose the bell to open the center. It starts on **Unread** while something waits, and on **All** when nothing does. Notices are grouped under **Today**, **Yesterday** and **Earlier**. Each one names its kind and when it came; point at the time to see the full date.

- Choose a notice to open what it is about. That also marks it read.
- Choose the check beside a notice to mark it read without opening it.
- **Mark all read**, at the foot, marks every notice read. The note that follows offers **Undo** for a few seconds. It makes unread again only what that press marked.
- **Notification settings**, the button at the top, opens this Settings page.

On a phone the center fills the screen.

### Which kinds of notice can I set?
<!-- opens: settings/notifications -->
The page lists these kinds under **What reaches you**, in three groups. Each row says what it carries.

| Group | Kind | What it tells you | Standing choice |
|---|---|---|---|
| **Waiting on you** | **Approvals waiting on you** | Agent work that needs your decision before it goes on. A colleague who named you on one of their team links counts too. | **Email** |
| **Waiting on you** | **Customer chats handed to you** | A conversation plan handed you a WhatsApp, Zalo or Telegram chat to answer. The notice names the contact and the app, and opens the contact. | **In the app** |
| **Waiting on you** | **Nudges from colleagues** | A teammate's note on a reply that waits, a deal with no next step or other work of yours. | **In the app** |
| **Leads and bookings** | **New website leads** | An accepted post from a website form on a lead or contact you own, when the form admin turned this notice on. Also a new lead that you hand out, and one a colleague assigned to you. | **Email** |
| **Leads and bookings** | **Lead first reply overdue** | A lead has waited for a first reply longer than your team agreed. It is a lead you have or hand out, or one nobody has while you are the backup. A lead found more than a day late comes without an email. | **Email** |
| **Leads and bookings** | **Bookings on booking pages and team links** | A guest booked, moved or canceled a meeting with you. Colleagues on a team link get it too. The notice shows both times for a move. If you can open the guest’s record, you see their name. Readers with meeting access can open the meeting. | **Email** |
| **Updates on your work** | **Project health set by the AI** | The AI marked a project of yours at risk, off track or back on track. | **In the app** |
| **Updates on your work** | **Overnight preparation** | Your Morning brief or your priorities on Home stopped after you had turned them on. It comes once for each stop, on your next working day. | **Email** |
| **Updates on your work** | **System notices** | Buyer replies on your deals, answers to your requests for a record or for edit access, and tasks a colleague took on your records. Also failed data tasks, privacy reviews and other notices from the installation. | **In the app** |
| **Updates on your work** | **Automation runs and errors** | A message from an automation rule your company set, or word that a rule paused itself. | **In the app** |
| **Updates on your work** | **Mail capture** | Captured mail your team cannot see because sender review is stuck for over 6 hours. | **In the app** |

The standing choice is what you get until you pick one. It follows the installation, so it can change for you until you choose. A choice you make stays as you made it.

### What do the choices mean?
The menu offers up to four choices:
- **Off**: no notice of this kind reaches you, except in the notification center.
- **In the app**: the notice waits where you already look.
- **Email**: Margince sends the notice as an email.
- **Email, once a working day**: the notices of this kind come in one email on each working day. It is sent within three hours of your **Routine email time** (under **Email summaries**). The row says so.

Not every row offers every choice. Margince leaves out a choice it cannot keep:
- **Email** is on the menu for **Approvals waiting on you**, **New website leads**, **Bookings on booking pages and team links** and **Overnight preparation**. Other kinds can reach you by **Email, once a working day**.
- **Email, once a working day** is on the menu for every kind.
- **Nudges from colleagues** has no **Off**. A colleague's words always reach you.

A row left with only one choice shows that choice as words, with no menu.

### What if this installation sends no notification email?
Then the page says "Email is not set up" above the rows. **Email**, **Email, once a working day** and the **Email summaries** reach no mailbox, and every notice still shows in the app.

A row offers neither **Email** nor **Email, once a working day**, unless it already holds one. A row that holds one says "Not sent while email is off. Shows in the app." **Nudges from colleagues** on **In the app** has no other choice left, so it shows those words. An admin also gets **How to set up email**.

Under **Email summaries**, one line says nothing is sent while email is off. Each row there shows your choice as words, and you cannot change it until email is set up.

### How do I save a change?
Pick a choice on one or more rows. Then choose **Save** in the bar at the foot of the page.
**Discard** puts every row back as it was.
Margince saves the rows one at a time. If it refuses one, the page says "“Approvals waiting on you” was not saved", with the name of the row it refused. Rows after it stay as you left them, and **Save** tries again.

A switch under **Email summaries** saves the moment you turn it, and needs no **Save**.

### What is the Browser notifications row?
The last section of the page, **On this device**, holds the **Browser notifications** row. It says whether this browser may show a due task reminder while Margince is open in a tab.
- Until you decide, the row offers **Allow**. Press it, then answer the browser's own question.
- Once allowed, the row says **On**. To turn it off, block notifications for this site in your browser settings.
- If the browser blocks them, the row says so and offers no **Allow**.
- If the browser cannot show notifications, the row says that. A due reminder still leads your Home and your Worklist.

This row needs no **Save**. Your browser holds the answer.

### Where are the morning brief and weekly review settings?
They sit on the same page, under **Email summaries**, between **What reaches you** and **On this device**. See [Your own settings](your-own-settings.md#how-do-i-change-my-notifications) for each row.

The **Morning brief** sends the deals that need you today and what Margince changed overnight. If **What reaches you** does not load, **Email summaries** waits under it until **Retry** brings it back.

### What does the morning email say about my deals?
The email reads the same deal list as **Home**, so a deal shows the same buyer, reason and date in both.

- **Deals that need you today** lists the deals in **Act now** and **Review**, up to five. Only deals you own are named; a deal you see through an account you own is not. Each line names the deal, the buyer, the sentence Margince wrote and the due time.
- **Margince suggests** names the one top suggested call, apart from the deals that need you. A day with one suggested call and nothing else still gets an email that names that call.
- A line ends with **Unchanged since the last email** when the deal reads the same as in your last morning email. The state, sentence, source, due time and action all match. An email that was started but never accepted by the mail service does not count.
- **and N more deals on Home** counts the deals the email does not name. A deal that you may neither call nor mail is not counted.
- On a quiet day, if you chose to get an email on quiet days, the email names the next review that Margince has planned.

The deals an email names are checked again just before it is sent. A deal that changed owner or standing since then is left out, or the email is built again.

Each deal line links to Home with that deal selected. A link in an old email opens the deal itself when Home no longer lists it.

Also called: email notifications, turn off emails, alerts, daily digest, email once a day, browser notifications, email not set up.
