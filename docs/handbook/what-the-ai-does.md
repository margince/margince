<!-- prose:plain -->
<!-- describes: backend/internal/compose/contactbrief/service.go backend/internal/compose/companybrief/service.go frontend/src/components/logactivity.polish.tsx backend/internal/compose/rewrite frontend/src/design-system/provenance.tsx frontend/src/components/addedby.tsx frontend/src/lib/addedby.ts frontend/src/design-system/readerrendering.tsx backend/internal/compose/readerrendering frontend/src/app/ai-activity.ts frontend/src/app/agentrail.tsx frontend/src/features/voice-knowledge/documentextraction.tsx backend/internal/modules/aiactivity backend/internal/modules/ai backend/internal/platform/providerhealthstore backend/internal/compose/projecthealthscan.go frontend/src/design-system/transcriptread.tsx backend/internal/compose/transcriptsummary -->
# What the AI does, and what it does not

What the AI makes for you, and how to read it. The rules that limit it (the
two tiers, what waits for a human, passports and allowances) are on
[Agents, passports and what they may do](agents-and-passports.md).

## Questions about the AI

### What does the AI do in Margince?
The AI in Margince drafts emails, reads deal documents for deal fields, and fills in company records from the web. It answers questions from a document set you filed, and ranks your Morning brief during the night.

Everything it suggests carries its evidence. Changes to your records either wait as an approval, or appear as an automatic change. You can turn off each kind of automatic change in **Settings → AI assistants**, under **Your agent**.
Also called: AI features, assistant, copilot, what can Margince AI do.

### Can the AI send email on my behalf?
Inside the app, no: **Draft email** in the email composer writes a draft, and only you press **Send**. An outside agent with **Send messages** permission can carry out your request to send without another click in Margince. If you did not ask it to send, it must ask you first. Permission alone does not approve a message; Margince cannot read the outside conversation.

A reply to a conversation filed under a project the agent may see waits for your approval, which also files the reply under that project. If the agent may not see that project, the reply goes out at once and is not filed there. When Margince runs on its own, it stages sends for a human decision.

Every send still needs recorded consent for its purpose. The Morning brief agent that runs during the night can never send.
Also called: auto-send, send without asking, AI emails customers.

### What happens when a deal has no next step?
Each night, Margince checks open deals that had a call, email or meeting in the last two days. A deal with no open task and no booked meeting gets a follow-up task on its owner's list, due in 3 days. When the customer's email came last and Margince can write the reply, it drafts one instead. That draft waits for your approval.

If you wrote last on an existing email thread on the deal, the nightly check skips that conversation. A first offer on a new thread can still get a reminder.

A task you completed or archived does not come back for the same conversation. A deal nobody owns, or whose owner has left, gets no task.
Also called: overnight follow-up, follow-up task, no next step.

### How do I draft an email with AI?
To have Margince draft an email, open the composer from a contact's page and choose **Draft email**. The button on the page reads **Email**, or **Write** where there are several channels. The composer is where you confirm: nothing goes out until you press **Send**.

Check and edit the draft, fill in **Reason for contact** when it asks, then choose **Send**; nothing asks again. The AI never adds a sign-off; you set your signature in **Settings → Account**.
Also called: AI writer, write a reply, compose with AI.

### Can the AI make a task or note I typed read clearly?
Yes. In **Log activity** and **Add task**, once you have typed a **Subject** or **Details**, choose **Polish wording**. The AI writes them again so they read clearly. It keeps the language you wrote in, and names, numbers, dates and links stay as they were.

**Undo** brings your own words back until you change the new ones. A saved entry with AI words shows **AI** in History. With no AI model connected, or on a record whose contact asked that their data not be processed, the button says why. A transcript is never changed.
Also called: fix my wording, rewrite a note, clean up a task.

### Does the AI write a summary of a meeting transcript?
Yes. When you log a meeting with a transcript, or choose **Read transcript** on it, the AI writes a short summary onto the meeting. It lists the key points and the next steps, in the language the meeting was held in. Each point names the transcript lines it comes from.

