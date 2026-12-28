<!-- prose:plain -->
<!-- describes: frontend/src/features/automations backend/internal/modules/automation frontend/src/app/settings frontend/src/features/settings frontend/src/lib/settingscatalog.ts frontend/src/lib/settingscapability.ts frontend/src/App.settings.tsx backend/internal/platform/settings backend/internal/modules/identity/internal/policy/defaults.go backend/internal/modules/contacts/contactcasesettings.go -->
# Settings

### How do I open Settings?
To open Settings in Margince, open the account menu at the top right of the screen and choose **Settings**.
Settings opens on **Overview**, which lists every page you can open. The page list down the side is in groups: **You**, **Company**, **People**, **Sales**, **Data**, **AI**, **Compliance** and **System**.

A long page splits into tabs at its top, such as **Booking links**, **Availability** and **Guest page** on **Meetings**. Each tab has its own address, so a link can open one tab.
To go right to one page, press ⌘K (Ctrl+K) and type its name, or the name of a setting on it. Or type into **Search settings** at the top of the settings list. When the page was found by one of its settings, **Search settings** shows that setting under the page name. When it finds one page, Enter opens that page.

### What settings pages are there?
Margince Settings puts its pages in these groups:
- **You**: Account, Notifications, Meetings, Writing style, AI assistants, Connections.
- **Company**: Company profile, Sign-in and security.
- **People**: Members, Teams, Roles and permissions, Seats and license.
- **Sales**: Deals, Leads, Partners, Records and fields, Products and offers.
- **Data**: Mail capture, Integrations, Website forms, Knowledge, Data import, Automations.
- **AI**: AI models, AI tool access, AI usage, AI call log.
- **Compliance**: Privacy and retention, Jurisdiction, Audit log.
- **System**: System health, [Configuration](configuration.md), Extensions, Reset data, About Margince.

- **Pipelines**, **Acquisition sources**, **Loss reasons** and **Outcome reviews** are tabs of **Deals**.
- **Fields**, **Tags** and **Responsibility roles** are tabs of **Records and fields**.
- **Capture activity** is the **Activity** tab of **Connections**.

You see only the pages your permissions open. **About Margince** is open to everyone. The Reset data page appears only where the installation turns it on.
### Which settings page do I need for my own account?
- Change your password, display name, profile picture, email signature, language or theme (appearance): **Account**.
- Turn on two-step sign-in, with a code from your phone: **Account**.
- Set when customers can book you, and share your booking link: **Meetings**, in **When people can book** and **Booking links**.
- Set up how your drafts sound: **Writing style**.
- Choose how each kind of notification reaches you, and whether the morning brief and weekly review come by email: **Notifications**.
- Connect your AI tool, such as Claude or ChatGPT, or create an API key for a script: **AI assistants**.
- Connect your mailbox or calendar, or import from LinkedIn: **Connections**.
- Keep a sender out of capture, release a held thread, or see why an email did not come in: **Connections**, on the **Activity** tab.
See [Your own settings](your-own-settings.md) for each one step by step.

### Which settings page do I need for colleagues and the company?
Things for the whole company in Margince each have one settings page.
- Ask a colleague in, change a user's role, turn a user off: **Members**.
- Create a team or change who is in it: **Teams**.
- Create, rename, narrow or archive a role: **Roles and permissions**.
- See how many seats are in use: **Seats and license**.
- Change the company name, time zone, base currency, date format, time format or exchange rates: **Company profile**.
- Set up single sign-on, the Google and Microsoft apps or the app an extension signs in to, or require two-step sign-in: **Sign-in and security**.
- Mark your own email domains, or refuse a domain: **Mail capture**.
- Set up webhooks, a provider of contact data, the accounting source, or the company's Telegram bot: **Integrations**.

### Which settings page do I need for sales and data?
Sales and data settings in Margince each have one page.
- Change deal stages: **Deals**, on the **Pipelines** tab.
- Lead origins, reasons to drop a lead, and the first-reply target: **Leads**.
- Where a deal came from: **Deals**, on the **Acquisition sources** tab.
- The stages a partner program moves through: **Partners**.
- Won and lost questions: **Deals**, on the **Outcome reviews** tab.
- Add a custom field: **Records and fields**. Rename a tag on every record: its **Tags** tab.
- The price list, rate card and offer templates: **Products and offers**.
- Turn each question sent from a form on your website into a lead: **Website forms**.
- Upload a document set to ask questions of: **Knowledge**.
- Import companies, contacts or leads from a ZIP of CSV files or one CSV: **Data import**.

