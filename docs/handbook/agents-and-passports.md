<!-- prose:plain -->
<!-- describes: frontend/src/features/settings/settings-passports.tsx frontend/src/app/settings/settings.aiaccess.tsx frontend/src/components/connect-ai-tool.tsx frontend/src/lib/aiconnect.ts frontend/src/features/onboarding/onboarding-conversation/connect-also.tsx frontend/src/lib/setup-checklist.ts frontend/src/features/automations/agent-client-experiments.tsx backend/internal/modules/agents/tools_clientcheck.go backend/internal/compose/mcpclientcheck.go backend/internal/modules/identity/oauth_registrationsettings.go frontend/src/features/automations/agentallowances.tsx backend/internal/modules/identity/passport.go backend/internal/modules/identity/passportscope.go backend/internal/modules/agents/tierfloor.go backend/internal/platform/agentgrant frontend/src/features/automations/oauthconsent.tsx frontend/src/components/workareas.tsx frontend/src/components/passport-areas.tsx frontend/src/features/settings/settings-passports-mint.tsx frontend/src/features/automations/connected-agents.tsx backend/internal/modules/identity/passportareas.go backend/internal/modules/agents/prompts.go backend/internal/modules/agents/recordlinks.go backend/internal/modules/agents/bulkconfirm.go backend/internal/modules/agents/anchorpick.go -->
# Agents, passports and what they may do

Margince is made to be worked in by AI agents as much as by humans. Here you find what an agent is allowed to do, and what waits for you. You also find what it is refused outright, and how a passport is created and revoked.

For what the AI makes (drafts, document reads, briefs), see
[What the AI does, and what it does not](what-the-ai-does.md). Which assistants we
tested, and how well each did, is on [Which AI can I use with Margince?](which-ai-you-can-use.md).

There is one rule under everything here:

> An agent can do what the colleague behind it could do alone, and nothing
> more. It is checked against that colleague on every call.

## Connecting and controlling agents