History shows the summary above the transcript, marked **AI**. The transcript is never changed. If a reading cannot write a summary, the meeting keeps the one it had, and the reading says "No summary was written this time."
Also called: meeting summary, call summary, meeting notes.

### How do I get the AI to read a document for deal fields?
To fill deal fields from a file, open the company's **Documents** tab and file the document on a deal with **Add document**. Choose **A deal**, not **This company**. Then choose **Show extracted fields** on that document, and **Read this file**.

Margince shows each field it found with the text it read it from. Choose **Accept {count} fields** to save them, or **Dismiss**. Nothing is written to the deal until you accept. A document filed on the company offers no reading.
Also called: extract from contract, read a PDF, parse an offer.

### Can I read a note or an email in my own language?
Yes. After the last word of a task, note, email, meeting or call written in another language, choose **Translate**. Margince shows what the text says in the language you set for yourself, in the same place. Names, amounts, dates, links, promises and open questions stay as they were. An AI mark stands before **See original**, which brings the original back.

**Translate** also shows when Margince cannot tell which language a text is in. If the text is already in your language, it says so. Nothing is saved: the version in your language is for you, and nobody else sees it. A text that is too long is refused with that reason; read the original instead.

A task the AI generated can show in your language automatically when it becomes visible. This
uses the same tool and keeps the original task as it was.

Product-written task text,
notices and proposal text use your display language when Margince can tell where they came from. Names and
quoted messages stay as written. Older text without this record keeps its original wording.

Also called: translation, show in English, read in German.

### Which language does the AI write in?
A company's relationship summary uses the language your administrator set for the installation. Its contents come only from records you can see.

A contact summary uses the language you set for yourself, as do the company overview and growth fit. So does an answer only you see, such as **Ask about this company**.
Also called: AI language, wrong language, summary in English.

### What happens to my mail and enrichment while the AI provider is down?
While an AI provider is down, out of credit or refusing its key, Margince stops calling it.
Mail questions and company enrichment wait, and try again at the next check, without using up their tries.
That holds for the call that first finds the credit gone, the key refused or the host out of reach too.

Requests you make yourself fail at once, with a message to contact your system administrator.
Your administrator sees why under **Settings**, **System health**, **Diagnostics**, then **AI availability**.
Also called: AI outage, no credit, mail stuck unsure, enrichment stopped.

### Why does a project's health say the AI set it?
Once a day, Margince checks each project in the **Pursuing** or **Delivering** phase. The AI marks it **At risk** when nothing was filed on it for 30 days. It does the same when an open task on it is past its due date. When both are true, it marks it **Off track**.
The reading on the project page carries the AI tag and one sentence that says why. The project's owner gets a notice with the same sentence.

To take the reading back, press **Undo the AI reading** beside it. The reading from before stands again; if there was none, the project reads as not judged. After a reading you record or an undo, the AI leaves the project alone until something new is filed on it.
To stop the notices, change **Project health set by the AI** under Settings → **Notifications**.
Also called: automatic project health, AI project status.

## What the AI does for you

**Drafting.** The AI writes email drafts (**Draft email**). It does not send
them. Your email signature is yours: the app notes "AI drafts never add a
sign-off."

**Reading documents for deal fields.** You can ask the AI to read a file
attached to a deal. It comes back with the fields it can find in that file (deal
name, amount, currency, expected close date). It shows each one with the text it
read it from, and waits for you to accept. Nothing is written to the deal until
you press accept.

If the file gives none of those fields, it says so. The message reads "AI read
this file and found none of the deal fields". A field it is unsure of is left
out and marked "omitted (stated, but not clearly enough to accept)".

Note that a document filed on **a deal** can be read for deal fields; one filed
on **the company** cannot.

