<!-- describes: frontend/src/features/settings/channelinstallations.tsx frontend/src/features/settings/messagingserviceswitch.tsx backend/internal/compose/slackchanneloauth.go backend/internal/compose/teamsapp/package.go backend/internal/modules/chatlinks/slack/manifest.go -->
# Connect team messaging

Use this page to prepare an app registration for Messenger and channel sync. For everyday use and limits, read [Messaging apps](../handbook/messaging-apps.md).

## Choose the service

An administrator chooses the service in Settings; [Messaging apps](../handbook/messaging-apps.md#how-do-i-open-messaging-settings) has the steps on the screen. Switching disconnects the old service's shared and personal accounts and ends its channel links. History remains. Records can be linked to the new service. If cleanup fails, resolve the reported problem and retry the same selection.

On upgrade, the earliest shared connection keeps the workspace service choice. When there is no shared connection, the earliest retained personal consent determines it. Other services remain blocked until an administrator confirms a choice and completes cleanup.

A shared connection runs channel sync. Each colleague connects an account to send personal messages. For Slack, use the same app and workspace for both connections. For Teams, use the same app and Microsoft directory.

## Slack

1. Create a Slack app for the intended workspace. In Slack, open **Basic Information**, then **App Credentials**. Enter the **Client ID**, **Client Secret** and **Signing Secret** in Margince’s Slack app settings.
2. Choose **Download Slack app setup** in Margince. In the same Slack app, open **App Manifest**, apply the downloaded JSON and save it. It declares both OAuth redirect addresses, the bot and personal permissions, and the event subscription address. Keep the generated addresses unchanged.
3. Enable the event subscriptions. Margince can answer Slack's signed verification challenge before the bot is installed, using the configured signing secret.
4. Install or reconnect the shared Slack bot from Margince. Declare the app's actual distribution when asked. An app created from a manifest is not necessarily an internal app: a commercially distributed app without Marketplace approval can have lower history limits.
5. Add the bot to each channel to be linked. Each colleague connects a personal Slack account under **Settings**, **Connections**, **Messenger**.
6. Link a channel from a company, deal or project. Public channels support incoming summaries; outgoing CRM sharing requires a private internal audience and its separate review.

### Connect from localhost

Give Slack a public HTTPS route to the test API. Set `MARGINCE_API_BASE_URL` to the external API origin, restart the API and download the manifest again. The manifest registers the personal redirect at `/v1/messenger/slack/callback`, the shared bot redirect at `/v1/channel-providers/slack/callback`, and the Events API request URL at `/v1/channel-events/slack`. Route all three paths to the same test instance. Check that Slack marks the request URL **Verified**, then complete both sign-ins in the intended workspace. If the tunnel address changes, regenerate and apply the manifest before reconnecting.

For a customer deployment, use stable HTTPS addresses for the API and for Margince itself. Set `MARGINCE_PUBLIC_BASE_URL` to the web address channel members use. This is where **Written by Margince** should take a reader. See [configuration settings](../reference/configuration.md).

### Install in a customer workspace

A new Slack app is installable in its original workspace. To pilot the same app in another workspace, enable distribution in Slack and have the customer authorize installation through Margince in their workspace. Follow their workspace’s app approval process. For commercial distribution, Slack directs publishers to submit the app for Marketplace review. See [Slack’s distribution guide](https://docs.slack.dev/app-management/distribution/).

Record the actual distribution as the Slack app type in the service dialog before using personal Messenger, including when no shared bot is installed. Without confirmation, personal reads use conservative limits. For a commercially distributed app without Marketplace approval, Margince pauses automatic channel summaries. Choosing a distribution in Margince does not change the limits Slack applies. See [Slack’s history and replies rate limits](https://docs.slack.dev/changelog/2025/05/29/rate-limit-changes-for-non-marketplace-apps/).

Existing private-channel bot installations can refresh with their existing permissions. Reinstall to add public-channel reading. Old installations may retain a delegated history-reader consent in Slack; Margince does not use it. Reconnect the shared bot to replace older locally saved credentials. Review and revoke an obsolete grant in Slack after checking whether it also authorizes personal Messenger.

Reinstall after changing app permissions. A successful send does not prove reply-reading access. Check a thread with replies and a channel with enough messages to need another page.

## Microsoft Teams

1. Register a Microsoft app in the intended Microsoft directory. Configure its directory ID and app credentials in Margince's Microsoft app settings.
2. Have a directory administrator grant the delegated permissions displayed for personal Messenger. Colleagues cannot complete consent when the Microsoft directory requires administrator approval and it is missing.
3. Register the app's Teams bot with the event address shown in Margince. Download the Teams app package, upload it to Teams and add it to each intended team. Review the package's resource-specific permissions when installing.
4. Refresh installed teams in Margince and approve each intended team. The connection can include several approved teams in the same Microsoft directory.
5. Add the app separately to each private or shared channel you intend to link. Installation in the parent team does not grant access to those channels.
6. Connect a personal Teams account, then link an existing channel. Create channels and manage their members in Teams. Review the complete audience before enabling automatic CRM posts.

### Set the callback addresses

In the Azure Bot resource, enable the Microsoft Teams channel. Under **Configuration**, set the messaging endpoint to the event address shown in Margince. Its path is `/v1/channel-events/teams/bot`. In the Entra app registration, add the personal Messenger callback as a **Web** redirect URI. Its path is `/v1/messenger/teams/callback`.

For a localhost test, Microsoft needs a public HTTPS route to the bot endpoint. Margince builds both addresses from `MARGINCE_API_BASE_URL`, or from `MARGINCE_PUBLIC_BASE_URL` when it is not set. If that base is the tunnel, update both the Azure Bot messaging endpoint and the Entra redirect each time the tunnel address changes. To keep a localhost redirect, set the base to localhost and enter the bot endpoint with the tunnel host in place of localhost. For customer use, set the callback addresses on a stable host and use a Margince web address that channel members can open. A History link to localhost opens the reader’s own machine.

### Make the app available to a customer

Publishing to your own tenant's Teams app catalog makes the package available there. For a private customer deployment, the customer's Teams administrator can upload a package configured for that deployment, allow it under their policies and install it in the intended team. Public Teams Store distribution requires Microsoft approval. See [Microsoft’s Teams app publishing guide](https://learn.microsoft.com/en-us/microsoftteams/platform/concepts/deploy-and-publish/apps-publish-overview).

Check sign-in and consent in the customer's Microsoft directory. A registration that accepts accounts only in your own Microsoft directory cannot sign in a user from another directory for personal Messenger. Verify the customer team's bot installation and channel access in Margince before enabling posts.

Teams message notifications can be unavailable even when channel reads work. Margince continues polling in that case. An outside or unknown audience blocks automatic sharing; channel access alone does not grant permission to disclose a CRM record.

The manifest and membership requirements follow [Microsoft’s channel app guidance](https://learn.microsoft.com/en-us/microsoftteams/platform/build-apps-for-shared-private-channels).

## Check the connection

Use test conversations before enabling automatic sharing. Confirm the sender, a direct message, a group, replies, member changes, a file-only message, reconnect and revoked access. Check that a denied channel leaves other channels working, and that switching service rejects an old consent callback.

For channel sync, select **Preview and enable posts** on the linked record first, then **Enable CRM updates**. Do this for the Slack and the Teams test channel. A new channel link has posts turned off, so an email cannot reach the channel before this step. Then file a decision with a deadline from the test channel into the linked record. File the same message again and check that History contains one note. Send a long inbound email to the record with a decision, deadline and quoted earlier correspondence. Check that the channel summary keeps the decision and deadline. Select **Written by Margince** from the channel and verify that it opens that email in History.

For a Slack test, use **Create a channel** in Margince, confirm the new channel is private and check its members. Test **Link an existing channel** separately.

To retire a test channel, unlink its record, then archive the disposable channel in Slack or delete it in Teams. Keeping the app in the catalog allows it to be installed again. Restore any temporary upload policy assignments once testing is complete.

Local HTTP fixtures cover provider responses without accounts. They do not replace these checks against the registered apps. Keep automatic sharing off until the intended audience and access have been checked.
