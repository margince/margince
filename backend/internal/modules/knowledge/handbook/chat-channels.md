<!-- prose:plain -->
<!-- describes: frontend/src/components/channelpanel.tsx frontend/src/components/channellinkdialog.tsx frontend/src/components/channelpostingreview.tsx frontend/src/components/channelsyncsettings.tsx frontend/src/components/channeloutboundpreview.tsx frontend/src/components/channeldeliveryreview.tsx frontend/src/components/channelsyncended.tsx frontend/src/features/deals/dealdeliveryhandoff.tsx frontend/src/features/settings/channelinstallations.tsx frontend/src/design-system/timelinechat.tsx backend/internal/modules/chatlinks backend/internal/compose/chatsync -->
# Team chat channels

Use **Team chat** on a company's, deal's or project's Overview to connect a work channel in Dispact,
Slack or Teams. Channel sync saves relevant channel decisions to History and can send allowed CRM
updates back to that channel.

[Messenger](messenger.md) is where you write a quick message yourself.
For setup and limits by app, read [What you can do with messaging apps](messaging-apps.md).

## Link a work channel

An administrator connects the shared provider under **Settings**, **Integrations**, **Messaging accounts**. Sign in with your own
messaging account under **Settings**, **Connections**, **Messenger**. Shared installation and personal access are separate: adding a bot
does not give it your private conversations.

On the record, **Team chat** shows the messaging service your company chose. Choose **Link an
existing channel** and pick a channel the bot is in, or type its name or link. If your channel is not
in the list, add the bot to it in the chat, then choose **Refresh list**. The list is read again each
time you open the dialog or come back to it. If Margince cannot read the bot's channels, the dialog
says so under the field and offers **Retry**. You can still type a name or link.

A new link starts with CRM posts off, and the dialog says so. After **Link channel** or **Create a
channel**, **Preview and enable posts** opens for the new link. Choose **Enable CRM updates** to start
posts, or **Not now** to keep them off. **Team chat** then keeps the **Preview and enable posts**
button. A channel that cannot take posts, or one you must confirm first, skips this step.

Review the channel and its scope. A shared room needs a clear thread so other work
does not become this record's history. In Dispact and Slack, **Create a channel** makes a private
channel from the same card. In Teams, create the channel in Teams, then link it here.

A new channel invites you, and the record's owner when they may open the record and have an email.
In Dispact, Margince also asks the chat to make the record's owner an owner of the channel. If the
chat refuses, the channel still links and the card says so. Add anyone else in the chat.

If the chat cannot add you, nothing is linked, and the message says what a chat admin must check.
The new channel stays in the chat, and the next try uses it again. If the chat has no active account
under your email, a chat admin adds or reactivates it. If the Margince app's audience in Dispact leaves
you out, a Dispact admin adds you under **Apps**, **Margince**, **Audience**. If the app may not add
channel members, a chat admin allows it and adds you in the chat.

Your AI assistant can link channels for you, for example many deals at once. It asks you first. It
uses your own messaging account to check that you can see each channel, so it links only channels
you could link yourself. It cannot read or send your private messages.

Private and shared Teams channels need the app added to each channel and checked access. Automatic posts also need a clear internal audience whose members may read the CRM record. Create channels and manage their members in Teams.

A channel can belong to a company even when no deal or project exists. Separate threads in a shared
room can serve separate records. Linking a company does not give its readers access to a hidden
deal or project.

The shared Slack bot reads channel history and replies with its own permissions. Add it to each linked channel. Personal Messenger consent is separate. Public Slack channels support incoming summaries; automatic CRM sharing requires a private internal channel.

Slack saves how the app is shared, as confirmed by an admin, and the documented history limits. Complete summaries require an internal app or one approved for the Slack app store, with the usual history limits. Other commercial apps show that complete summaries are paused; personal Messenger and CRM posts are separate. Admins can review the saved limits and confirmation time in Settings or the link’s Manage details. Provider retry delays still apply.

## Choose what to save and send

Open **Manage** on Team chat. **Save channel updates to History** and **Send CRM updates to channel**
are separate switches. New links start with CRM posts off. Turning reads back on starts with new
channel activity rather than importing the gap.

When the chat can follow one conversation, **Manage** also shows **Conversation**. Select
**Follow one conversation**, pick it and choose **Follow conversation**. You choose once. To follow another,
unlink the channel and link it again. While sync is paused, the setting is read-only.