### How do I connect my AI tool to Margince?
To connect your AI tool to Margince, open **Settings → AI assistants** and answer the questions on the **Connect your AI tool** card. It shows only the steps for your AI and where you use it, such as Claude Code, Codex, Cursor or Visual Studio. Where AI tools can connect, onboarding offers the same card, and **Finish setup** lists it until a tool signs in. Microsoft Copilot on a personal account cannot connect; the card says so. Gemini through work or school needs [an admin to register it first](settings.md#how-do-i-let-gemini-through-work-or-school-connect). If the card says AI tools "cannot connect to Margince yet", an administrator or operations user must turn it on first.
1. Open the account menu, choose **Settings**, then **AI assistants**.
2. Under **Which AI do you use?**, choose your AI. For a tool not listed, choose **Another AI tool**: the card gives the address and how it signs in.
3. If the card asks **Where do you use it?**, choose the app, editor or terminal.
4. For a chat app, under **Which subscription do you use?**, choose **Company subscription** or **Personal subscription**. If the card offers **Download guide for your admin**, choose it and send them the file. It holds their steps and your Margince address.
5. To paste the address, a command or text for a file, choose **Copy address** or **Copy**.
6. Follow the numbered steps the card shows for that one case.
7. When Margince opens, sign in. **Authorize access** ticks all five permissions; **Send messages** sends only on your approval or request. Clear any permissions the tool should not get, then choose **Authorize**.
To refuse, choose **Deny access**.
Authorizing creates the connection, listed under **Your connections**, so you need no passport.
Also called: connect Claude, let Claude access my CRM, connect ChatGPT, Copilot, Gemini, AI assistant, connector, MCP.

### What is an agent passport?
An agent passport in Margince is what a script, an AI tool or your own code uses to act as you. It carries your own seat, permissions and record visibility, cut down to the **Agent permissions** you tick.
Those are **Read records**, **Draft messages**, **Change records**, **Send messages** and **Use AI and buy data**. An agent can never do more than you can. You create and revoke passports yourself in **Settings → AI assistants**, under **For developers**.
Also called: API key, token, agent credential, access token.

### How do I give an agent access to Margince?
To give a script or your own code access to Margince, open **Settings → AI assistants**, then **For developers**. Choose **New passport** on the **Passports (API keys)** tab.
1. Open the account menu, choose **Settings**, then **AI assistants**.
2. Open **For developers**.
3. Choose **New passport**.
4. Fill **Agent name**.
5. Under **Agent permissions**, tick at least one permission.
6. Choose **Create passport**.
7. Choose **Copy passport** now: "Passport created. It is shown only once, so copy it now."
8. Under **Next, use it**, choose **Download skill** for an AI tool, or **Copy example** for your own code.
A passport lasts 30 days. To use Margince in Claude, ChatGPT, Copilot or Gemini, [connect the tool](#how-do-i-connect-my-ai-tool-to-margince) instead.
Also called: create an API key, script access, integrate an agent.

### How do I use a passport in my AI tool?
To use a passport in an AI tool such as Claude Code, Codex or Antigravity, download the Margince skill. Then save your passport where the tool can find it.
1. Open **Settings → AI assistants**, then **For developers**.
2. On the **Passports (API keys)** tab, under **In a script or another AI tool**, choose **Download skill**.
3. Open `margince-skill.zip`. It holds one folder, `margince`.
4. For Claude Code, move the folder to `~/.claude/skills/margince`. For Claude Desktop, add the zip file as a skill in the app's settings.
5. For Codex or Antigravity, follow the `README.md` in the folder. You move the folder, then add one line to your `AGENTS.md` or `GEMINI.md`.
6. Before you start the AI tool, set `MARGINCE_PASSPORT` to your passport, the only place the tool reads it from. The `README.md` shows how, also from your Keychain or 1Password.
Never paste your passport into a chat with the AI tool. The skill tells the tool where to find it. No passport is in the download, so one download works for all your passports.
Also called: Claude skill, add Margince to Claude Code, Codex, Antigravity, AI tool setup.

### How do I call Margince from my own code?
To call Margince from your own code, send your passport with each call.
On the **Passports (API keys)** tab in **For developers**, under **In your own code**, choose **curl**, **Python** or **JavaScript**, then **Copy example**. It reads the passport from `MARGINCE_PASSPORT`, so set that first.
The `openapi.yaml` file in the skill lists every call a passport can make.
Also called: REST API, API key, script, access token, integration.

### How do I connect a coding agent to Margince?
Use the **Connect your AI tool** card in **Settings → AI assistants** for Claude Code, Codex, GitHub Copilot in an editor, Cursor, Antigravity or Lumo. The Lumo website cannot connect yet, so for Lumo follow the steps the card shows in the Lumo app.
For the others, run the command or add the text the card shows, then sign in and choose **Authorize**; no passport is needed.
If the page says AI tools "cannot connect to Margince yet", an administrator or operations user must turn it on first.
Also called: MCP client, MCP server, command line, AI assistant integration.

### What do Read and draft and Full assistant mean when I connect my AI tool?
On the authorize screen, **Authorize access**, the **Read and draft** choice under **Assistant permissions** limits your AI tool. With it, the tool sees what you can see and prepares messages for your review. It cannot change record fields or send anything, but it can save a draft. **Full assistant** ticks every permission, and **Pick your own** lets you tick or clear each box. Choose **Authorize** when you are done.
Also called: limit what my AI tool may do, read-only assistant, restrict Claude, permission levels, least access.

### Which ready-made requests does my AI tool offer?
Your AI tool lists ready-made requests from Margince, as commands or a menu. They include **Brief me for today**, **What is slipping this week**, **Explain my forecast** and **Log a call**. The tool offers only those your permissions allow. A connection that cannot change records does not offer **Log a call**, so the tool does not list it.
Also called: starter requests, commands, quick actions, suggested questions, shortcuts, what can I ask Claude to do, log a call missing.

### What can I ask my AI tool to do with my deals?
Once connected, you can ask your AI tool to find your deals, say how one stands, or log a call or a note. It can also change a deal's stage, amount or close date, or close it as won or lost. It does only what you may do yourself and what you allowed when you connected it.
Also called: what can I ask Claude to do with my deals, AI tool and deals, use Claude for the pipeline.

### Does my AI tool give me links to records?
Yes, your AI tool or assistant can give you a link that opens a deal, contact, company, lead or project in Margince. The link opens on your Margince address, so an administrator must have set that address. Without it the tool gives no links. Amounts come in the deal's currency, such as 72000.00 EUR, never in cents.
Also called: open a deal from Claude, record link, amounts in euros or cents, how deal values show.

### Will my AI tool ask me before it changes many records?
Yes. Before a change to many records, or an undo of one, your AI tool asks you to confirm in the chat. It shows a **Go ahead** form when it can, and asks in words when it cannot. To undo a bulk change, ask the tool to undo it; records changed since then stay as they are. It is also told to ask first before a merge or a send, which you cannot undo from the chat, unless you asked for it.
Also called: confirm a bulk change, undo a bulk update, can I undo what the assistant did, which requests cannot be undone.

### What happens when I name a record and several match?
When you name a record to your AI tool and more than one record matches that name, the tool asks which one you want. It shows a form to pick from when it can. When it cannot, it lists the matches and asks you to name one. An admin can test whether their own AI tool shows forms: turn on **Tool support check** on **Settings → AI tool access**, under **Experiments**.
Also called: two contacts with the same name, name that matches twice, pick the right record, client check.

### How do I turn on the tool support check for my AI tool?
<!-- opens: settings/mcp -->
To check whether your AI tool can show forms, an admin turns on **Tool support check** in **Settings → AI tool access**, under **Experiments**. The check then tests the admin's own AI tool.
Also called: tool support check, check my AI app, can my AI tool show forms.

### How do I choose where an agent may work?
A passport or connection also says where an agent may work, such as **Sales work** or **Admin settings**. You choose it under **Where it may work** on **Authorize access** or in **New passport**. **All areas**, the default, covers each area your role reaches and areas added later. **Choose areas** covers only the areas you tick, and an area added later starts off. You see only the areas your role reaches: a sales rep sees all but **Admin settings**, and a role with one area sees no choice. Running the installation counts as **Admin settings**, and approvals are in no area, so every passport keeps them.

To change it later, open **Settings → AI assistants**, then the **…** menu on the row, and choose **Change areas**. The **Areas** column shows what each one has. Before you choose **Save areas**, the panel says what the agent gets or loses, and a change holds from its next call. An agent that calls into an area that is off is refused and told the area's name. It is told to ask you to turn it on in **Settings → AI assistants**, under **Your passports** or **Your connections**.
Also called: work areas, limit an agent to sales, keep an agent out of admin settings, restrict where Claude works.

### How do I revoke an agent's access?
To stop an agent, open **Settings → AI assistants**. For a passport, open **For developers**, then the **…** menu on its row, and choose **Revoke**: "The passport’s credential is invalidated immediately. The agent loses access on its next call."

A passport the Dispact chat made for you keeps that chat user out after you revoke it. To let them in
again, show the revoked passports and choose **Allow again** on its row. Their next call gets a new
passport.
For a connected AI tool, open the **…** menu on its row under **Your connections** and choose **Disconnect**, which ends the whole connection. Turning off a user revokes all their passports at once.

A disconnected tool then leaves the list. The link below it that counts the disconnected tools shows them again.
Also called: kill switch, remove an agent, disconnect, delete an API key.

### How do I let Margince work overnight for me?
To let Margince prepare your Morning brief overnight, open **Settings → Account**. On the **Overnight preparation** card, turn on **Prepare my Morning brief overnight**.
It acts as you and sees only what you can see; it reads and writes but can never send. It stays on while you keep signing in to Margince. If the switch says **Stopped**, turn it on again.
Also called: overnight agent, scheduled agent, background agent, Morning brief stopped, no brief this morning.

## The two tiers

Routine CRM updates happen automatically, with changes you can review and undo.
Keeping records current should not mean approving every field change.

**auto-execute.** An action happens at once, with the agent named in the audit trail.
This covers reading, searching, writing summaries, drafting and ordinary field updates.
The agent still needs your permissions and access to the record.

**confirm-first.** The proposed action is saved as an approval and waits for a human decision.

### When can an agent send?
A message needs human approval before it goes out. A request such as
“send this email to Anna” counts as approval. Your connected assistant can carry it out
without asking you to click Send again in Margince. It must ask first if you did not
ask it to send. A passport's send permission alone is not approval of a message.

When Margince runs on its own, it stages sends for approval and pauses. After approval,
only that staged call is released; another send needs its own approval. Routine updates
continue to run automatically. Sending limits and access checks still apply.

### What actually waits for a human
**Enriching from the web.** This includes reading a company's site. Here the
AI names the address Margince reads. Someone who talks the AI round could make
it reach an address nobody holding the passport ever picked. That is a question
about where your data goes, so it waits.

When you work with your AI assistant in a chat, it asks you there. It tells you
what would change and acts only after you say yes. Nothing appears in your
approvals. A change that cannot be undone still waits in your approvals. So does
any such change a scheduled agent makes with nobody watching.

The waits below apply only to automatic work with no passport behind it.
**Folding one tag into another.** A merge renames a word on every record
carrying it, and renaming it back does not undo it.

**Closing or reopening a deal.** Moving a deal forward is most often immediate.
But a move with a won or lost stage at *either* end waits. Winning cannot be
put back and touches money. Reopening takes revenue back out of a quarter that has
already been reported. If Margince cannot tell what a stage means, the move
waits.

**Filing an activity under a project.** Relinking is most often immediate. But
filing under a project marks the message as commercial correspondence, and
relinking it away does not remove that. A member can take the filing back with
**Undo filing**; an agent cannot. See
[Capture](capture.md#filing-under-a-project-starts-a-retention-clock).

The **Autonomy tiers** card states the same rule. Find it in **Settings → AI assistants**, on the **Agent rules** tab under **For developers**. Routine updates run automatically. Connected clients must get your approval or request to send. Sends from runs working alone and enrichment from the web wait in **Approvals**.

See [Approvals](approvals.md) for what happens to a card once it is staged.

## An agent never has more rights than the colleague behind it

An agent does not stand on its own. It acts *for* a colleague, using a
passport they created, and it is checked against that colleague's
permissions on every call.

So:

- If you cannot see a record, the agent working for you cannot see it either.
  It does not get a "permission denied" that shows the record exists. It
  gets the same nothing you would get.
- If you are not allowed to do something, the agent cannot do it by asking
  again. Approving a staged action needs the same permissions as the action
  itself.
- The passport also carries its own narrower limits (see **Passports** below).
  Your permissions are the most an agent can ever have.
- An agent can record consent, a stop or a legal hold for you, and work a privacy
  request. Where the act has legal weight, your AI tool is told to ask you first. Margince does not check that it did: the record names the agent and you, and it cannot show you said yes.

## Things the AI is refused outright

Margince refuses these; they never reach Approvals.

**Approving someone else's proposals.** An agent may approve a proposal only
in these cases:

- An agent never approves a proposal staged for somebody else. If it could, two
  colleagues could each give out a passport. One agent could stage a confirm-first
  action and the other approve it, and nobody would have looked.
- An agent may approve its own proposal only in a narrow case. The change must
  be one that would have applied by itself if a human had not edited the record
  first, and could be put back. That leaves out closing a deal, relinking,
  merging tags, sending, and anything your installation always holds for a
  human.
  Any of the colleague's passports may approve such a proposal. That includes
  the one that proposed it, and a connected agent.
- Anything else an agent proposed is approved by the colleague in the app, or
  through a passport they created by hand. Neither the passport that proposed
  it nor a connected agent may approve it, because nobody had to be there for
  either.

So an agent may answer a card staged for the colleague it acts for, its own
proposal included, within the rules above. That is what the colleague could
have answered in the app, and could put back later. A built-in scheduled agent run
cannot approve a card. It can still reject a proposal. An MCP client keeps
the same authority whether it is chatting with you or runs automatically.

**Raising its own allowance.** An agent can never answer a request to raise its
own allowance, either way. A passport that could raise its own limit would have
no limit.

An agent *may* reject its own proposal. Rejecting drops the proposal and cannot
widen anything. So an agent can take its own request back off your list.

**Decisions that remove data or set company rules.** An agent cannot carry out an erasure
request, lift a legal hold, release a held record or change retention rules. It cannot destroy
the mail from an address. It cannot change what you decided about a sender, a domain or a rule that keeps mail out. Those stay with you in the app.

**What closes a deal.** The stage ladder is what the "advance a deal" approval is
judged against. An agent can add open stages and move stages, but it cannot decide whether a
stage counts as won or lost. While a move runs by itself on a pipeline, it cannot
change that pipeline's stages or **Exit criteria**. See
[What your agent can set up](what-the-ai-does.md#what-your-agent-can-set-up-and-what-stays-yours).

**Webhooks.** These are settings for members, and an agent can neither read nor
change them.

The API refuses a passport on every webhook operation. Approvals work in another way: the passport is let in, and the check happens on the card
itself.

**New actions that change data.** Agents cannot use a new action that changes
data until it is given a label. A missing label means the agent cannot do it,
never that it can do it with nobody watching.

This covers changes only. A new way to *read* data is open to an agent as soon
as it exists. Reading is still limited by the passport's own permissions and
record visibility, the same limit the colleague behind it has.

## What protects a send

Your request to send authorizes it without a second click in Margince. Connected
clients must ask before sending without your request; the server cannot read their conversation.
Runs working alone stage sends for a human decision. These four further checks still apply.

**Consent, refused by default, per purpose.** A send is refused unless an
active consent, with its evidence, exists for the *purpose* that send falls under. Consent
for a different purpose does not count. "Unknown" blocks, and so does "Withdrawn".
Where a purpose requires double opt-in, consent that was granted but not yet
confirmed does not send. Every recipient is checked, including anyone copied in.

Where a refusal allows it, someone with that permission can read the warning and still send.
Your AI tool is told to do so only after you have seen the warning and said yes. Margince does not check that you did. The record names you both, and it cannot show you said yes.

**Your seat, checked again at sending.** It is checked when the message goes
out, not only when the message is staged. Someone moved to a read-only seat
between writing a message and its going out is refused, no matter who staged it.
The message stays held and is not tried again, because the lower seat still
applies.

**The passport's permissions.** Sending needs **Send messages**, which covers
four actions: sending an email, sending one to an account, sending a message,
and booking a meeting. A passport without it cannot do any of them, no matter
the tier. **Change records** does not include **Send messages**. Each
permission must be ticked on its own.

**A fixed limit on calls that go out.** Each passport gets an allowance of
calls that leave Margince in each window, 20 by default. The allowance for
changes can be widened by approving a card; this one cannot. It ends when
the window ends.

## An agent edit applies at once

When an agent updates a record, every field in the update is saved in the same
call, including one you typed. Nothing waits for approval. Each change is in the
record's history with who made it, and **Handled for you** and the record
history offer Undo.

What still waits is the work that always waits for another reason, such as
enrichment and the confirm-first actions above.

## Passports: how an agent is connected

A **passport** is the credential that ties one agent to one colleague. You
create it yourself in **Settings → AI assistants**, under **For developers**, and you
can revoke it yourself. Revoking cuts off that one agent. The **Passports** card
says: "Scripts act on your behalf with the permissions you grant."

A passport carries narrower permissions than the colleague has. Each one stands alone: ticking one never includes another. The app names them **Agent permissions**:

- **Read records**: reads only. The only permission a read-only seat may use at
  all.
- **Draft messages**: proposes text. This is not read-only: one drafting action
  saves a draft on the deal's timeline.
- **Change records**: every change that stays inside your company.
- **Send messages**: the actions that send something out of Margince, booking a meeting included.
  It also covers changing what a buyer reads in a deal room at once.
- **Use AI and buy data**: AI work such as research and document questions, and the one action that gets data from an outside provider.

A passport with only **Read records** can read your approvals but cannot decide
them, whatever its areas. A passport needs **Change records** to approve most things, and **Send
messages** too where approving sends a message.

A passport lasts 30 days by default, at least an hour and at most 90 days. A passport created in Settings always gets the 30-day default.
The credential is shown once and never again: "Passport created. It is shown only once, so copy it now."
Margince keeps no copy it can read, so nobody, including an administrator, can get it back for you.

A passport does the same through the REST API as through MCP. It sees the same
records, filters, permissions and approvals; an MCP page holds 50 rows. Some
reads are for humans only either way: installation, capture and integration
settings, the digest, backfill progress, rates, AI prices and access.

Revoking takes effect at the agent's next call. So does moving the colleague
behind it to a lower role. Margince checks the colleague's rights on every call,
so a change applies at once rather than at the next sign-in.

### Letting an agent work overnight for you

A scheduled agent runs while you are away, so it cannot take your rights from
a session you are not in. You have to give them in advance. In
the app this is the **Overnight preparation** card in **Settings →
Account**, with the switch **Prepare my Morning brief overnight**. If you connected a mailbox when you first joined, you were asked the same question then.

Turning it on creates your own passport in the same step. The overnight run
then carries a passport that is yours. So everything it does is limited to
what you could have done yourself, and is recorded under your name. The card
says it "cannot send: the permission given here covers reading and writing
only, never sending." Turning it off revokes that passport, so the authority
ends.

This passport lasts 7 days longer than the longest time you can stay signed in,
which is 37 days in most installations. Every sign-in renews it, with a password,
a verification code, Google or Microsoft. So the brief keeps coming while
you use Margince. A new password or sign-in email ends the passport, and the
same step or your next sign-in gives you a new one.

The brief stops if you stay away for longer, or if an administrator ends the
passport. The switch then turns off and says **Stopped**, with the date of the
last night it was prepared. Turn it on to start it again. On your next working
day Margince also tells you once, by email and on Home. There, **Turn on** starts
it again and **Keep off** ends the message.

After a long time away, your next
sign-in starts the brief again by itself. After an administrator ended it, only
you can turn it on.

A renewal never adds rights. If the work needs more access than you agreed to,
the switch says so, and you turn it on to agree. The brief also ends for good
when you turn it off, when you delete its passport yourself, or when your
account is turned off.

Nobody can do this for you, and no agent can do it for itself. An agent
that could grant itself lasting authority would be deciding its own rights.

### Allowances per window

Each passport may do only so much in each window. The amount can differ by
role. See [How much an agent may do](agent-allowances.md) for what is counted
and what an agent is told when it stops.

## Files and agents

### Can an agent put a file on a record?
Yes. A connected agent whose connection has **Change records** ticked can put a file on a company, contact, deal, lead, project or activity. The file shows with the record's files, as if you had uploaded it. This works the same whether the agent connects through Claude or uses its passport with the Margince API.
- It is done at once, and never waits for an approval.
- The agent can also file it against one of the account's contracts, as you can when you upload.
- A file can be up to about 6.2 MB, or your installation's upload limit if that is smaller.
- The same kinds of file are taken as in the app; see [Which kinds of file can I upload?](documents-and-files.md#which-kinds-of-file-can-i-upload).
An agent can also list the files on a record and read one back, up to the same size. A scheduled agent never puts a file on a record.
Also called: agent attach file, upload a file from Claude, add a PDF through an agent.

## What is not cleaned: attachments

Everything an agent sends *to the AI model* is cleaned of secrets first. API
keys, tokens, private keys and passwords are removed, and a marker stands in
their place.

This applies only to what goes to the model. An email an agent sends to a
customer is not cleaned.

The cleaning removes secrets; it does not protect personal data. Names, email
addresses and phone numbers pass through. It also reads only text, so a secret
*inside an attached document* is not something it can find.

Attaching a document is a decision to send it as it is. Act on it that way.
