<!-- prose:plain -->
<!-- describes: frontend/src/features/projects frontend/src/features/deals/deal360/confirmadvance.tsx frontend/src/features/mail/composefiling.ts frontend/src/features/mail/subjecttag.ts backend/internal/modules/projects backend/internal/modules/capture/sinkproject.go -->
# Run your first project

## In short

A deal ends the day it is won. The work you sell does not. The work
runs for months, a second deal lands on the same work a year later, and the
email about it never stops. A **project** is where Margince keeps that body of
work. It holds it from the first talk, through the deal and delivery, to the day
you close it.

In Margince you can:

- Start a project while you are still selling the deal. The early
  talks are then filed where the delivery team will look for them.
- Have Margince give it a key such as `NER`. Every email whose subject
  carries `[NER]` is filed under it. That includes what you send from the deal
  or the project, which carries the key without you typing it.
- Win the deal and watch the project move into delivery by itself.
- Write email from the project, with the AI reading only what belongs
  to it.
- Close it with a reason, and open it again when there is more work.

Below, one project is followed from start to end. For who may do what, the
key rules and the words used, see
[Leads, deals and projects](leads-deals-and-projects.md). For how
email finds its project and how long it is then kept, see
[Capture](capture.md).

You need a sign-in, a company in Margince, and one contact at that
company. This page uses a made-up customer, saved as the company `Nordwind Logistik`.

## 1. Why a project exists at all

Open **Deals** and look at any deal. It has a value, a stage, a close date.
When it is won it becomes a line in a report and stops moving.

Now think about what a large ERP project for that customer needs. There is a first
meeting, then the proposal, the contract and six months of
delivery. Then the system starts and, if it goes well, a second deal follows
for a second part of it. One deal cannot hold that. Two deals cannot hold it
either, because the talk in between belongs to neither.

A project holds it. It is started on a company, and it carries several deals over
time. Everything filed under it (mail, notes, tasks, contracts) stays
together on one page.

Open **Projects** in the sidebar. On a new installation the list is empty.

## 2. Create the project during the deal

You do not need to win anything first. The moment the customer asks for a
proposal, the project exists.

1. Open **Deals** and press **New deal**.
2. Fill in **Deal name** (`Nordwind ERP licences and rollout`) and
   **Total we bill over the whole contract** (`180000`).
3. Pick the **Company**: `Nordwind Logistik`. Until you do, you cannot
   pick under **Project**. The company decides which projects a deal may join.
4. Open **Project** and choose **New project…**. Two more fields appear:
   **Project name** and **Project owner**. You are the owner unless you pick a
   colleague.
5. In **Project name**, enter `Nordwind ERP rollout`. Give it a different name
   from the deal, or the two are hard to tell apart when you search.
6. Press **Create**.

You land on the deal page. Under the deal's name, **Project** shows
**Nordwind ERP rollout**: the project this deal belongs to. Click it.

The project page opens. Its **Phase** is **Initiative**, and you are its owner.
**Phase history** says that you opened it, with the date.

A project created with its deal starts in **Initiative**: something you
may do, not yet something you work on. The project exists before you know whether the deal will happen.

## 3. The key it was given

Look beside the project's name. There is a short mark such as `NER`. You did
not type it here: Margince made it from the project's name. It never changes.
Keep your mouse on it, and it says what it is for:

> "Each project gets a short key. Put `[NER]` in an email subject to file the mail
> under this project."

**How the key is built.** A name of several words gives its first letters. A
single word gives its first letters too, up to eight:

| Project name | Key |
|---|---|
| `Nordwind ERP rollout` | `NER` |
| `Datenmigration` | `DATENMIG` |
| `ERP rollout Acme` | `ERA` |
| a second `ERP rollout Acme` | `ERA-2` |

