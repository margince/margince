<!-- prose:plain -->
<!-- describes: frontend/src/app/nav.ts frontend/src/app/shell.tsx frontend/src/app/palette.tsx frontend/src/app/palettesearch.ts frontend/src/app/paletterecents.ts frontend/src/app/paletterecents.reader.ts frontend/src/lib/paletterecents.storage.ts frontend/src/lib/searchkinds.ts frontend/src/lib/searchcommands.ts frontend/src/features/voice-knowledge/searchpanel.tsx frontend/src/features/voice-knowledge/search.tsx backend/internal/modules/search frontend/src/lib/keymap.ts frontend/src/lib/keyguard.ts frontend/src/app/palettehotkey.ts frontend/src/components/rowsignal.tsx frontend/src/design-system/listgrid.phone.tsx frontend/src/design-system/button.tsx frontend/src/design-system/tooltip.tsx -->
# What Margince is

Margince is a CRM. It is one place for the contacts you sell to, the companies
they work for, and the deals you are working on. It also holds the work you do
for them after the sale.

It is different from most CRM products in three ways.

### What is Margince?
Margince is a CRM. It is one place for your contacts, the companies they work for, the leads you are still checking, and the deals you are working on. It also holds the projects you do after the sale.

It is different from other CRM products in three ways. Your AI agents work inside it, under your own permissions. It fills itself in from your connected mailbox and calendar. And it says clearly when it does not know something, instead of guessing.

You reach everything from the sidebar on the left, or from the command palette with ⌘K (Ctrl+K).
Also called: Margince CRM, Gradion CRM.

## 1. Your AI agents work inside it

In Margince, AI agents work inside the CRM. Most CRM products add AI as a panel that sums up what you typed in yourself.

In Margince, an AI agent connects to your company and gets a set of actions with
fixed rules. It can look things up, draft replies, read a document for you, add
facts to a company and move a deal on. Margince records everything it does, and
names who or what did it.

The first rule fits in one sentence:

> An agent can do what the colleague behind it could do alone, and nothing
> more. Margince checks it against that colleague every time it acts.

An agent is nobody on its own. It acts for a colleague, with a passport
that colleague made and can take back. If you cannot see a record, neither can
your agent. If you may not do something, it cannot do it for you.

There is also a short list of things an agent can never do, whatever its
settings. It cannot, for one, approve a change that waits for a different
colleague. See [Agents, passports and what they may do](agents-and-passports.md).

[What the AI does, and what it does not →](what-the-ai-does.md)

## 2. It fills itself in

Margince fills itself in from your mail and calendar. You should not have to type into a CRM what you already wrote in an email.

Connect your mailbox and your calendar, and Margince files what comes in under
the right contacts, companies, deals and projects, by fixed rules. Where the
rules cannot decide, it asks you instead of picking.

[How conversations get in →](capture.md)

## 3. It tells you the truth about itself

Margince keeps "no" apart from "I do not know", and it says which one it means:

- When its documents do not cover a question, it answers **"Not covered by this
  set"** instead of making up something that sounds right.
- A Worklist with nothing in it says so: "Nothing is waiting on you."
- A field that was never changed says: "Set at creation and never changed. The
  audit log records no edits."
- A count taken from part of the data says it is partial, so you do not read an
  empty field as a fact.
- Where nobody knows where a value came from, it says "source not recorded"
  instead of leaving it empty.

Every sentence the AI writes carries the records it was written from. Every
field the AI fills carries the text it was read from. Every number in a report
adds up from records you can open.

## What it holds

Margince holds these kinds of record:

- **Contacts**: the humans you sell to
- **Companies**: the companies they work for
- **Leads**: prospects you are still checking, kept apart from contacts until you
  check them
- **Deals**: business on its way to won or lost
- **Projects**: the work itself, which starts during the deal and goes on after
  it

