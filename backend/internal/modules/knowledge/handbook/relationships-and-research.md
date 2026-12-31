<!-- prose:plain -->
<!-- describes: frontend/src/features/contacts/introreplace.tsx frontend/src/features/contacts/introdrawer.tsx frontend/src/features/contacts/contactnetwork frontend/src/features/contacts/contactstanding.ts frontend/src/features/contacts/contactstrengthsentence.ts frontend/src/features/import/linkedin-import.tsx backend/internal/shared/kernel/relstrength backend/internal/compose/contact360/lasttouch.go backend/internal/modules/introductions backend/internal/modules/contacts/linkedinmatch.go backend/internal/compose/deepread.go backend/internal/platform/webread backend/internal/platform/techprofile frontend/src/features/companies/companyfactspanel.tsx frontend/src/features/companies/companyfactcard.tsx frontend/src/features/companies/companydeepread.tsx frontend/src/features/companies/companytechnical.tsx frontend/src/features/companies/companygrowthfit.tsx frontend/src/features/companies/companydossier.tsx frontend/src/lib/factview.ts frontend/src/features/companies/companies.hierarchy.tsx -->
# Relationships, introductions and research

Four questions go together here. Who here already knows a contact, from mail or from your LinkedIn network? How do you get a warm introduction to someone you do not know? What can Margince read about a company from its own website? And what does the company publicly run?

### Who here knows this contact?
To see who in your company knows a contact in Margince, open the contact's page and choose the **Relationships** tab. **Routes** lists the colleagues who write with them, best route first.
1. Open the contact.
2. Choose the **Relationships** tab.
3. Read the **Best way in** card. It shows your route to the contact, the exchanges in 90 days and the **Last contact**.
4. The other routes are listed under it in the same card, ranked 2, 3 and on.
When nobody does: "No one in the company has corresponded with this contact."
Also called: who knows this client, warm path, relationship map, colleague connections, who has talked to them.

## Who here knows a contact

A contact's **Relationships** tab shows which colleagues have written with them, best first, with the number of exchanges behind each. When nobody has: "No one in the company has corresponded with this contact." Unless an introduction ask is open, the tab then leaves out the introduction steps and keeps **Record an introduction**. It also leaves out **Who knows {name}** and its link at the top when the contact would stand alone on its map. That part stays, and says so, when the colleagues who wrote with them are hidden from you.

The tab reads in up to three parts, each with a one-line answer: **Way in**, **Who knows {name}** and **Progress**. Way in shows the best route with the other routes under it, and the links at the top take you to each part. Progress holds the introduction steps and one dated list of recent changes and earlier asks, then your open asks. The **Research** tab has three parts too: **To check**, **Sources** and **Record keeping**. To check holds what Margince read from mail and pages, for you to confirm, correct or dismiss. Sources has **Research public sources**, and Record keeping holds the details, permissions and lists.

When you write with the contact yourself, the tab names you **You**: in the top card, on the map and in the card under it. Your own place on the map offers **Write email**, not **Use this route**, because you need no introduction to a contact you already write with. The top card's badge gives the best route's own strength, such as "Barely in contact", in the same words as the map.

### What does Reach on the Overview count?
**Reach**, under **Details** on the card at the top of a contact's **Overview**, counts the colleagues in touch with them. In touch means both sides wrote in the last 90 days, and the line under it names them.

A colleague who sent the contact a message with no reply follows, after "also wrote". With no colleague in touch, **Reach** reads "No two-way contact" and names who wrote. A colleague who was only copied on a mail is not named. **Your commitments** on the same card counts open tasks filed for the contact, and promises from conversations that no task holds yet. A promise counts once while its task is open and not at all once it is done, and a reminder Margince set itself never counts. When colleagues filed more tasks than the page shows, the count reads as at least that many, as in "25+ open".

### How strength is worked out
Relationship strength in Margince comes from one rule, worked out from captured interactions, such as mail and meetings, **each time you look**:

**Recency × Frequency × Reciprocity**, scored out of 100.

- **Recency** is cut by half every 30 days since the contact last wrote to you or had a meeting or call with you. Your own mail they have not answered does not reset it.
- **Frequency** counts up to 20 interactions in 90 days; any more add nothing.
- **Reciprocity** gives more for an exchange that goes both ways than for one that goes one way, and never goes below a quarter.

