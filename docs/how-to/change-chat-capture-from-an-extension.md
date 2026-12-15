# Change chat capture from an extension

An extension can narrow how core files a captured chat message under the contact who sent it. This page is for an extension author. The types are in `backend/pkg/extension/chathooks.go`.

Core never waits on a unit to save a record. The one narrow exception runs after the save: once a chat message is stored and committed, core asks the hook before it ensures the sender's contact.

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

A hook may do two things, and it may only narrow:

- Set `LinkOnly`, so the message is filed under a contact the sender already has and none is created. A hook cannot clear it.
- Replace `DisplayName`, the name a new contact is created with. An empty answer keeps core's name.

There is no way to drop a message or stop its capture. The message is filed either way.

## Declare your reasons

`Reasons` lists the keys your answers may give: lower snake case, at most 40 characters, up to 16 of them. A unit with a hook declares at least one. Set `Reason` to one of them whenever you change something. A change that names no declared key is ignored.

## What core promises

- Hooks run in unit-name order. Each sees the previous result.
- An error, a panic, or a call over 250 milliseconds is a failure. The hook decides nothing, and core files the message as it would without the hook.
- Core logs each answer with the unit, the hook, the reason and the result.

## What the operator sees

The unit's `manifest.generated.json` names the hook under `chat_hooks`: that it is set, what it reads, the number of characters of text and the declared reasons. `make gen` refuses reasons the server would refuse at start.