### Which settings page do I need for AI, compliance and the system?
AI, compliance and system settings in Margince each have one page.
- Which model does which work, and provider keys: **AI models**.
- Which AI tools may connect over MCP, and their clients: **AI tool access**.
- Rules that do an action when something happens: **Automations**.
- The monthly AI allowance and what was used: **AI usage**. Each call that ran: **AI call log**.
- Consent purposes, how long records are kept, and privacy requests: **Privacy and retention**.
- Who did what, and when: **Audit log**. An admin can turn off `Security monitoring` in the installation settings. It starts on. When off, new sign-ins and requests leave no log and new sessions keep neither address nor browser. Old entries, locks and records of changes to credentials and settings stay.
- Jobs that run in the background, and building the search index again: **System health**.
- Add-ons and what they may reach: **Extensions**.

### Why can't I see a settings page?
A Margince settings page you cannot see is one your role's permissions do not open, or one your installation has not turned on.
1. Type its name into **Search settings**, or press ⌘K (Ctrl+K). A page you may only read is still listed on **Overview**, marked with a lock.
2. If you open its address and it is not yours, the page says so and keeps the address. You can send that address to an administrator.

Only an administrator can change your role or permissions, in **Members**.
Also called: settings missing, no access to settings, greyed out.

The settings list down the side shows what you can change. A page where every control is closed to you is not in it, but you can still open it. Overview lists everything you can open, in the same groups as the side list, with **You** first. A page you can read and not change has a lock there, which says **Read-only** when you point at it. The page says so once at its top: "Your role cannot change these settings."

### Why can't I change a setting?
A setting is locked when whoever runs the installation set it outside the app. The control is turned off, and a line under it says where the value comes from. For the daily limit on **Mail capture**, it can read:
- "Set by MARGINCE_CAPTURE_AUTO_ENRICH_DAILY_CAP (environment). Change it there."
- "Set by MARGINCE_CAPTURE_AUTO_ENRICH_DAILY_CAP in .env.local. Change it there."
- "Set by capture.auto_enrich_daily_cap in margince.yaml. Change it there."

Ask whoever runs the installation to change it there, or to remove it so the app can change it again. The [Configuration](configuration.md) page lists every setting and where its value comes from.
Also called: locked setting, greyed out setting, read-only field.
## Whose settings are you changing?

Every Margince settings page carries a badge beside its heading. It says who a change there touches:

| Badge | What it means |
|---|---|
| **Only you** | Your own seat. Nobody else sees any change. |
| **Company** | Everyone in this company. |
| **Installation** | The whole installation, such as sign-in, seats and which model does which work. |
| **Mixed** | The page holds settings of more than one kind. Read the card. |

Two pages are **Mixed**, each for a clear reason. *Connections* sits with your own settings, but its **Activity** tab carries one card that holds for everybody. *Integrations* holds a provider setting for the whole installation beside settings for the company.

On *Connections*, the row showing the company's email sharing rule is marked **Whole company** and offers no control: change it on **Mail capture**.

The pages under **You** are on [Your own settings](your-own-settings.md).

# The rest of settings

The rest of Margince settings is in the groups after **You**. Which pages you see, and whether you can change them, follows your role. The table at the end sums it up.
## Company profile

The Company profile page in Settings (group **Company**) holds your own company's name, currency and business facts. Its tabs are **Profile**, **Legal entities**, **Regional and calendar**, **Money** and **Email defaults**. It is an administrator's page: Admin and Ops reach it, and a sales seat does not. **Profile** shows only to the Admin role, so for anyone else the page opens on **Legal entities**. Sign-in and the Google and Microsoft apps have their own **Sign-in and security** page in the same group.

The company's name is the **Company name** row under **Business context**. Saving it there also renames the installation, so sign-in, offers and the data reset show the new name. **Installation** and **Currency** hold the company time zone and base currency, which Admin and Ops change. On the **Installation** card, three **Calling** switches (**WhatsApp chat**, **Telegram chat** and **Zalo chat**) show or hide the chat links beside phone numbers. All three are on by default, and only Admin and Ops can change them. See [How do I call a contact?](records.md#how-do-i-call-a-contact).

The company's logo heads the mail Margince sends as your installation: daily and weekly emails, notifications, invitations and password resets. Under it is a small "Powered by Margince" line. Without a logo, and on privacy notices, the company name stands in its place. Mail you send from your own mailbox carries your signature instead. The logo is set on the **Brand** card, where **Edit** under the **Wide logo** or the **Square icon** uploads or removes it.