**You cannot change it by hand.** It shows what happened in captured interactions.

Mail that nobody wrote by hand does not count: calendar invitations, notices from sending systems, newsletters and mail Margince sent itself. It stays on the timeline with a label such as "Sent to a mailing list".

A meeting counts once its time has passed, unless it was canceled or marked a no-show. Nobody has to mark it **It happened** first, so a meeting straight from your calendar counts too. A meeting still to come does not count yet. A call counts only if it reached somebody.

Reports of meetings held, and the proof on a deal, ask for more: they count a meeting only once someone marks it **It happened**.

A contact you have **never** had an interaction with has no score at all. One you have not had an interaction with for a long time has a low one.

A recent contact can still score **Weak**. The contact page then names what holds the score down:

- few shared interactions in 90 days;
- an exchange that goes mostly one way;
- no reply from the contact among the shared interactions;
- interactions, such as meetings or replies from other contacts, that count as no message either way.

The score counts only interactions that everyone in Margince can see. So "no replies counted" does not mean the contact never replied.

The route also shows which way the mail goes: "{total} two-way exchanges in 90 days" against "{total} interactions in 90 days, one-sided". So six real exchanges never read the same as six sends with no answer.

### A warning about the bands

Margince uses more than one set of words for how warm a relationship is, because the things being measured differ. One colleague's contact with someone is a different question from the company's contact with them.

So do not read "Weak" on one screen as the same thing as "barely in contact" on another. Each band belongs to the screen it shows on.

### The network map

The contact's **Relationships** tab also shows who can reach them, in four groups: **Your team**, **Their company**, **Their contacts**, and **Target**.

It counts and never shows the messages: "{total} interactions in 90 days · {inbound} in, {outbound} out", with "Counts only. The messages stay on the timeline."

Where the map is not complete, it says so: "{count} more not shown.", "Some colleagues are not shown."

### Why do two colleagues see different last-message dates for one contact?

A contact's last-message dates count only the messages you can open. The same rule holds for:

- the date of their last message on the contact's Overview, and the line that says which sides
  have written;
- the "No reply to the last message" card;
- the dates on that contact's Worklist rows.

What this means for you:

- A reply on a private thread you are part of counts for you. A colleague who cannot open that
  thread does not see the reply, and their dates, card and rows stay as they were.
- When no message you can open has a reply, **Last from them** on the Overview shows **None visible
  to you**. A reply you cannot open may still exist.
- Relationship strength and the colleague network are shared numbers. They count only messages the
  whole workspace can see, so every colleague reads the same number.
- In History, a message is shown as theirs or yours by who wrote it. A colleague's mail that reached
  you as a copy is still your team's.

### When does the Worklist suggest a quiet contact?

When a contact has gone quiet, the Worklist suggests that you get back in touch. The row shows
the contact's name with **No recent contact**. In the Worklist panel it stands under **Other**.

- Only the contact's owner gets the suggestion. Writing to the contact, or being copied on a mail
  to them, does not make it yours.
- A contact with no owner, or whose owner has left, is in nobody's Mine. It shows under Unassigned.
- When there has been no exchange for longer than 180 days, the contact leaves the Worklist. Its
  own page still shows how long it has been quiet.
- **Not now** hides the contact for a month. It is your choice only, and **Undo** brings the
  contact back.

### How do I import my LinkedIn connections?
To import your LinkedIn network, open **Settings**, then **Connections**, and use the **LinkedIn connections** card.
1. On LinkedIn, open **Settings**, then **Data privacy**, then **Get a copy of your data**, and ask for the archive.
2. When the download arrives, open the archive and take the file named Connections.csv. Do not edit it.
3. In Margince, choose **Edit** beside **Your LinkedIn profile URL**, paste your profile address, and choose **Save profile**. It must be a LinkedIn profile, such as `https://www.linkedin.com/in/your-name`; another site or a company page is refused.
4. Choose **Choose Connections.csv** and pick the file. The import starts at once.
5. Read the counts: **Connections imported**, **Matched to a contact** and **Awaiting confirmation**.
   **Rows skipped (no usable name)** shows only when there are any.
Saving your profile is optional. It makes the network read "Anna knows them", not "the company knows them".
The LinkedIn step when you first set up Margince only saves your profile; the import itself is always here.
Also called: LinkedIn import, upload my network, Connections.csv, LinkedIn export.