**Reading a filed chat against your tasks.** When you file a chat screenshot,
the AI reads it against your open tasks on that record. It marks a task done, or
moves it to the day the chat names, only when the chat clearly settles it. The
change shows in **Done for you** with **Undo**. See
[Documents and files](documents-and-files.md).

**Saying why.** When an agent changes a field on a record, it must say why. Its
line in **Done for you** shows that reason as the agent wrote it.

**Filling in a record from the web.** Reading a company's site, matching a
LinkedIn connection, filling in a new company. Every one of these shows a card
for you to check, instead of writing right into the record.

**Answering questions about your documents.** Choose **Ask your documents** in
the command palette (⌘K or Ctrl+K), pick a **Document set** and type **Your
question**. See [Documents and files](documents-and-files.md). It answers only
from the set of documents you filed, and refuses a question that set does not
cover.

An agent can ask a document set for you if its passport has **Use AI and buy data**, the permission for AI work like this. It gets the same answer you would, with the same passages under each sentence, for the sets you may read.

**The brief during the night.** The Morning brief looks at your companies during
the night and ranks what most needs your first hour. If it found nothing, it
says so. It runs only if you turned on **Prepare my Morning brief overnight** in
**Settings → Account**. It can read and write but never send.

When the night pass has something to say about a ranked deal, it writes it on
the item itself, beside the rank. Every finding names a deal that is already in
your list; the pass cannot add a deal to your brief by writing about it.

**A deal you dismissed, coming back.** Dismissing a deal keeps it out of every
later brief. It comes back only when something happens on it: a linked activity
after the moment you dismissed it. A deal that comes back shows the day you
dismissed it, and the activity that made it come back.

## Every derived claim carries its evidence

Everything the AI in Margince writes on screen shows where it came from. A value
the AI wrote carries the records it was written from, and you can open them. A
field the AI filled on a contact carries the words it was read from, as they
were. A number in a report carries the records it adds up from.

If you do not agree with something Margince worked out, you can record that.
The next time Margince works it out, it keeps what you said instead of writing
over it.

## Who did what: the trust marks

Where Margince can say who put a value there, it does. On a contact, company, lead, deal or project, the **Added by** row says who or what added the record. It also says how: "You, typed in", "{colleague}, by import", "Web form" or "Capture from Gmail". When there is more to say, such as the import it came from, choose the value to read it. On other values, the trust marks are:

- "Typed by a person", "Typed by you", "Typed by a buyer", or the colleague's
  name
- **Agent**, with an AI mark. Point at it to read "Automated by {agent}", or "Automated by an agent" when the
  passport has no name to show
- **Agent** on an activity an agent made. Point at it to read "Made by {agent} for {colleague}". It names the tool, such as Claude, and the colleague the agent
  worked for. It reads "Made by an agent for {colleague}" when the tool is not
  recorded. Without the colleague it reads "Automated by {agent}" or "Automated by an agent".
- "System task: {job}", naming the job in words such as "Mail participant
  fill-in", or plain "System task" when the job has no name to show.
  This is the installation's own work, such as a planned sweep or a run that
  makes up for lost time. It has a different name from an agent, so you know whether a model
  decided something or Margince did routine work.
- "Sent by Margince for you" or "Sent by Margince for a colleague": Margince mailed it from the
  installation's own address, such as a privacy notice. It reads plain "Sent by Margince" when no
  member is named, and "From {address}" follows when Margince has that address.
- "Via {connector}": it came from a connected mailbox, named as you know it, such as "Via Gmail"
- "Imported from {upload}": a CSV import created it, and {upload} is the name
  you set for the upload. An upload named after a
  system you use reads as that system, such as "Imported from HubSpot". It reads
  plain "Imported" when the upload has no name.
- On a field change an agent made, the name of your own agent passport beside **Agent**. A
  colleague's passport shows **Agent** alone.
- "Source not recorded": when nobody knows where it came from

## What your agent can set up, and what stays yours
An agent acting for you can set up pipelines and open stages, custom fields and automations, and create or change a web form. It never sees a web form's secret: choose **Make a new secret** on the form to see one. It can change price and tax sheets, and your own name, language, hours and voice.