There is also the timeline of emails, calls, meetings, notes and tasks that runs
through all of them. And there are the documents that build up over time.

[What each one is, and how they connect →](records.md)

## Getting around

The Margince sidebar is the list of screens down the left of the app. **Home**
sits on its own at the top. Under it the screens are in three groups:

- **Records**: **Contacts**, **Companies**, **Leads**, **Deals**
- **Work**: **Projects**, **Filters and views**
- **Insights**: **Analytics**, **My progress** (**Team progress** for a manager), **Sales goals**

Settings is not in the sidebar: it is in the account menu at the top right. The
**Deals** row is the pipeline board; there is no separate Pipeline row. The
Worklist has no row of its own either; you open it from Home.

The sidebar has no counts or badges. The Worklist on Home shows those numbers.

### How do I get around the app?
To get around Margince, use the sidebar on the left. Or press ⌘K (Ctrl+K on Windows and Linux) to open the command palette, and type where you want to go.
1. Choose a screen in the sidebar, from **Home** at the top to **Sales goals** at the foot.
2. Open **Settings** from the account menu at the top right.
3. To hide the sidebar, choose **Collapse sidebar** at the foot of the sidebar, or press ⌘B (Ctrl+B). On a window from `701px` to `1024px`, the sidebar starts narrow until you choose **Expand sidebar**.

On a phone the sidebar turns into a bar at the foot of the screen. It holds **Home**, **Contacts**, **Deals**, the agent between them, and **More** for everything else.
Also called: navigation, menu, nav bar.

### Where is something in the sidebar?
Each Margince screen sits in one place in the sidebar, and you reach a few another way.
- Contacts, companies, leads and deals: the **Records** group.
- Projects, and saved filters and exports: the **Work** group, under **Projects** and **Filters and views**.
- Reports and the forecast: **Analytics**, under **Insights**.
- Results against your sales goal, and the goals: **My progress** (**Team progress** for a manager) and **Sales goals**, under **Insights**.
- The Worklist, tasks and approvals: **Home**.
- The pipeline: the **Deals** row, which is the board.
- Settings: the account menu at the top right, not the sidebar.
- Scheduled messages, offers and search results: no sidebar row. Open them from the command palette (⌘K).

### Why is a part of Margince, such as Leads or Deals, missing?
A part of Margince missing from the sidebar for everyone was turned off by whoever runs your Margince. They can turn off **Home**, **Contacts**, **Companies**, **Leads**, **Deals**, **Projects**, **Filters** or **Analytics** in the configuration file. A part that is off leaves the sidebar, the API and your AI tools. Its records and role grants stay, and come back when it is turned on again.
Also called: leads page gone, deals menu missing, feature turned off.

### Why can I not press a button?
A button you cannot press at the moment looks lighter than the others, and Margince says why. Point at the button, press it, or move to it with the Tab key. A small box then shows the reason, such as "This deal is archived and takes no changes." In a dialog or a menu the reason is a line of text instead. Most actions that your role never allows are not shown at all.
Also called: greyed out button, button does nothing, disabled button, action turned off.

### How do I see the last message on a contact, company or deal?
To see the last word on a record in Margince, open it and look at the card at the top of its **Overview**. Under the next step it shows what that step rests on. Else it shows the last call, meeting, mail or message, or the newest note, with who wrote it and when. Its link opens it.

Margince may change a deal and write a note about it. The card stops quoting that note once the change is undone. It also stops when someone later edits the same field. The card then shows the next newest thing said. The note stays in **History**.

The line at the top of that card says where things stand after the newest mail, meeting or note. An example: "In her last mail Anna Weber confirmed the plan and asked for the draft by Friday." Margince checks it each time an activity lands on a contact, company or project, and the **Margince** badge counts the activities it read. You see it only when you may open each of them; until then the card shows its own reading.
Also called: last message, most recent note, last update, last contact.