## Your LinkedIn network

There is no LinkedIn app to approve and nothing calls LinkedIn. You download your own export, and you upload it.

The network you import is **yours alone**. Nobody can upload a network for a colleague, and no colleague, admin included, can open your list. An agent acting for you can import it and read your own reach. No other agent can.

The importer reads LinkedIn's English and German exports. A file it cannot read is refused whole, with nothing imported, and the message says to export the file again.

### What the imported connections are

**An imported connection never becomes a contact.** It stays out of search, lists and contact pages. Nobody can write to it, log an activity on it or email it.

It exists to answer one question: does someone here already know someone at this company?

A company's **Who can get you in** card answers it with a count per colleague. When your own connections reach the company, your row reads **You** and comes first, so you can see you have a way in yourself.

Next to each colleague, the card shows where their connections work, such as "IT · 3, Finance · 2". Margince reads this from the job titles in the export, and shows an area only when two or more connections work in it. It never shows a name or a title, because at a small company one title can name one contact.

**Ask for an introduction** on a colleague's row writes a short message asking them to introduce you to someone at the company. You can name an area, such as IT, if the card shows it for that colleague. The message names no contact, and Margince does not send it: you copy it or open it in your mail app. Your own row has no such button.

### How a connection is matched to a contact

Matching runs as soon as the upload ends.

| What matches | What happens |
|---|---|
| The email address of a contact | Matched at once |
| The exact name, at the contact's current employer, with no one else of that name there | Matched at once |
| A name with another spelling ("André" and "Andre") at the same employer | Sent for your decision as a **LinkedIn match** approval |
| Two contacts with that name at that employer | Nothing: choosing one would be a guess |
| A name alone, with no employer that matches | Nothing |

A **LinkedIn match** approval shows **Name on LinkedIn**, **Company on LinkedIn** and **Position on LinkedIn** beside the contact it may be. It also shows the contact's **Job title in CRM**. It waits with your other approvals; see [Approvals](approvals.md). A colleague who can already see that contact can decide it too, and the link still goes on your network.

When you accept a match, the connection's own LinkedIn profile goes on the contact. A contact that already has a LinkedIn profile keeps it.

The approval can also offer two boxes:

- **Use as job title** puts the position on LinkedIn on the contact as their job title.
- **Use … as employer** makes the company Margince placed the connection at the contact's current employer. It shows only when that company is already in Margince, you can see it, and your role may both add and change a relationship.

A box is ticked when the contact has nothing in that field yet. When the contact has a value, the box is unticked. Tick it and the LinkedIn value replaces the old one, which stays in the record's history. If someone changes the job title or the employer while the approval waits, accepting with that box ticked is refused, so their change stays. A later import never changes the contact again.

**A refusal lasts.** Once you reject a match, Margince never asks about that pair again, even after a new import.

### Why nothing matched yet

"No matches yet, which is normal for a new company." The contacts and companies your connections could match arrive over the following hours, as mail is read.

You do not need to upload again. Matching runs again every hour, and whenever a contact or company is added or changed. A new company can match many of your connections at once.

### Network reach

The **Network reach** card, under the import card, lists the "Companies on file where you know someone, most connections first."

| Column | What it shows |
|---|---|
| **Company** | The company, with a link to its page |
| **Connections** | How many of your connections work there |
| **Already on file** | How many of those are matched to a contact, as "{onFile} of {total}" |

The gap between the last two columns is the finding: connections you know there who are not yet a contact. Only a matched connection counts as on file.

The note under the table says how many companies are past the list's end. It also says how many connections work at companies not on file yet. A company you are not allowed to see counts as not on file, so the card never tells you it exists.

### Importing a new export

Importing again **updates** your connections and makes no copies, so the counts keep their meaning. A connection that dropped out of an earlier export comes back.

A row with no usable name is counted under **Rows skipped (no usable name)**. A row for a contact whose data was erased is refused, and is not counted as imported.

When your seat is turned off, your imported connections are deleted with it.

