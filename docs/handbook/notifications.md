<!-- prose:plain -->
<!-- describes: frontend/src/features/settings/notification-settings.tsx frontend/src/features/settings/notifications.queries.ts backend/internal/modules/notices/preference.go backend/internal/compose/bookingnotice/notice.go backend/internal/modules/notices/centre.go backend/internal/modules/notices/handlers.go frontend/src/features/settings/settings.tsx frontend/src/features/brief/briefdelivery.tsx frontend/src/app/notificationcentre.tsx frontend/src/app/notificationrow.tsx backend/internal/compose/morninghome.go backend/internal/compose/morningmailview.go -->
# Notifications

The **Notifications** page in Settings, under **You**, decides how each kind of notice reaches you. The choice is yours alone. No colleague, and no admin, can change it for you.

Every notice also stays in the notification center under the bell, whatever you choose here. A notice leaves the center once somebody else settles what it asked for, such as an approval a colleague decided.

### What does the notification center show?
The bell's number counts the notices you have not read. A kind you set to **Off** still lists in the center, but it adds nothing to the number and shows no dot.

Choose the bell to open the center. It starts on **Unread** while something waits, and on **All** when nothing does. Notices are grouped under **Today**, **Yesterday** and **Earlier**. Each one names its kind and when it came; point at the time to see the full date.

- Choose a notice to open what it is about. That also marks it read.
- Choose the check beside a notice to mark it read without opening it.
- **Mark all read**, at the foot, marks every notice read.
- **Notification settings**, the button at the top, opens this Settings page.

On a phone the center fills the screen.

### Which kinds of notice can I set?
<!-- opens: settings/notifications -->
The page lists these kinds under **Delivery by kind**. Each row has a short note and a menu of choices.

| Kind | What it tells you | Standing choice |
|---|---|---|
| **New website leads** | An accepted post from a website form on a lead or contact you own. The form admin must enable this notice. | **In the app** |
| **Customer chats handed to you** | A conversation plan handed you a WhatsApp, Zalo or Telegram chat to answer. The notice names the contact and the app, and opens the contact. | **In the app** |
| **Bookings on booking pages and team links** | A guest booked, moved or canceled a meeting with you. Colleagues on a team link get it too. The notice names the guest and the start in your own time, if you may open the guest. | **Email** |
| **Approvals waiting on you** | Somebody needs your decision before their work can go on. A colleague who named you on one of their team links counts too. | **Email** |
| **Project health set by the AI** | The AI marked a project of yours at risk, off track or back on track. | **In the app** |
| **Automation runs and errors** | A rule your company set fired, or could not. | **In the app** |
| **Lead first reply overdue** | A lead nobody has answered inside the time your team agreed. | **In the app** |
| **Mail capture** | A mailbox of yours cannot be read, or its mail has stopped coming in. | **In the app** |
| **System notices** | A time when the system is down, a limit reached, and anything else the installation has to tell you. | **In the app** |
| **Nudges from colleagues** | A teammate pointing you to a deal, a reply or work of yours that is waiting. | **In the app** |

The standing choice is what you get until you pick one. It follows the installation, so it can change for you until you choose. A choice you make stays as you made it.

### What do the choices mean?
The menu offers up to four choices:
- **Off**: no notice of this kind reaches you, except in the notification center.
- **In the app**: the notice waits where you already look.
- **Email**: Margince sends the notice as an email.
- **Daily digest**: the notices of this kind come in your daily digest.

Not every row offers every choice. Margince leaves out a choice it cannot keep:
- **Email** is on the menu for **Approvals waiting on you**, **New website leads** and **Bookings on booking pages and team links**. Other kinds can reach you through the daily digest.
- **Daily digest** is on the menu for every kind.
- **Nudges from colleagues** has no **Off**. A colleague's words always reach you.

### What if this installation sends no notification email?
Then the page says "Email is not set up" above the rows. **Email**, **Daily digest** and the **Email summaries** reach no mailbox, and every notice still shows in the app. A row offers neither **Email** nor **Daily digest**, unless it already holds one. An admin also gets **How to set up email**.

### How do I save a change?
Pick a choice on one or more rows. Then choose **Save** in the bar at the foot of the page.
**Discard** puts every row back as it was.
Margince saves the rows one at a time. If it refuses one, the page says "“Approvals waiting on you” was not saved", with the name of the row it refused. Rows after it stay as you left them, and **Save** tries again.

### What is the Browser notifications row?
The first row, **Browser notifications**, says whether your browser may show a due task reminder while Margince is open in a tab.
- Until you decide, the row offers **Allow**. Press it, then answer the browser's own question.
- Once allowed, the row says **On**. To turn it off, block notifications for this site in your browser settings.
- If the browser blocks them, the row says so and offers no **Allow**.
- If the browser cannot show notifications, the row says that. A due reminder still leads your Home and your Worklist.

This row needs no **Save**. Your browser holds the answer.

### Where are the morning brief and weekly review settings?
They sit lower on the same page, under **Email summaries**. See [Your own settings](your-own-settings.md#how-do-i-change-my-notifications) for each row.

### What does the morning email say about my deals?
The email reads the same deal list as **Home**, so a deal shows the same buyer, reason and date in both.

- **Deals that need you today** lists the deals in **Act now** and **Review**, up to five. Only deals you own are named; a deal you see through an account you own is not. Each line names the deal, the buyer, the sentence Margince wrote and the due time.
- **Margince suggests** names the one top suggested call, apart from the deals that need you. A day with one suggested call and nothing else still gets an email that names that call.
- A line ends with **Unchanged since the last email** when the deal reads the same as in your last morning email. The state, sentence, source, due time and action all match. An email that was started but never accepted by the mail service does not count.
- **and N more deals on Home** counts the deals the email does not name. A deal that you may neither call nor mail is not counted.
- On a quiet day, if you chose to get an email on quiet days, the email names the next review that Margince has planned.

The deals an email names are checked again just before it is sent. A deal that changed owner or standing since then is left out, or the email is built again.

Each deal line links to Home with that deal selected. A link in an old email opens the deal itself when Home no longer lists it.

Also called: email notifications, turn off emails, alerts, daily digest, browser notifications, email not set up.