### How do I search for something?
To search Margince, click the search field **Search or ask Margince** in the top bar, or press ⌘K (Ctrl+K), and start typing.
1. Type a name, company, deal or any other word. Matches appear as you type, a few of each kind, under headings such as **Companies**, **Contacts** and **Emails**. A deal shows its amount, close date and stage. A lead or project shows its status, and a contact shows when you were last in touch.
   To see more of one kind, choose it in the **Show only** bar under the box. Each kind there shows how many matches it found.
2. Choose a result to open it, or choose **See all results for “…”** to open the full **Search results** page.
3. On that page, **Show all** beside a kind, or **Show only**, lists every match of that kind.

With the search box empty, **Recent** lists up to eight searches you ran and records you opened from the box, newest first. A record you opened from a search is saved as the record alone. Choose a search to put its words back in the box, or choose a record to open it. The list stays in this browser until you sign out. **Clear** erases it. A record appears only while you can still read it, under its current name.

With an empty box, Enter opens the newest recent item once the list has been checked.

For a typed search, Enter opens the row you moved to with the arrow keys. If you have not moved, Enter opens a screen or action that matches what you typed. If there is none, it opens a record whose whole name you typed, and if there is none, the **Search results** page. So Enter on part of a name shows the results instead of opening the first one.

At the end of the list, **Ask your documents** puts your words to your documents instead.

If no screen, action or record matches, the palette says **No matches for “…”.** and offers no results page. If record search fails, it says **Search failed**, and the screen commands still work. If one kind of record could not be searched in time, the palette and the **Search results** page still show the other kinds. They add one line naming that kind, such as “Emails and activities could not be searched for this word in time.” Adding another word helps.
Also called: find, look up, global search.

The **Search results** page keeps your words in the top bar search field. Click the field to
change them, or press its **✕** for a new search. Above the results, one button for each kind the
words found shows how many it found, such as **Companies 2** or **Emails and activities 5+**. A
number with + means that kind has more matches than the page shows. A kind that could not be
searched in time shows no number. Press a kind to show only that
kind, and **All** to show every kind again.

The results are one list in groups by kind, such as Contacts, Companies, Deals, Emails and
Activities. A record whose email address or web domain matches your words comes first, under
**Best match**. Each kind shows its best few matches, so a company stays on the page, whatever the
number of emails that name it. **Show all** under a kind with more shows only that kind. Press
**Load more** at the end of that list for more matches.

A company's name also finds the contacts who work there now, each with the line **Works at** and the
company's name. They come after the contacts whose own name matched. A result that came from a
connected system is marked **From a connected system**. A partner company has the line **Partner**
and the link **Open partner record**.

Each result has its name and one line under it, where the words you typed stand out. An open deal
shows its amount, its close date and its stage. A won or lost deal says so in place of its stage,
and shows no close date. A detail the deal does not have is left out.

An activity shows its kind, its date and one record it is on, such as
“Task · 28 Nov · Brandt Automotive GmbH”. An open task with a due date shows
that date instead, such as “Task · Due 3 Dec · Brandt Automotive GmbH”. A
task past its due date is marked **Overdue**, or with the number of days it is
late.

The record is a deal if it has one you can open, then a company, a contact, a
lead or a project. An archived record is skipped. If you can open none of
them, the line shows no record. An activity opens beside the results.

The last row, **Ask your documents**, asks your documents about the same words. If nothing matches,
the page says **No matches for “…”.**, may list close names under **Did you mean**, and still offers
**Ask your documents**.

An email is found by its subject and by the words its sender wrote. An email quoted under a reply
does not find it. Three cases still find an email through quoted text:

- A reply written between the quoted lines is searched whole.
- An email whose subject starts with `Fwd:`, `FW:` or `WG:` is found by the email it forwards. Older
  mail quoted under that one does not find it.
- An email stored before this rule keeps its earlier search words until Margince has gone through it.