The **Show individual performance** switch, on the **Forecast** tab of **Deals**, decides whether anyone sees a colleague's figures. See [Can we stop Margince from showing each colleague's performance?](compliance.md#can-we-stop-margince-from-showing-each-colleagues-performance). The **Forecast** card on that tab holds one switch, **Let the forecast correct itself**. Off, each open deal counts at the probability typed on its stage. On, the forecast learns from deals that closed. See [How the forecast learns](forecast-learning.md).

**Date format** and **Time format** sit on the **Installation** card too, and set the notation for formatted dates and times across the interface. For dates the choices are **Use interface language**, **DD.MM.YYYY · 23.09.2026**, **MM/DD/YYYY · 09/23/2026** and **YYYY-MM-DD · 2026-09-23**. For times they are **Use interface language**, **24-hour · 17:30** and **12-hour · 05:30 pm**. Native date fields use the browser's own date picker and date format. Stored dates and time zones stay the same.

**Currency rates** are the exchange rates that turn money in another currency into the base currency. A new rate usually starts today or later. A past date works in two cases: the currency has no rate yet, or the date is before its first rate. A rate dated today can be corrected the same day. An older rate never changes, so a new rate never changes a figure that a past month already had.

Seeing the rates needs the permission to read exchange rates. The Admin and Ops roles hold it by default, and a custom role can get it too. Choose **Remove** on a currency's row to take it off the sheet. Deals in that currency then show no base value until you set a rate again, and figures already calculated keep their rate. The base currency changes only once every currency is removed, and never after a closed deal or sent offer has frozen a rate.

**Company context** is what Margince knows about your own company, where it read it, and a place to tell it facts yourself. Only an Admin sees this card and edits it; Ops finds the page without it.

### How do I add a second company we work under?
<!-- opens: settings/company -->

**Legal entities** lists the companies you work under, each with its **Country** and **Jurisdiction**. Every installation starts with one, marked **Default**. It takes its name, address, VAT ID and logo from the company profile, so you change those on the company form. Its legal name is the one confirmed on the company profile, and until there is one its row says **From the company profile**. Its **Country** is the one chosen on **Settings → Compliance → Jurisdiction**. A colleague nobody has assigned works for the default, and a colleague's booking page shows the company they work for.

An Admin adds another with **New legal entity**: its name, legal name, **Country** (where its address is) and **Jurisdiction** (the law it follows). Of the roles Margince ships, only Admin may change them, and a custom role can be given that permission too. Every other role sees the list and cannot change it. The ones you add can also say what they sell and to whom. On a company you can then choose which of them its fit rating is measured against. A new offer is issued by the company its writer works for; see [Offers and the rate card](offers-and-products.md).

To change one, open the menu on its row and choose **Edit**. The form holds its address, VAT ID, register entry, **Bank details**, document language, imprint, mail signature template, what it sells and its logo. **Save** stores only what you changed. A logo is stored as soon as you choose it with **Edit** and **Upload logo** under the logo. For the default the form holds only its **Bank details**, document language and imprint. It shows the law of the default, which you choose on **Settings → Compliance → Jurisdiction**.

**Archive** in the same menu moves one to **Archived**, where nobody can be assigned to it, and the default cannot be archived. Margince also refuses while colleagues still work for it or companies are rated against it. It then says what to change first. **Archived** shows above the list once one is archived, and **Restore** in a row's menu there puts it back in use. Restore is refused while another company in use, or the company profile, has its name, so rename that one first. Once there are two, the **Members** page shows a **Legal entity** column, where an Admin chooses which one each colleague works for.
## Sign-in and security

The Sign-in and security page in Settings (group **Company**) holds how members sign in to the installation, and the Google and Microsoft apps. Admin and Ops change it; Management can read it.

### How do I require two-step sign-in for passwords?
<!-- opens: settings/authentication -->
To require Margince two-step sign-in for password sign-in, open Settings → **Sign-in and security** and turn on **Require second factor for passwords**. Margince asks you to confirm first.

Google and Microsoft manage their own MFA; this setting does not require Margince MFA for provider sessions. Older sessions keep the password rule until the member signs in again.
A member using a password session without two-step sign-in must set it up before opening other pages.
Members who already use it go on as before, with their own phone app.
The switch keeps its setting when someone resets data.
Also called: require MFA, password MFA.

### How do I offer sign-in with Google or Microsoft?
To offer sign-in with Google or Microsoft in Margince, set up that company's app on Settings → **Sign-in and security** → **Sign-in apps**.
1. Choose **Set up Google app** or **Set up Microsoft app**. The panel lists the addresses Google or Microsoft sends people back to: add each one to the app there.
2. Enter the **Client ID** and **Client secret**, then choose **Save Google app** or **Save Microsoft app**.
3. On the **Sign-in methods** tab, check that **Continue with Google** or **Continue with Microsoft** is on.
A provider that is on but has no app yet says that it is not on the sign-in screen. It links to where you set up its app.
Also called: single sign-on, Google login, Microsoft login.

## Members, Teams, and Seats and license

The Members, Teams, Roles and permissions, and Seats and license pages sit in the Settings group *People*. There is one page each: the list of members, the list of teams, the roles, and the seat count with the license beside it. **Roles and permissions** also holds **Shared merge reviews**, off at the start, which only an admin can turn on. Then an owner of one contact in a group of possible duplicates may merge the whole group, with the copies their colleagues own. Two possible duplicates need no setting: each owner may merge their own record into the other. See [what a merge keeps](seats-roles-and-access.md#what-a-merge-keeps-and-who-may-merge).

**Members** lists everyone with a seat, and what each one can open. Here you ask colleagues in, change a role, turn a user off and turn them on again. Only a role allowed to see users sees this page: Admin by default, or a custom role given that permission. Every seat can still look a colleague up in the lists for sharing and for picking an owner on a record. An Admin also picks a member's teams here, and a team name nobody has yet creates that team.

**Teams** holds who is in each team, which decides who can open records shared with a team. Every member can open it and read how many are in each team, but only a role that may see users reads the names. Create one, archive or restore it, and open a team to add or remove its members. Being in a team gives no access on its own, with one exception. A **Team lead** reads and works their team's records, so for them a team is what "their team" means. For every other built-in role, a team counts when a record is shared with it (see [Seats, roles and who can see what](seats-roles-and-access.md#row-scope-which-records-not-which-kinds)).

**Seats and license** shows how many seats the installation may use against how many are in use. See [the licence](seats-roles-and-access.md#the-licence).

## Integrations

The Integrations page in Settings (group **Data**) shows what the installation is connected to, as against what one colleague connected. **Contact data** is a licensed provider of contact data, with its budget and a policy for how often it refreshes the data. **Accounting source** connects the system your invoices come from and links its customers to companies; see [Contracts and invoices](contracts-and-invoices.md#how-do-i-connect-my-accounting-system). **Webhooks** send a signed message to another system when events you picked happen, and you can look at each one sent and send it again. How to set one up, such as a message to a chat channel when a deal is won: [Sending events to other tools](sending-events-to-other-tools.md).

**Messaging accounts** has two groups. **Team messaging service** chooses Dispact, Slack or Microsoft Teams for shared channel links in its **Company service** card, with that service's shared setup. See [How do I open messaging settings?](messaging-apps.md#how-do-i-open-messaging-settings). **Customer messaging** holds the accounts customers write to. Each connected account is one line that opens to its details, an account that needs attention starts open, and **Expand all** opens every account. Your own Messenger sign-in sits apart under **Connections**, **Messenger**; see [Messenger](messenger.md) for sending as yourself and [Chat channels](chat-channels.md) for record history and automatic posts.

**Telegram bot** is the one bot that sends and receives messages for the whole company, a row of the **Telegram** card under **Customer messaging**. Admin and Ops connect or change it. Until it is connected, the card's **Telegram Business** row shows **Not set up**. Its **Set up** shows, greyed out with "Set up the Telegram bot first.", only to a role that may both connect and change messaging accounts. Once it is connected, a role that may not change messaging accounts sees the bot's row but not the **Telegram Business accounts**. On an installation without messaging channels, the **Telegram bot** row shows **Not available**, and the **Telegram Business** row is not shown.

Forms on your website have a page of their own, **Website forms**; see [Connecting your website](connect-your-website.md). **Shared mailboxes** are mailboxes no one user owns, such as sales@, each read by one team. Only admins connect one, change its team or whether its mail is held or shared, import its older mail, or disconnect it. See [Shared mailboxes](who-can-see-an-email.md#shared-mailboxes).

The **Customer messaging** group of **Messaging accounts** connects company accounts and chooses the team that reads their messages. **Add customer channel** there takes you through one channel step by step, checks what it can, and ends with a test message. Each channel then has its own card, whose **Set up** on a **Not set up** row opens the same steps. That holds for a role that may connect and change accounts; one that may only connect gets the Telegram bot's own token form. **Connect with Meta** for WhatsApp returns from the Meta login to the number pick; it needs the **Meta app for WhatsApp** row. See [Connecting WhatsApp and Zalo](connecting-whatsapp-and-zalo.md).

## Extensions

The Extensions page in Settings (group **System**) lists the add-ons your installation was built with, and what each may reach. You cannot add one from inside the app. Each add-on names what it is for, its release, and the kinds of record it adds. It also says **Ready** or **Needs setup**. Admin and Ops both reach the page.

Needs setup names what is missing: a company key under **Integrations**, or the add-on's sign-in app under **Sign-in and security**. A key each person connects for their own account does not count. Removing an add-on does not delete its keys. If an add-on's screen shows nothing, give a role access to it here with its switches. The built-in roles start with no access to an add-on's records. An add-on that adds no records, such as a set of rules for one place, is listed with nothing to give.

## Mail capture

The Mail capture page in Settings (group **Data**) decides what comes into the CRM. Its tabs follow the order mail meets the rules: **Sharing and sync**, **Domains**, **Enrichment** and **Internal mail**.

**Mail sharing and sync**, on the first tab: whether captured mail is shared with colleagues, and how often each mailbox syncs. It holds for everybody, so it lives here. Your own **Connections** page shows the current sharing setting on a row marked **Whole company**.

The same card sets how much each Margince check handles in one run. **Held threads reviewed per run** takes 1 to 200 and defaults to 40, and **Senders judged per run** takes 1 to 1000 and defaults to 200. **Messages labeled per run** and **Messages checked for a reply per run** take 1 to 2500 and default to 500. What a run leaves over waits for the next run. Raise a number when new mail stays hidden or without a label for longer than the run schedule, which System health sets. Mail in a mailbox set to *Held until checked* waits for the thread review ([Who can see an email](who-can-see-an-email.md)).

**Own email domains** are the domains that belong to this company. Mail between colleagues is skipped by default. An Admin can add a mailbox and its folders under **Internal operational mail**. That mail stays with its participants. See [Capture](capture.md) for the source and history choices. Take note: no mailbox offers again the mail skipped while a domain is on this list.

**Enrichment.** Whether Margince fills in facts on captured companies by itself.

**Consumer mail domains.** Which domains count as personal mailboxes, such as a free mail service. Margince comes with the list; you can add a missing domain or change a wrong entry. What happens to mail from them is in [Capture](capture.md#who-the-message-belongs-to).

**Refused domains.** Which domains this installation will not make a company for, and what decided each one: a model result, an automatic rule, or a human. Letting a domain back in makes Margince decide again whether it is a company.

## The Sales group

The Sales group in Settings has one page per subject. There are the fields a record carries, the stages it moves through, and the lists of choices it picks from. And there are the priced things that go on an offer.

- **Deals**, on its tabs:
  - **Pipelines**: the stages a deal moves through, for the whole company. See [The pipeline](the-pipeline.md#pipelines-and-stages).
  - **Acquisition sources**: the business channels a deal can come from. Lead origins, which record where a lead came from, are separate.
  - **Loss reasons**: the reasons a seller picks when a deal is lost.
  - **Outcome reviews**: questions a seller answers when a deal is won or lost. Each outcome asks one template at a time; you can add templates and turn them on or off.
  - **Legal review**: whether a stage waits for legal. See [Legal review](legal-review.md).
  - **Forecast**: how the forecast counts open deals, and whether anyone sees a colleague's figures.
- **Leads**: lead origins, reasons to drop a lead, and the first-reply target, which is off by default. Origins add or take away score points.
- **Partners**: the partner stages and what each one means. See [Partners and commission](partners.md#how-do-i-change-the-partner-stages).
- **Records and fields**, on its tabs:
  - **Fields**: the custom columns this company keeps on top of the ones every installation has. See [Contacts, companies, leads, deals and projects](records.md#custom-fields).
  - **Tags**: tags everyone shares. Renaming a tag here renames it on every record.
  - **Responsibility roles**: what a colleague or team looks after on a company, deal or project. A role gives no access to the record; the owner keeps the responsibility for it.
    Each role is marked **Built-in** when it comes with Margince, or **Custom** when someone added it. When you create one, you choose what it applies to and who can hold it. You turn a role off with its switch instead of deleting it, so a record that carried it still reads well.
- **Products and offers**: what this company sells, and the templates an offer starts from.

Every seat can read all of them. All but one are for Admin and Ops to change, so for most seats they appear on **Overview** marked with a lock. A sales seat writes **Products and offers**, which stays in its side list. A tab a seat can only read says so at its top.

## AI usage, AI models and AI call log

The AI group in Settings has the pages **AI models**, **AI tool access**, **AI usage** and **AI call log**. **AI models** has the tabs **Providers**, **Model tiers**, **AI tasks**, **Prices** and **Rules**. **AI usage** has **Allowance**, **Agent limits** and **Spend**. Under **Spend**, **Private mail assessment** counts decision calls and review calls for each month, and **Review calls** includes **Cached reviews**. **Decisions without error** is the share of decision calls that ended with no error, so it drops when the decision model fails or times out. One email can need several calls, and the counts do not show how often the model was right.

**Model routing**, on **AI models**, shows which model does each kind of work, listed by activity. What you see is the current setting; **AI call log** shows what ran. Settings that several kinds of work share sit under **Advanced**, and changing one can move several kinds of work at once. Prices show the cost of the text sent in and the text that comes back, per million tokens. To know where data goes and what it costs, check the model and provider shown on each row, not the tier name.

Each row in **AI tasks** names its tier. Its name opens what it does, the key it runs under, its state, what it does when the provider is down, and **View calls**. The task's sheet, **AI usage** and **AI call log** name a task the same way. Opening the row sets how hard it reasons, and its time limits. Search and retrieval has neither: set its model under **Model tiers**.

Changes start to work in about 60 seconds; a call already running keeps its old setting. An extension can change the text a call sends to the model. The call in **AI call log** then shows **Extension override**, with the extension's name and its reason. **Technical details** there holds the **Override hash**, a code for the exact text.

**Providers** lists each provider's key, and where Margince reaches it: a host, OpenRouter hosts, or a Vertex place. A second badge shows when a provider is not answering. See [AI providers](ai-providers.md).

## Automations

**Automations** is in the **Data** group. Its tabs are **Your automations** and **Starter library**. The person under **Authorized by** sets which actions a rule may take. Each run checks their current access.

Rules show **Needs setup**, **Needs attention**, **On** or **Paused**. Their run history keeps each result. For website questions, use [questions from your site](connect-your-website.md#who-handles-questions-from-a-form). List rules are in [Lists and filters](lists-filters-and-views.md#can-an-automation-act-on-a-live-list).

Choose the group, recipient and task title before turning on a rule. **Prepare for a renewal** also needs a date field and reminder days. **Repeat each year** is optional. Its preview shows dates and records missing a date.

Review the first run of a date or quiet-record rule: records already in its group can get work. Preview reads only what both you and **Authorized by** may read. Event rules start **From now on**; **Historical preview unavailable** means they cannot count past events.

A stage rule needs its pipeline and stages. With a saved time zone, task deadlines end on the chosen local day. Existing rules without one keep their old deadline.

**Monthly AI allowance**: Admin and Ops set it; Management can read it but not change it. The default is 12 million tokens each month for each full user who is active, shared by the whole company. It is one company total measured in tokens, with no limit per user and no money limit. You can set a fixed company total instead of the sum, which does not delete the number per user under it. With no users that count, the sum counts one.

The allowance starts again at the start of each calendar month, UTC. At **80%**, work moves to lower tiers; the model can stay the same where two tiers use the same model. At **100%**, AI work in the background waits, and work you ask for uses the lowest tier. Search indexing keeps running, and still counts.

When someone sets a higher allowance, three kinds of waiting work run on the next pass, if the provider answers. They are reads of a company's site, company checks and voice builds. The waiting counts cover only those three kinds of work. Work asked for by someone who lost their access waits until that access comes back.

Look at a preview of an allowance or model change before you save it. Margince refuses a save if the stored setting has changed after your preview, so you never save against an answer you did not see.

**AI usage** and **AI call log** show "AI spend this month against the allowance", and "each model request and its response". **AI usage** also holds the agent passport allowances, and how much each user's agents used. [How much an agent may do](agent-allowances.md) says how they work. Anything that failed for good stays in view in **Background jobs**, on **System health**, instead.

## AI tool access

The AI tool access page in Settings (group **AI**) holds which AI tools may connect to Margince over MCP, and how. It has the switches, the list of MCP clients, and how long a connection's token lasts. Admin changes it; Management and Ops can read it, and Ops can also set how long a token lasts. Each user connects their own tool under **AI assistants**.

### How do I let Gemini through work or school connect?
To let Gemini through work or school connect to Margince, register it as a client on Settings → **AI tool access**.
1. Under **MCP clients**, choose **Register a client**.
2. Name it, pick **Gemini Enterprise** from the list under **Redirect URIs**, and choose **Register client**.
3. Copy each value Margince shows into the Gemini form, since it shows the client secret only once.
4. In Gemini, turn on PKCE if the form offers it, choose **Verify Auth**, then **Continue**.
5. Pick a **Multi-region** location, name the data connector, and choose **Add**.
6. Turn the connection on, since Gemini adds it turned off.
Also called: Gemini Enterprise, client ID and secret, OAuth client.

### How do I choose how AI tools may connect?
To choose how AI tools may connect to Margince, use the switches under **How MCP clients may connect** on Settings → **AI tool access**.
**Accept a tool's published identity** is how Claude, Codex and ChatGPT connect first, and **Let tools register themselves** is the older way.
Turning one off stops new sign-ins through it, and tools that are already connected go on working.
A switch that is off and locked was turned off by whoever runs your installation.
Also called: DCR, CIMD.

### How do I turn off one AI tool for everyone?
To turn off one AI tool for everyone in Margince, open **MCP clients** on Settings → **AI tool access** and choose **Disable** in its menu.
It stops at once, for everyone who connected it, and **Enable** lets it in again.
**Delete** ends every connection through it, but the tool can come back, so use **Disable** to keep it out. For a tool that signed up on its own, also turn off **Let tools register themselves**, which stops new sign-ins for every tool that did.
If a tool your admin turned off asks you to sign in, Margince says it cannot connect and to ask your admin.
Also called: block an AI tool, remove a connector.

## Knowledge

The Knowledge page in Settings (group **Data**) holds your company's **Document sets**: groups of documents this company can ask questions of. Answers use only filed documents, and Margince refuses questions they do not cover.

The **Margince handbook** is always one of them. It is filed with every installation and updated with each release. **Data import** is its own page in the same group.

To ask a document set a question, open the command palette with ⌘K (Ctrl+K) and choose **Ask your documents**. See [Documents and files](documents-and-files.md#document-sets--asking-your-documents-questions).

## Privacy and retention

The Privacy and retention page in Settings (group **Compliance**) holds consent, how long records are kept, and privacy requests, each on its own tab. The **Audit log** is its own page beside it, because the two need different permissions.

Between them they hold:

- **Consent purposes**: you can only add. Once you create a purpose, you cannot rename or remove it.
- **Retention**: how long each kind of record is kept, and what happens when its time runs out.
- **Requests**: one panel with three lists. **Privacy** holds requests from a
  contact about their own data, with their due dates. **Corrections** holds the
  changes contacts sent through the link they were emailed. **Held** holds what the law makes
  Margince keep after an erasure.
- **Disclosure duties**: contacts whose details came from someone else, and whether they have been told yet.
- **Audit log**: every action, and who did it.

Admin and Ops can see Retention and the **Held** list. The audit log and privacy requests each need their own permission. Only the Admin role holds them by default, because they name everyone who acted and everyone who asked. All the detail is in [What is kept, what is destroyed](retention-exports-and-deletion.md).

## System health, Data import, and Reset

System health and Reset data sit in the **System** group, and Data import in **Data**. **System health** opens on **Overview**: what needs work, who can act and the next step. A row of counts at the top says how many checks need you, are not set up yet, and pass. Work that needs a person comes first, with its effect and an action button. The status label says what to fix or review.

**The reporting timezone cannot be read** means the server cannot load the saved time zone, so background work counts its days in UTC. Its button opens **Regional and calendar**, where an admin chooses the time zone again. **Mail footers lack company details** names a legal entity whose mail must show a detail nobody filled in, such as a privacy contact. A send by a person that needs it is held for review, and a background send such as a meeting reminder is dropped. The warning counts both since the details last changed, and goes once they are complete. Only a seat that may change the installation settings sees the warning, and its button opens the page with the first missing detail.

A messaging account that needs an admin shows as its own warning, such as **Telegram bots that stopped checking for messages**, never as a mailbox. Its button, **Open Messaging accounts**, opens the page whose account row names the cause and its fix; see [Fix business messaging](business-messaging-recovery.md#what-does-system-health-say-about-messaging-accounts).

**Not set up yet** lists each part nobody has set up, such as AI providers, search or restore tests. Each says what happened, why it matters and what to do, with a button that goes there. **Passing** lists the checks with nothing to do. **All checks** holds service status; **Diagnostics** shows the technical details.

With **AI diagnostics read**, a **For information** group below **Passing** lists **Changes Home leaves out**. These are automatic changes from the last 7 days that Home cannot show. **All checks** counts them by record type and action. They are facts, not problems: they need no action, and the counts at the top leave them out.

**Review mailbox decisions** lists who has choices waiting. **Review my choices** opens your **Worklist → Decisions** for proposed contacts, or your held conversations on the **Activity** tab of **Connections** for sharing choices. For another owner, copy a request with their personal review link. The request sends no message and gives you no access to their mail.

**Diagnostics** shows each source and keeps the selected check in its address. Data updates shows open work first; completed updates and optional work open separately. Mail capture shows counts only; held meetings are counted across the whole installation. Filter background runs or open the next page; totals include all runs still kept in that window.

A canceled run is not a failed run. Deleted runs do not prove the work is done. **Copy technical report** copies recorded errors, attempts and run IDs; it sends no message.

**System health > Schedules and sending** holds background schedules and mail send limits. Edits use the page save bar. The read-only [Configuration](configuration.md) page is separate. Moving to another view asks you to save a draft first. **Search settings** opens the view with the control you asked for.

- **Data import**: a ZIP of CSV files, or one CSV, of companies, contacts, leads, deals and activities. The limit is 10 MB unless the installation sets another. Nothing is written until you check the test run.
- **Search index**: building the index again, behind search and behind what the AI finds. The **Search** check passes when a daily check in the last 48 hours went through the whole index and added what was missing. After you build the index again, it waits for the next daily check.
- **Data updates**: progress and controls for background changes. Work that needs review waits until an authorized user starts it. A step marked **Done, action needed** finished but left records for someone. It says why, what to do and how many records are left. Once that is done, choose **Retry** on the step to handle the records again.
- **Background jobs**: jobs that wait to run, and jobs that failed, by owner. Admin and Ops.
- **AI provider status**: recorded provider problems. An empty list does not prove that a provider recently answered. The **AI availability** check passes when no provider is blocked and at least one model tier in use answered its last call. That call must be from the last 7 days. See [AI providers](ai-providers.md).
- **Mail capture checks**: connections that need attention, with the member, mailbox, condition and last good sync. Admin and Ops see no messages here.
  It also shows when each background pass last worked, contacts and threads waiting in each mailbox, and meetings held back.
  Counts are shown to the same readers as Background jobs; contacts, threads and messages stay with their mailbox owner.
- **Links in outgoing mail**: the address Margince puts in the links it emails, such as unsubscribe links, marked **Reachable**, **Unreachable** or **Not checked**. If nobody outside can reach it, those links open nothing.
- **Automatic work**: the tasks, reply reminders and approval requests Margince made for each colleague in 7 or 30 days, and their outcome.
  **Not mine** counts a task moved to someone else; a rejected request is not Not mine. Over 10% on at least 10 items shows **needs a look**, and changes nothing. The same readers as Background jobs see it.
- **Restore drills**: when a restore was tested, if it passed, and how long it took against the targets. Whoever runs the installation records each test. Margince does not see backups; the card says "Not observed by Margince". The same readers as Background jobs see it.
- **Table space**: below **Restore drills**. It lists each table where at least 20% of the file, and at least 100 MB, holds no live row. It shows the command to run and the role that must run it. Margince never runs the command: it holds a lock on the table until it ends, so run it in a set window.
- **Reset data**: takes an installation back to how it was on its first start. It deletes every record and setting, but keeps the company and its users, so everyone can still sign in. It appears only where whoever runs the installation has turned it on.

### Review automatic Home work

In **Data updates**, choose the kind of work, such as **Tasks** or **Message results**, then open **Preview items**. **Deal dates**, **Reply results** and **Attention labels** read mail from the day you set under **Mail since (UTC)**. A new day or choice clears the review. **Reply results** checks again if an answer you received was **Positive**, **Negative** or **Neutral**. **Attention labels** checks for a **Commitment** or a **Meeting**, and **Other** means neither. Margince changes only results it can prove it wrote itself.

Answered requests that Margince closed before it recorded what it read are judged again; a reminder it closed reopens only if work is still owed. Each item shows its name, proposed action and reason. **Inspect** opens the
evidence you can read. Only work you can currently read is included. Use **Review next page** to continue.

**Apply reviewed changes** starts the reviewed page. The button names how many changes it will
make.

The preview counts reminders to archive, proposals to withdraw and deal suggestions to retire
separately. None of these actions marks an obligation completed or approves a proposed deal change.
Human-created, edited or pinned work stays available. Evidence that is not clear leaves work for review.
You need permission to make the proposed changes; permission to read alone does not allow them.

Progress shows the records checked, changes made, and work kept or skipped. An edit made after review
or a change in source access can leave a reviewed item as it was. Preview again to read what remains.
A changed rule or an old preview requires another review before starting.

## Data import

The Data import page in Settings (group **Data**) brings in companies, contacts, leads, deals and activities from CSV files. Only an admin or ops user can import.

[Importing data](importing-data.md) holds the rest. It covers the template, the steps and the test run. It also covers deals, activities, importing the same file again, undo and the limits.

---

## Which settings you get

Margince settings pages follow permissions. A custom role with the right permission reaches the page, and an Admin whose role lost a permission stops reaching the page that needs it.

**Can I open it?** Search finds it, **Overview** lists it, and its address works. **Can I change it?** It is in the side list, and its controls work.

A **read-only seat** keeps every page it could read, and loses every control that writes. Your own language and appearance still work, because they change only what your own screen shows.

| You are | You can change | You can also look up |
|---|---|---|
| A sales seat | Your own pages, Products and offers, Mail capture (adding only) | The rest of the Sales group, Knowledge and Teams |
| A team lead | The same | The same |
| Management | The same | The above, and also AI usage, model calls, seat counts and the sign-in status, all read-only |
| Ops | Most pages that run the business, the model rates too | The rest, the list of add-ons too, whose access switches Ops cannot change |
| Admin | Everything the installation has turned on | Nothing more |

A sales seat reaches **Mail capture**, because one card there asks for a permission every sales role holds. To keep sales seats out, change that permission on their role.

On that page a sales seat may only add entries, such as a consumer mail domain missing from the list Margince came with. It may not change a setting or an entry that is already there; that is for Admin and Ops.

A few things ask for the Admin role itself. Two are for most readers to know. Only an Admin may act on another Admin's account or give out the Admin role. And only an Admin reads or changes the company context.

Changing who is on a team, and giving a role more, are for the Admin too. The rules are in [Seats, roles and who can see what](seats-roles-and-access.md). Some actions that fix things ask for the role too. Apart from that, nobody can move the last Admin to a lower role or turn them off, so an installation always keeps one.
