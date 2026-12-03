# Set up business messaging

An operator and the account owner complete setup together. Margince saves credentials and captures supported events. Provider authorization, app approval and webhook subscriptions happen in the provider's console.

## Prepare the installation

1. Run the API and worker from the same build and installation. Configure their credential store consistently. See [configuration](../reference/configuration.md).
2. Configure a stable public HTTPS origin with `--public-base-url`. A separate public API origin uses `--api-base-url`. Use the webhook URL shown in **Setup guide**. Do not derive it from an untrusted request header.
3. Check that the worker runs the chat ingest jobs. Check object storage for WhatsApp and Zalo files. A reachable API without a worker can accept messages without filing them.
4. Create the reader team and add its readers. Decide whether the account stays held. Sharing needs `capture.shared_posture_allowed`.
5. Use synthetic customers for qualification. Keep credentials out of screenshots, issue bodies and support transcripts.

## Complete provider onboarding

| Provider | Account owner | Operator |
|---|---|---|
| WhatsApp Business | Grants access to the business assets and approves Coexistence consent | Completes supported Meta onboarding, subscribes the app to the account, then configures the webhook |
| Telegram Business | Links the business-enabled bot under Chat Automation once it is connected, and selects allowed chats | Turns on Business Mode, connects the bot before the owner links it, approves the account and chooses readers |
| Zalo OA | Authorizes the app for the OA and supplies a fresh OAuth grant | Configures webhook events and gives renewal exclusive use of the refresh token |

Follow [WhatsApp setup](connect-whatsapp.md), [Telegram setup](connect-telegram.md) or [Zalo setup](connect-zalo-oa.md). A saved form is not provider qualification. Follow [the live acceptance procedure](qualify-business-messaging.md) before relying on capture.

## Check setup with the team

1. Confirm the owner can still read and reply in each advertised native client.
2. Send a customer message and a native-app reply. Confirm both appear once on the same customer in History.
3. Repeat with a contact that already holds the customer's WhatsApp phone. Check a new customer separately.
4. Read with a member inside the team and a member outside it. Check contact fields separately from message bodies and files.
5. Confirm colleague accounts before trying forwarded customer messages. WhatsApp colleague confirmation needs a phone-based sender identity; a business-scoped ID alone is unsupported. Follow [the colleague handbook](../handbook/chat-accounts.md).
6. Check renewal, retry and disconnection using [the recovery procedure](recover-business-messaging.md).

## State the supported boundaries

Staff reply in the provider app. Business capture does not offer customer sending from Margince. Old chats are not imported. Telegram media are placeholders; WhatsApp and Zalo files are downloaded within the inbound limits. Company-account deletion notifications keep an already-filed CRM copy.

Zalo supplies no forward marker. A verified colleague's unquoted submissions to the company OA wait for an author. That chat is a submission channel for the colleague. A contact card must carry a usable customer account ID for automatic Zalo filing. Qualify real cards before advertising that workflow.

Provider plans, permissions, supported clients and fees can change. Check the owner's account against the provider's current documentation. Record the qualified clients and file types in the team's operating instructions. Simulated-provider tests do not establish live readiness.