### How do I ask for a warm introduction?
To ask a colleague for a warm introduction in Margince, open the contact's **Relationships** tab. Press **Ask {name} to introduce you** (or **Use this route** on the map), fill in the request, and press **Request introduction**.
1. Open the contact and choose **Relationships**.
2. Press **Ask {name} to introduce you** on the route you want.
3. Fill **Reason for request** (required), **Value for the contact** and **Forwardable note**.
4. If you like, tick **Ask permission to mention their name**, and choose **If they say no**.
5. Press **Request introduction**.
Your colleague sees it in their Worklist. It ends after 7 days.
Also called: intro request, referral, ask a colleague to connect me.

## Asking for an introduction

**Routes** puts the ways to reach a contact in order, best first, and says why: "Best route first. Alternatives apply when the first is unavailable."

**A direct route always comes first**, even when a route through someone else looks warmer. After that, an exchange both ways comes before one way, then the number of exchanges.

Each route shows its result and the facts behind it ("Ask {name}. They already correspond with this contact."), with the exchanges and the date behind it. Where there is nothing in 90 days it says "None in 90 days".

Only a **colleague** can make an introduction. The map shows links between contacts, but those are never offered as routes.

A route you have already asked about is marked **Already asked**, and one that was turned down **Declined before**. So Margince never offers a route it would refuse.

### Making the ask

The introduction request has three parts, and the form says who reads which:

- **Reason for request** (required): "Your colleague sees this. The contact does not."
- **Value for the contact**: "Why the contact would want this introduction."
- **Forwardable note**: "The only part the contact reads. Write it so it can be
  pasted as is."

You can also **Ask permission to mention their name**. And you can say what should happen **If they say no**: **Nothing further**, **Ask to use their name instead**, or **Try the next route**.

Nothing on the contact's Relationships tab writes the ask for you.

A company's **Contacts** tab has a path of its own with fewer steps. **Request introduction** on its contact map opens a box whose **Draft message** writes a note to your colleague. You **Copy** it or use **Open in mail app**, and send it yourself. That draft is not recorded as an ask, and nothing follows its answer.

