# Change chat capture from an extension

An extension can narrow how core files a captured chat message under the contact who sent it, hold the message, and adjust the recap note of a linked channel. This page is for an extension author. The types are in `backend/pkg/extension/chathooks.go` and `backend/pkg/extension/chatrecap.go`.

Core never waits on a unit to save a record. Two narrow exceptions exist for a chat message. `BirthHold` runs inside the save, after the row is inserted and before it commits. `Counterparty` runs after the save: once the message is stored and committed, core asks the hook before it ensures the sender's contact.

## Register the hook

Set `ChatHooks` on your `Extension`.

```go
ChatHooks: extension.ChatHooks{
    Counterparty: func(ctx context.Context, chat extension.ChatView, who extension.ChatCounterparty) (extension.ChatCounterparty, error) { … },
    Reasons:      []string{"known_vendor"},
},
```

## What a hook may read and change

`ChatView` holds the provider, the channel, the sender's own name and the start of the text (`Text`, at most `extension.ChatTextCharacters`, 2,000 characters). It has no files and no address.

`Text` is empty unless every colleague may read the message. A held or private chat, a restricted or archived message, a confidential marker or a verdict still pending all leave it empty. Core reads the stored, redacted text, never the raw record.

A hook may do four things, and it may only narrow or add a label:

- Set `LinkOnly`, so the message is filed under a contact the sender already has and none is created. A hook cannot clear it.
- Replace `DisplayName`, the name a new contact is created with. An empty answer keeps core's name.
- Add `LabelIDs`, a fixed array of `extension.ChatLabelLimit` (5) slots: ids of labels the workspace already defines, with empty slots unused. Core files the sender's contact under them after it is ensured. A hook cannot create a label, remove one, or pick which contact the message goes to. An unknown or retired id is skipped. A label changes who reads nothing.
- Set `Hold`, which files the message held. Only its participants read it, it shows in the owner's held list, and the owner opens it with the same decision as any held chat. A held message also files link-only. A hook cannot clear `Hold`. A message no seat imported has no held list to go to, so core keeps it as it was.

There is no way to drop or delete a message or stop its capture. The message is filed either way.

## Hold a message at birth

`BirthHold` has the same signature as `Counterparty` but runs earlier: while core finishes a new message row, in the same transaction. It can only hold. Core writes the hold in that transaction, as a seat's own hold, so the message is never visible to colleagues first.

- It runs only for a message born open to the whole workspace whose sender is not restricted, and reads the provider, the channel, the sender's name and the start of the text. A held, private or confidential message never reaches it, and neither does a replay.
- Set `Hold` and a declared `Reason`. An answer that also sets `LinkOnly`, a new `DisplayName` or a label is ignored whole, and so is one with no declared reason.
- An error, a panic or a call over 250 milliseconds decides nothing, and the message is stored as it would be without the hook. A hold that cannot be written is logged and the message is stored anyway.
- Core logs each answer with the unit, the hook (`birth_hold`), the reason and the result, before the hold is written, so a logged request does not confirm the hold committed. A failed hold write is a separate warning that names only the message and the error. An answer that holds nothing is not logged. Settings > Capture shows no birth answer yet.
- A message no seat imported has no held list, so the hold has no effect on it. The hook runs inside the capture transaction, so keep it fast.

## Adjust a channel recap

`RecapInput` runs before the `chat_summary` model reads a stretch of talk. It sees a `RecapView` (provider, channel name and record) and may return `RecapFacts.Add`, up to `extension.RecapFactLines` lines of at most `extension.RecapFactCharacters` characters each. Core appends them to the facts the model reads.

`RecapOutput` runs after the model answered and before the note is written, only for a recap that matters. It reads the title, summary, decisions and open questions, never a chat message. It returns the note it wants. Core ignores the whole answer when a title or summary is blank or a field is over `RecapTitleCharacters`, `RecapTextCharacters`, `RecapListItems` or `RecapItemCharacters`. 
`RecapNote.Hold` files the recap held. Nobody reads a held recap: not the channel's participants, not the owner of the record, not the member who picked the message. It is out of lists, search, timelines, the next recap's context and the post back into the channel. The hold and the release are audited, but the title and text are withheld from audit entries. Core files it with no reader and answers the member who picked a message with no text. A hold needs a declared reason like a change, may come with or without a changed note, and no hook clears it. A hold stands even when the hook's text change is out of bounds, and only that change is dropped. A hook that fails decides nothing and the next one still runs. A later hook's change still applies, and a replay of a filed talk never holds a recap a colleague released.

A member whose role may change capture settings, signed in recently, lists the held recaps (channel and time, never the title or text) at `GET /capture/chat-recap-holds` and opens one with `POST /capture/chat-recap-holds/{id}/release`. Only a signed-in member can: an agent is refused. The release is audited, and the recap then has the audience it had before the hold.

Both hooks need a declared reason when they change or hold something, run in unit-name order and fail the same way as the counterparty hook. They run for Slack, Teams and Dispact channels, in the pull and when a member files a message.

## Declare your reasons

`Reasons` lists the keys your answers may give: lower snake case, at most 40 characters, up to 16 of them. A unit with a hook declares at least one. Set `Reason` to one of them whenever you change something. A change that names no declared key is ignored.

## What core promises

- Hooks run in unit-name order. Each sees the previous result.
- An error, a panic, or a call over 250 milliseconds is a failure. The hook decides nothing, and core files the message as it would without the hook.
- Core logs each answer with the unit, the hook, the reason and the result.

## What the operator sees

The Extensions and access screen lists a unit with a chat hook under "Reads from chat capture". A counterparty hook shows the provider, the conversation key, the sender's name and the number of characters of text. A recap hook shows the provider, the channel's name and the linked record, and a recap output hook also shows the recap note so far. Settings > Capture shows one counterparty answer under the message it concerned: a failed hook first, then a refused answer, then the last change. It names the unit, what the unit asked for (a new name for the sender, link-only filing or a hold, or that it failed or was ignored) and the declared reason. An answer that named no declared reason shows without its reason. What was asked is not always what happened: an existing contact keeps its name, and a message no seat imported cannot be held. Settings > Capture then shows the answer as ignored, and shows a new name or a hold only when it took effect. Traces are kept for 24 hours.

The unit's `manifest.generated.json` names the hooks under `chat_hooks`: which are set, what each reads, the number of characters of text and the declared reasons. `make gen` refuses reasons the server would refuse at start.