It can upload a logo, a vCard or your LinkedIn export. A vCard from your agent fills blanks and replaces nothing a contact already holds. It asks you first where its tool says so. That covers a custom field, a removal, a change to your name and a rule it turns on.

A rule it set up stops at its next run after you revoke its passport or disconnect it, or an admin turns its tool off. It also stops once its passport runs out with no way to renew. A run already under way can finish. A rule it set up says **Your agent**, and so does a time zone it set for you. Margince tells you it stopped; resume the rule and it runs with no agent behind it. A contact's details cost credits, so it needs a daily limit on the connection, and it pays for a detail only when it names one.

These stay with you, in the app, because they would give it more than you want to give:

- which AI model runs and where your text goes, and how far the product moves deals by itself;
- your base currency, your legal rules, and what a contact data provider may sell you;
- what the product tells you about your agent, and the claims and drafts you corrected;
- the margin tier of a partner and whether a stage counts as won or lost;
- a web form's secret, consent wording and allowed sites, and the rules Margince starts with;
- a sample of your writing you filed or left out;
- passwords, secrets and connecting a mailbox, and anything that removes data for good.

## Seeing work in progress

The risk sweep during the night looks only at the open deals you own. Nobody
sweeps the deals of a colleague who has not turned it on. On a quiet deal it
writes at most one risk note a night. The note's text says what the risk is and
which records show it, and its tag names the agent, not you. That note does not
count as activity, so the deal stays in the list of slipping deals.

While the AI in Margince works for you, you can see it in the agent panel
(**Open agent panel**, under **Running now**). These kinds of work show there:

- your morning brief and the risk sweep during the night
- reading a document, reading a company's site, and looking through a company
- summing up, drafting a reply and drafting an offer
- your weekly review and what it learned
- suggesting next steps from a call's written record
- building your writing voice

Each shows as queued, running, done, degraded, failed or **stalled**.

Work can also be **deferred**, because the company's monthly AI allowance is
used up, or because the AI provider is not answering. Deferred work has not
failed. Work held for the allowance runs when someone sets a higher allowance, or
when the new month starts. Work held for the provider runs by itself at the
provider's next check, and a higher allowance does not make it run any earlier. See
[Settings](settings.md).

"Stalled" means the work has run for a long time and may have stopped. The app
says: "Reading is taking unusually long and may have stopped."

Where there is a way out, the same line says it. When the read of a company
stalled, Margince reads it again the next time you open it. Opening it starts a
new try, and the stalled one gives way to it. A document whose read stalled
offers **Read again** where it showed "Reading this file…", and pressing it does
the same. A read still inside its time limit carries on, and nothing starts it
again. So opening a page twice, or pressing twice, never reads anything twice.

A run that waits on a human is never called stalled. It is waiting, and it may
wait as long as it needs to.

Two limits worth knowing. Work with nobody behind it, such as a sweep during the
night, appears on nobody's list, because there is no one to show it to. And some
tasks only report when they are finished. So you may press "read this site", see
nothing for 40 seconds, and then find it already done.

## Where to see what the AI is doing

The **Worklist** on **Home** is the shape of the day. It shows what needs a
decision, today's meetings, deals going quiet, promises you made, and what ran
on its own during the night.

The **Home** brief ranks open deals and shows the reasons behind each rank, with
the evidence behind them. The reasons are how likely a win is, the money, the
timing, how quickly things move, and how warm the contact is.

The **AI** group in Settings holds four pages: **AI usage**, **AI models**,
**AI call log**. **Automations** is in the **Data** group.

In **Settings → AI assistants** you connect your AI tool, and switch **Automatic changes**
on or off under **Your agent**. Under **For developers** there, you create your own
passports on **Passports (API keys)** and read the **Agent rules**.

The full record of actions is in **Settings → Audit log**: every action, with the
human, agent or connected system that did it.