### How do I answer an introduction request?
To answer an introduction request in Margince, open it from your Worklist or from the contact's **Relationships** tab. Press **Answer**, choose your answer, and press **Record answer**.
1. Open the request ("Introduction requested by colleague" in your Worklist, or under **Introductions** on the contact's Relationships tab).
2. Press **Answer**.
3. Choose **Make introduction**, **Let them mention you** or **Decline**, and add a **Comment** if it helps.
4. Press **Record answer**.
Your colleague sees your comment as written.
Also called: respond to an intro, accept or decline an introduction.

### What your colleague sees, and the four answers
The ask reaches your colleague in two places: on that contact's Relationships tab, and as an item in their own Worklist.

There are four answers. The **Answer** form offers three of them, because **Suggest someone else** needs a named colleague:

| Answer | What it means |
|---|---|
| **Make introduction** | They make the introduction |
| **Let them mention you** | You reach out yourself and say their name |
| **Suggest someone else** | They name a colleague who can help more |
| **Decline** | The ask closes |

**"Let them mention you"** means permission to use their name. The form says: "This is not recorded as an introduction." Introductions made and names given are always counted apart.

When your colleague names someone else, that does not become an ask on its own. You make a new one, so nobody is asked without first saying yes to it.

### After the answer

You mark the introduction made (**Mark introduced**), or the name used (**Mark name used**). Which of the two is recorded follows from your colleague's answer; you do not choose it.

**You never tick whether they replied.** Margince sees it in captured mail: a message in from that contact, after the introduction.

An ask waits **7 days** and then ends on its own (**Expired**), which frees the route.

You can **Withdraw** your own ask; your colleague turns it down with Decline and does not withdraw it. Either way the ask stays on record.

If the colleague cannot help, choose **Choose another colleague** on your ask. Pick another route, say why you need to change it, and review the new ask. The old ask stays open until the new one is saved. Earlier approval does not carry over: the new colleague must decide. The old ask and your reason stay visible to its two original colleagues. A colleague who has left cannot get a new ask.

### Who can see an ask
An introduction request is open to the two colleagues in it, and nobody else. Any other colleague sees an empty list, so they cannot tell if anyone was asked about a contact.

An agent you connected can ask, answer, complete or withdraw an introduction for you, and sees the asks you are in. It sees no ask a colleague is in without you. The record names the agent as the one who acted.

### How do I research a company's website?
To have Margince read a customer company's website, open the company's **Profile** tab. Under **Facts**, press **Read website**, or **Read website again** once it has been read.
1. Open the company and choose the **Profile** tab.
2. Go to **Facts**. The line under the name says when the website was read, or that it was not.
3. Press **Read website** or **Read website again**. You see the button when the company has a website and you may edit the company.
4. Read the results under **Profile** and **Facts**. Press **To check** to see the facts that may be wrong. A read that failed says why.
If you see "Website research is not configured on this server.", your Margince has no website reader.
Also called: enrich a company, company lookup, scrape a website, read a company.

### How do I have Margince read my own company's website?
To have Margince read **your own company's** website, an admin opens **Settings → Company profile** and presses **Refresh from website**; it does not research a customer.
1. Open **Company profile**: from Settings, or press `⌘K` (Mac) or `Ctrl+K` and type "website".
2. Under **Source**, check **Public company website**; if it is empty, press **Edit**, add it and press **Save company context**.
3. Press **Refresh from website**.
4. In **Website comparison**, select the changes to keep and press **Apply selected changes**; nothing reaches the profile before that.
When Margince is set up for the first time, an admin is asked "Which website should Margince read?". They can press **Read website** or **Enter manually**. To research a customer or a possible customer, use **Read website** on that company's **Profile** tab instead.
Also called: set up my company profile, company onboarding, refresh my company profile, update company details from the website.

## Researching a company

Company research starts from the **Profile** tab of a company: **Read website** under **Facts**, or **Read website again** once there is a read.

### What it reads, and what it will not
Company research goes through the company's **own** site. It reads the home page, the imprint, about, team, services, products and contact pages, plus what it finds linked from those.

**Margince decides which pages to read.** Links on the site's own pages can change which of its pages get read. Nothing on the website can send the read to another site or make it read more pages than its limit.

An address on another domain is recorded as skipped and never fetched. Margince follows the site's own `robots.txt`.

### Every way a read stops

| It says | What happened |
|---|---|
| **Read from {domain} on {date}.** | With no other note, no pages were left to read. If the read stopped at a limit, the card says which one, as in the next three rows |
| **Read up to the page limit** | 60 pages, or fewer where your Margince set a lower limit |
| **Read up to the size limit** | 32 MB across the whole read |
| **Read up to the time limit** | Four minutes |
| **Waiting for AI budget** | The company's AI budget is used up. "Resumes automatically {when}." |
| **Stopped early** | With the reason, such as the AI budget |
| **{domain} could not be read on {date}.** | With a plain cause, and another try planned where one would help |
| **Canceled** | Taken back before it ran |

When a read fails, it names the cause in plain words. For example: the site asked Margince not to read the page, or the site's bot block refused it. Or the site's certificate could not be checked, or the domain cannot be found. With no AI model connected, it says so and links to the AI settings.

A read that started on its own has a harder limit than one you ask for: 12 pages, not 60.

### What a read writes

A read fills the company's facts and empty fields, and never replaces a value you set or the company's name. A domain can change hands, so the site's own name must match the company's name or a domain. If it does not, nothing is applied, and the read says so. If the company changed its name or uses a parent brand, add that name or domain to the company, then read again. A domain with no company yet waits for a colleague to answer instead.

Nobody named on the company's website is added. Someone found that way may only become a record once Margince can tell them it has their details. It must also record that it told them (the notice that GDPR Article 14 asks for). Until that exists, a read suggests no one, and such a proposal left from an earlier read cannot be accepted. You can still decline it to clear it.

Every field shows **the passage it was read from**, word for word, or it is left out. A value the page does not clearly state is not filled in.

### The address a read finds

An accepted read fills the company's address only while every part is still empty. Margince puts each part in its own address field. Address filters then find the company, and it can be placed on a map.

An address Margince cannot split stays whole under **Registered address**, in **Record keeping** on the **Profile** tab. It leaves the address fields empty.

### How do I check the facts Margince read about a company?
To check what Margince read about a company, open its **Profile** tab, go to **Facts** and press **To check**. It lists only facts with a reason to look, and says the reason.
1. Open the company and choose the **Profile** tab.
2. Under **Facts**, press **To check**.
3. Read the reason and the words from the website. Then press **Confirm**, **Correct** or **Remove**.
A fact is there when its value does not fit its kind or looks like a copy. It is also there when Margince was not sure. A fact you confirm stays as it is when the website is read again.

You see **Confirm**, **Correct** and **Remove** only if you may edit the company. A value that does not fit its kind has no **Confirm** in this list. If it is right, press **All**, then the value, and press **Confirm** there.
Also called: check company data, wrong facts, clean up research results.

### Other readings

- **Summary**: what this company *is*, written only from facts already on file, with its sources under it. It is at the top of the **Profile** tab. Press **Write summary** or **Rewrite summary** for a new one. Without an AI model the tab shows no summary.
- **Account scan**: a reading of one company *for you*, naming records and showing words. It is never shared, because it is made from what you can see.
- **Growth fit**: what this company is worth to *you*, in bands. It is on the **Profile** tab while the company has no open deal and no live project. It is not there on an archived company, or if you may not see the company's deals or projects. It lists only the facts that are missing or out of date, and says how many it needs. One it could not load is listed apart, with **Retry**.

  If you may edit the company, add a missing one there. Technology is the one you cannot add: only a read of the website finds it.
- **VAT check**: asks the EU list and keeps the answer. A company never checked shows as not checked, not as failed.
- **Group totals**: the numbers of a parent company, under **Connections** on the **Profile** tab. The companies under it that you can read are added in, and a line counts those you cannot. Where no exchange rate is there, it shows no total and does not guess a rate. **Won this quarter** counts deals by the day they were won. Pick **Year**, **Quarter** or **Month**, or step back with the arrows, to see an earlier period.

  The **Weighted deal value today** is always the open deals as they stand now, whatever period you pick.

The summary, the scan and the growth fit are yours alone, because each is made from one reader's own view. The summary and the growth fit are in your language. An agent you connected reads yours, and no colleague's.

### When it is not available

If your Margince has no website reader, a press on the button says "Website research is not configured on this server." The button stays in view, so if you press it and get that sentence, the cause is your Margince, not the company's website.

### What does Technology on a company show?
**Technology** shows what this company publicly runs, read from its DNS records, certificates and home page.
1. Open the company and choose the **Profile** tab.
2. Go to **Record keeping** and find **Technology**.
3. Read its parts: **Mail system**, **Mail authentication**, **Website technology**, **Services** and **Hosting**.
4. Press a value to see the public record behind it.
**Technology** has no button of its own. To refresh it, press **Read website again** under **Facts**. A source that did not answer is named. It says its last result still stands only when there is one.
Also called: tech stack, technographics, what software a company uses, mail provider, hosting provider.

## What a company publicly runs

**Technology** fills in on its own after the company's website is read. Until then it says "No technology found yet".

| Part | What it says | Read from |
|---|---|---|
| **Mail system** and **Mail authentication** | Who runs their mail, such as Google Workspace or Microsoft 365, and how their mail is protected | The company's public mail records |
| **Website technology** | What the site is built with, such as Shopware, WordPress or Matomo | The pages the website read fetched |
| **Services** | What they operate, such as a webshop, a careers site, a customer portal or a status page | Public certificate logs |
| **Hosting** | Where the site runs, such as Hetzner, AWS or Cloudflare | The site's public address records |

No AI model is involved. Every value comes from fixed rules, and each one names the record that proved it.

**Website technology** has two kinds of value. One is what the site itself serves, such as a page header or a script. The other is what the company states it uses, on its own pages. A vendor that is only named, compared or listed as a partner is not counted.

### How Technology stays current

Mail, hosting and services refresh on their own once they are about a week old. **Website technology** changes only when the website is read again, because only a read sees the pages.

A company that moves from Google to Microsoft 365 ends up with one mail provider, not two. A change shows under [**Company changes**](company-tasks.md) on the company's **Tasks** tab, as **Technology change**.

When a source did not answer, **Technology** names it, such as "Certificates did not respond. The previous result is unchanged." So a missing service can mean "not checked today", not "they have none". "The site blocked the read." means the site refused the page read.

A value a colleague corrected by hand stays, and no refresh removes it.

Certificate logs list every address on a company's certificates, and some carry the names of staff. Margince keeps only addresses that name a service, so a name never reaches the record.

### When Technology stays empty

- The company has no website on file. Margince reads only the website the company record holds.
- Nobody has read the website yet. Press **Read website** under **Facts**.
- The company publishes few signals. A small site on shared hosting is a normal empty result.
- Your Margince has no public lookups set up. **Technology** then says so. Ask whoever runs your installation.