Your customer will see the key in every subject line, so give the project a name
whose first letters read well. You can also type your own key on **New project**.
For all the key rules, see
[how to choose a good project key](leads-deals-and-projects.md#how-do-i-choose-a-good-project-key).

Two things are worth knowing now, because both come up later:

- No two live projects share a key, whatever the capital letters. `ner` and
  `NER` are the same key.
- **Archiving a project frees its key.** So Margince never puts an archived
  project's key into a subject line: by then the key may belong to another
  project.

## 4. Work the deal phase

The proposal goes out; the customer is looking at it. Move the project from
**Initiative** to **Pursuing** so the page says what is true.

1. On the project page, press the phase under the name. Press **Pursuing**.
2. In **Move to Pursuing**, type a **Reason**, such as
   `First meeting booked.`, and press **Move**.

The phase now reads **Pursuing**. **Phase history** shows the move with the
date, your name and your reason, and how long each phase lasted.

While you work on the deal, write down what happens on the **deal**. Open the
deal, use **Log activity** (a note about the first call, for example) and press
**Log**. The note lands on the deal and also under the deal's project.

To see it on the project, choose **More actions** → **Full history**. To file a
record somewhere else, use **File under another record…** ([Capture](capture.md#fixing-a-mistake-file-under-another-record)).
Email files itself once the key is in the subject; see step 7.

## 5. Win the deal

The customer signs a purchase order.

1. Open the deal, press its stage under its name, and click **Won**.
2. In **Move to Won?**, answer **How was it won?** if it asks. Pick
   **On a purchase order**.
3. Fill in **Work starts on**. Check **Contract length (months)** and
   **Billing**.
4. Press **Confirm**. To fill in the fields of step 3 later, press
   **Skip for now** instead.
5. If **Win review** opens, answer its questions and press **Save review**. To
   leave it out, press **Cancel**.

The deal is won with or without the review. It opens when your role may log
activities and questions for won deals are set up. You can also
[write it later](the-pipeline.md#the-outcome-review).

[How to mark a deal as won](the-pipeline.md#how-do-i-mark-a-deal-as-won)
explains why Margince asks. Click the project under the deal's name.

The project's phase reads **Delivering**. You did not press anything on the
project. Winning a deal moves its project into delivery at the same moment.
**Phase history** names the deal that did it. The top card of the page now shows
the **Won deal value**.

The move happens only from **Initiative** or **Pursuing**. It never opens a
**Closed** project again: a person does that, with a reason (step 6).

## 6. Live in delivery, then close and open again

Delivery runs for months. You follow it on the project page:

- **More actions** → **Companies and contacts** lists every company working on
  this project and what each one is to it. It also lists the **Stakeholders**.
- **Deals** lists every deal on this project, won and open, with its value.
  **New deal** there starts another deal on the same project and company.
- **Open tasks** lists the open tasks filed under the project, soonest due
  first. A late one shows how many days late it is, or **Overdue** until a full
  day has passed.
- **Contracts** and **Documents** fill in as contracts name the project and
  files are added to it.
- **More actions** → **Full history** shows the mail and activity filed under
  the project, and its changes. **All** and **Changes** choose what you see.
  Under **All**, **Activity kind**, **Search this timeline**, **From** and
  **To** make the list shorter.

[What is on a project page](leads-deals-and-projects.md#what-is-on-a-project-page)
tells the rest.

### The customer brings in a partner

Two months in, the customer gives one part of the work to another company,
`DACHPartner GmbH`. The project is now more than one company's work, and
Margince can show that.

1. On the project page, choose **More actions** → **Companies and contacts**.
   Under **Companies**, press **Attach company**.
2. Search for `DACHPartner GmbH` and pick it from the list.
3. Under **As**, pick **Partner**.
4. Press **Attach company**. The company is now on the project.

The list now shows both: `Nordwind Logistik` as **Customer** and
`DACHPartner GmbH` as **Partner**.

Now a deal on `DACHPartner GmbH` can be filed under this project. A deal may name
any project one of its companies is on. So the partner's own deals
sit on the same project as the customer's.

Margince refuses the following:

- **Removing the last company.** A project keeps at least one company, so its
  only company has no **Remove**.
- **Removing a company with deals here.** The answer is "This company still has
  1 deal on the project. Move it to another project or archive it before you
  take the company off." A won or lost deal still counts.

Attaching a company that is already on the project changes its role. It is not
added twice. See
[how to add or remove a company](leads-deals-and-projects.md#how-do-i-add-or-remove-a-company-on-a-project).

When the customer signs off the work:

1. Press the phase under the name, then **Close project**.
2. In **Close project**, enter a **Reason**, such as `The customer signed off.`
3. Press **Close project**. Without a reason it says "A closed project needs a
   reason."

The phase reads **Closed**. The history records the move with your reason.

Three months later the customer orders one more part. Press the phase
under the name and press **Delivering**. Give a reason, such as
`One more part added.`, and press **Move**. The project is back in
delivery. The history keeps both moves, so the gap between them stays visible.

Every phase move works like this, forward or back. There are four phases:
**Initiative**, **Pursuing**, **Delivering** and **Closed**. You can
move between them in any order. Only closing needs a reason; the other moves
save one if you give it.

## 7. Email, and how it finds the project

Open the project's **Full history**, or the deal, and press **Reply** on a
message. In the composer, beside the **Subject**, is the list of projects. It
starts on a project, and the **Subject** already holds `[NER]`.

- **Choosing a project** puts its key at the start of the **Subject**.
- **Choosing No project** takes the key out.
- **Choosing another project** changes the key.

The switch **Add project key to subject (helps filing)** is on. Turn it off to
send one email without the key. Deleting the key from the text does not change
the project you picked.

[How to file an email under a project](sending-mail.md#how-do-i-file-an-email-i-send-under-a-project)
explains which project the list starts on.

> **The key files the customer's answers.** Their mail program keeps
> `[NER]` in the subject when they answer. Margince reads it when the mail
> arrives and files the answer under the project. That works even after
> a forward, or when a colleague of theirs writes a new message with the key.

One limit: a reply is filed under what the message you answer was filed under.
It cannot add a project of its own. So your sent copy may not show on the
project. The customer's answer with the key brings the thread in. You can also
file the message with **File under another record…**.

### Writing to a customer from the company page

1. Open **Companies**, open `Nordwind Logistik` and press **Email**.
2. In **To**, add your contact at the company.
3. In the list beside the **Subject**, choose the project. Its key goes into the
   **Subject**.
4. In **Purpose of the email**, say what the email is for.
5. Press **Draft email**. It stays off until steps 2 and 4 are done.

The list also holds **Nothing specific** and the company's open deals. With only
one live project, it starts on that one.

**What the AI reads.** The draft uses only what is filed under this project or
under no project at all. Mail filed under a *different* project of the same
company is left out. **Why this draft** lists what the draft used, after
**Based on:**.

The sent message is also filed under the project, so it shows on the project
straight away.

### Sending removes other project keys from the subject

If the subject already carries another project's key, choosing this project
removes it. With two keys in one subject, Margince cannot tell which
project an answer belongs to. It removes any word in square brackets that looks
like a key, without checking whether that project exists. So `[FYI]` is removed
too. A group that could never be a key, like `[2026]`, stays.

> Filing under a project can keep an email for years. Under the German set
> of rules it is kept as business mail, and removing it from the project later
> does not undo that. Read
> [how long filed email is kept](capture.md#filing-under-a-project-starts-a-retention-clock).

## 8. AI assistants

An AI assistant that you connect can do this work too, with no more rights than
you have:

- Read the whole project page: phases with the time in each, deals,
  stakeholders, contracts, documents, open tasks and history.
- Tell you what has been going on in the project. It reads only what is filed
  under it or under no project.
- Prepare what the delivery team needs: owner, customer contacts, what the
  customer pays for, by when, and what is promised. It names what the records do not say.
- Move a phase, with the same rule that closing needs a reason. It does so at
  once when your access and its passport allow it, with no approval step.
- Create, read, change, list and search projects, and list the deals of a
  project.

[Agents, passports and what they may do](agents-and-passports.md) explains the
limits. To connect one, read
[how to connect an assistant](https://github.com/margince/margince/blob/main/docs/how-to/connect-an-mcp-client.md).

## Where to next

- [Leads, deals and projects](leads-deals-and-projects.md): who can create,
  edit and archive a project, the key, the project page and starting delivery.
- [Capture](capture.md): every rule by which email finds its project, and what
  filing does to how long mail is kept.