When nothing matches, the **Search results** page offers **Did you mean** with up to five
names that are written close to what you typed. It lists only names you may open.
A long search term is cut short in the line that says nothing matched.

### What is the command palette?
The command palette is the Margince box that finds any screen, action, setting or record from one place. It opens over the page you are on, and its empty field reads **Search or ask Margince**.

A badge marks each screen and action. **Screen** marks a sidebar screen, and **Action** marks something it does (**New deal**, **Booking page**, **Keyboard shortcuts**). A record that matches what you typed sits under the heading of its kind, such as **Contacts**, and carries no badge.

It also lists every settings page you may open, and **Scheduled messages**. It knows other words for a page: "price" finds **Products and offers**, "password" or "dark mode" finds **Account**, and "reports" or "forecast" finds **Analytics**.

### How do I open the command palette?
To open the Margince command palette, press ⌘K on a Mac or Ctrl+K on Windows and Linux. It works from any screen while no dialog or menu is open.
You can also click the search field **Search or ask Margince** in the top bar, or press /.
Press ⌘K again, or Esc, to close it. Back, or a move to another page, closes it too.
Also called: quick search, command menu, Cmd K, Ctrl K, keyboard shortcut.

### What keyboard shortcuts does Margince have?
Margince has keyboard shortcuts for search, for moving between pages and for work on a record. Press `?` to see the full list, while single-key shortcuts are on and you are not typing in a field. The account menu always opens it, under **Help and feedback** → **Keyboard shortcuts**, and so does **Keyboard shortcuts** in the command palette.

On Windows and Linux, press Ctrl where this list says ⌘.

| Keys | What they do |
|---|---|
| `⌘K` or `/` | **Open search** |
| `?` | **Show keyboard shortcuts** |
| `C` | **Create record**. On a list such as Contacts, it opens the form for a new record of that kind. On any other page, it opens search with the **New …** actions. |
| `G`, then a key | **Go to** a page: `G` then `C` for Contacts, `G` then `D` for Deals, `G` then `S` for Settings. Point at a page in the sidebar to see its key. |
| `N` | **Log activity**, on a record |
| `T` | **Add task**, on a record |
| `M` | **Write message**, on a record |
| `J` or `↓` | **Next row**, in a list |
| `K` or `↑` | **Previous row**, in a list |
| `↵` | **Open row**, in a list where rows open, on the row you moved to |
| `X` | **Select row**, in a list where you can select rows |
| `J` | **Next record in list**, on a record you opened from a list, if there is one after it |
| `K` | **Previous record in list**, on a record you opened from a list, if there is one before it |
| `⌘↵` | **Save multi-line field** in a record field with many lines that you edit, **Send email** in the email editor, or **Submit dialog** in a dialog that holds a form |
| `⌘B` | **Show or hide sidebar** |
| `Esc` | **Close dialog or menu** |

A shortcut that is one key, with no ⌘ or Ctrl, never acts while you type in a field. It also does nothing while a dialog or menu is open.