Before enabling CRM posts, **Preview and enable posts** shows the channel, its audience,
and an example of what Margince will post. **What Margince posts** offers three levels:

- **Important changes**, the default: decisions, blockers, promises and requests for the team to act.
- **All updates**: everything in **Important changes**, plus routine changes such as a moved meeting.
- **Posts off (overview card only)**: no posts; the overview card stays current.

A link saved as **Milestones only** before posts **Important changes** now. A changed link or settings
version requires a new review.

An email or a WhatsApp message on the record is never posted as its text. The post is a short summary of
what happened and why it matters. Greetings, signatures, contact details, legal notes and quoted old mail are left out. The summary keeps dates, conditions and
"no" answers. A request stays a request until the message says yes.

Select **Written by Margince** under the summary to open that message’s entry in History. In a post with several updates, each footer opens its own entry.

In **Important changes**, an email or WhatsApp message posts only when it adds something the team must know.
That is a decision, a change in price or terms, a blocker, a request for the team to act, or a promise. A new meeting time, a short yes and a repeat
of old facts stay in History. In **All updates**, each one posts as its summary.

Each message posts at most once, so marking it done, filing it again or a retried post adds no second post.
A message Margince cannot read in full, or cannot sum up yet, waits and is tried again every five minutes.
After about an hour Margince stops trying, and the message stays in the record's History without a post.
Other posts still go out.

A change to the record reads as one sentence. It names who made the change, the old value and the new one.
A renamed deal says the deal was renamed, never the channel. A changed amount
is named without the amount. The post links to the change in the record's History.

An older Dispact link cannot see who is in the channel, so it shares no email or WhatsApp message.
Notes, meetings, stage changes and the overview card work as before.

Use **Confirm channel** when an older link needs confirmation. The same channel keeps
its saved History and posting preferences. Review the audience before automatic posts resume.
Only someone who can edit the record can confirm. If you can only read it, the record's Messenger
window says that an editor must confirm the channel.

Automatic sharing requires a complete audience whose members can read the record and the shared
content. An unknown or outside audience stops posting. Check the stated reason, fix access
or membership, then review delivery again. Private exchanges do not become a channel feed.

## Read the result in History

A summary records the decision, commitment, blocker or open question the team needs for the record.
Use **Open original message** when Margince has checked that your account can read it.

Use **Channel recap source** to narrow the full available history to Dispact, Slack or Teams,
including older pages. Summaries show the recorded channel name, update time and references to other
available records they describe.

A source change can update the same generated entry. A human edit is kept and marked for review when the source changes.
Archiving a summary does not restore it on the next change. Confirmed source deletion can remove derived content.
A missing page or a provider outage alone does not prove deletion.

Company History can show allowed work from its deals and projects with the original record source.
It does not grant access to those records or send those entries back to another channel.

A source may request a change to a commitment. Margince can put a question with a source quote in the record owner’s Worklist. It keeps the accepted date. The proposed follow-up has no due date. Accepting it does not accept the requested date. A changed or removed source requires a new review.

## Hand work to delivery

**Start delivery** opens a handoff review with the current room, the new channel's audience,
open promises, dates and any information your permissions leave out. A missing section does not mean
there is no open work.

An existing project channel is kept. If the project has none, the review says which deal room
will continue. To choose a different delivery room, link it to the project in that review before
confirming. The channel keeps its own save, send and detail settings.

## Stop sync and check send results

**Unlink** stops reads, posts and queued work for that link. Look for earlier summaries in **History**.
**Sync details** shows when sync ended, the last channel check and the last confirmed CRM post.

After you link a channel, **Team chat** shows its status and tells you when past posts need a check.
Choose **Preview and enable posts** to review who will see new CRM posts.

Posts can stay in the channel after unlinking. If you can edit the record, **Sync details** shows how
many posts were kept or edited. Other copies can still show the old content. Check the channel if
**Team chat** shows a warning.

In **Manage → Delivery history**, **Review uncertain delivery** lets an authorized colleague stop retrying selected
sends without a result. It does not mark them delivered or remove a provider copy. An overview card without a result stays paused until a separate confirmation requests a new card.

For private conversations and their own delivery result, use [Messenger](messenger.md).