`N`, `T` and `M` act only where the record shows the same button and you may use it. On a contact, `M` opens the button that writes to them, such as **Email** or **Message on …**. A project has no such button, so `M` does nothing there.
To turn off the shortcuts that are one key, see [Your own settings](your-own-settings.md#how-do-i-turn-off-single-key-shortcuts).
Also called: keys, shortcut list, keyboard, key for a page.

### Where is the handbook, and how do I ask it a question?
To ask the Margince handbook a question, type it into **Search or ask Margince** in the top bar and press Enter. You can also open it with ⌘K (Ctrl+K).
1. A question such as "How do I change my time zone?" gets the row **Ask the handbook: "…"** at the top. Enter asks it.
2. The answer shows above the records that match. It names the set it came from, and its numbers open the handbook page at the quoted line.
3. When the answer is a settings page you may open, **Open Settings → …** takes you there.
The handbook is in English, so questions in English work best.
Questions about CRM data, such as "How many deals did I win this month?", offer **Ask CRM data**.

The answer uses the same figures as Analytics and the same records the reader can open. It names
its source and period. Use **Open in Analytics** to check a figure, or open a record in the answer.

When the data cannot answer the question, the handbook is asked. A question neither can answer
still offers Analytics.

Also called: help, FAQ, knowledge base, ask Margince.

When the handbook does not cover a question, Margince asks your company's default document set next and says so. When neither covers it, you get **Not covered by this set** instead of a guess. To ask one set of your choice, choose **Ask your documents** under the search field. Pick a **Document set**, type in **Your question** and choose **Ask**.

### How do I ask Margince a question about a company?
To ask about one company, open the company and use **Ask about this company**, at the top of the details beside its tabs. On a phone, press it to open it. On a tab other than **Overview**, first press **All details**, the arrow beside the name.

It offers fixed questions (**What is open here?**, **Prepare for a meeting** and **What changed recently?**), answered from the records you can open. It takes no text of your own. For a question in your own words about how Margince works, use **Ask your documents** (⌘K).
Also called: company summary, meeting prep, what's going on with this account.

### Where is the Ask box?
The Margince Ask box is the search field **Search or ask Margince** in the top bar: type a question and press Enter. **Ask your documents**, the last row of the command palette (⌘K), opens a dialog where you pick the document set yourself.
That dialog answers from the one set you pick. It is the **Margince handbook** that comes with every installation, or a set filed under Settings → **Knowledge**.
On a company page there is a second, separate panel, **Ask about this company**, with fixed questions about that one company.
If the dialog says **No document sets**, there is nothing filed to search yet.

## Home and the Worklist

Home is where your day starts, and the way into the **Worklist**: the work that
waits on a human. That means decisions to answer, tasks to finish, copies of a
record to merge, and today's meetings. It also means deals going quiet, promises
you made, and what ran on its own during the night. Open it on Home with **Show
Worklist**. When there is nothing, the Worklist says "Nothing is waiting on
you." instead of showing an empty list.

## Words this handbook uses

**Company**: the word means two things, and the screen always makes clear which
one it means. Your *own* company is the tenant: all of your data in Margince,
and what a setting marked "Company" changes. A *company record* is a company you
do business with, listed under Companies.

**Installation**: the running copy of Margince your company uses. Whoever runs
it decides things like upload limits and whether sends need a second check. One
installation is for one company.

**Contact**: a human you do business with. The screen and the address bar both
say contact.

**Passport**: the key a colleague makes so an AI agent can act as them.

**Staged**: an action that has not happened yet, and waits for a human to
decide.

**Archived**: taken off the live lists, but still there. Margince archives
most things instead of deleting them. What really deletes data for good is a
short, clear list.

## Other words for the same thing

Margince uses one name for each thing. If you know it by another word, this
list gives the Margince name.

An opportunity is called a **deal** in Margince. Deals are in the **Deals** row of the sidebar, and the pipeline is the board on that screen.

An organisation, an organisation record, an account or a customer account is called a **company** in Margince. To add a new organisation record, open **Companies** in the sidebar, choose **New company**, enter the **Company name** and choose **Create**.

A customer or a client is a **company** you do business with, and the humans there are **contacts**. Margince has no separate customer or client record.

A prospect is called a **lead** in Margince. A lead is kept apart from contacts until you check it. Leads are in the **Leads** row of the sidebar.

A reseller, a referral partner or a channel partner is called a **partner** in Margince. That is a company you set up as a partner from its **More actions** → **Set up partner program**. A referral fee is its **commission**.

A proposal or a quote is called an **offer** in Margince. You create an offer from the **Offers** panel on a deal, and the price list behind it is called **Products and offers** in Settings.

A teammate or a colleague who signs in is called a **user** in Margince. You look after users in Settings → **Members**.

A knowledge base is called a **document set** in Margince. Document sets are filed in Settings → **Knowledge**.

The FAQ, the help or the handbook search is the search field **Search or ask Margince**: type a question and press Enter. **Ask your documents** in the command palette (⌘K) asks one set you choose.

A to-do list or a task inbox is called the **Worklist** in Margince. It is on **Home**.

An API key or an access token for an AI agent is called a **passport** in Margince. You create one in Settings → **AI assistants**, under **For developers**.

Your writing style or tone is saved as a **writing profile** in Margince. You set it up in Settings → **Writing style**.

A theme, dark mode or light mode is called **Appearance** in Margince settings, and **Theme** in the account menu.

A workspace or tenant is your own **company** in Margince: everything a setting marked "Company" changes.

## Where it runs

Margince can run as a hosted service, or on your own servers. It can also run all
on one computer, the AI model too, for teams whose data cannot leave the
building. What this handbook says holds the same in all three.

Its license is BUSL-1.1, and you get the source.

### Is there a Margince mobile app?
There is no Margince app to get from an app store. Margince runs in the browser on a phone and on a computer. On a phone, a bar at the foot of the screen holds **Home**, **Contacts** and **Deals**, the agent between them, and **More** for everything else.
To drag a card on the **Deals** or **Leads** board on a touch screen, hold it for a moment until it lifts, then move it. On a deal, the card's **…** menu and the **Stage** ladder do the same; on a lead, the **Lead status** ladder does.
Also called: iPhone app, Android app, phone app, use Margince on mobile.

### What does the Signal column say?
The **Signal** column on **Contacts**, **Companies**, **Leads** and **Deals** gives each row the one fact that most needs you. A fact that asks you to act is a mark in colour; the rest is plain text.
- **Contacts**: the time since the last activity, such as "Touched 3 days ago" or "Touched yesterday". After 14 days with none it says "Quiet 15 days".
- **Companies**: the time since the last activity, or "Quiet 64 days" once the company is **Dormant** or **Inactive** under the **Activity** filter's rule. An inactive company with no activity says "Never touched". See [Companies that have gone quiet](quiet-companies.md).
- **Leads**: first the reply time, such as "Reply due in 1 hour" or "Reply overdue 1 day". Then the next step, with its day and subject, or "Overdue 3 days" once its day has passed. Else the time since the last activity.
- **Deals**: "Stalled, idle 64 days" for a stalled deal. Else the time since the last activity. An open deal nothing has happened on says "Never touched" in colour; a won or lost one reads "Not set".
Also called: last activity column, next step column, last signal, going cold.

### What does a list show on a phone?
On a phone or a narrow window, most record lists show each record in two lines. Line 1 has the company's logo or a picture made from the contact's or lead's name, its name and at most one mark. Line 2 has a few facts, and a fact the record does not have is left out.
- **Contacts**: job title and employer, and the signal as the mark.
- **Companies**: the industry, or the place when no industry is on file, and the signal as the mark.
- **Leads**: the company, status and signal, and the score as the mark.
- **Projects**: the customer, and the phase as the mark.
- **Deals** table: the company, stage, close date and signal, and the amount as the mark.
- **Partners**: the kinds and certification, and the stage as the mark.
The other columns are not shown. Open the record to see everything, or use a wider window. On these lists **View** has no **Columns** step, so your columns do not change these rows. Other tables, such as the members of a list, show every column, each value with its label.
Also called: mobile list, small screen, phone layout.

## Where to go next

If you are a new user, read [Contacts, companies, leads, deals and
projects](records.md) and [Leads, deals and projects](leads-deals-and-projects.md),
then [The pipeline](the-pipeline.md).

If you are setting the product up, read [Settings](settings.md) and
[Seats, roles and who can see what](seats-roles-and-access.md) first, then
[Capture](capture.md).

If you look after the law and privacy, go first to
[What is kept, what is destroyed](retention-exports-and-deletion.md).
