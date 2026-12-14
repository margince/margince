# Recover business messaging

Keep the account connected while diagnosing capture. Disconnecting rejects new events and destroys credentials. It withdraws capture rather than diagnosing a failure.

## Locate the failed boundary

1. Read the account's row. **Last event received** says when the newest event arrived, and **Last event processed** when an event was last processed. Both measure events: a WhatsApp reaction moves both and is discarded. The status is separate from them. **Capturing** can rest on a non-message event. **Last event processed** shows only while processing lags and only after an earlier event was processed, so a first event waiting over ten minutes shows **Delayed** with no processed stamp. A **Paused** row still shows **Last event received**, and **Last event processed** under the same lag rule. **Needs attention**, **Deliveries refused**, **Paused** and **Bot stopped** take priority over **Delayed**. None of this attests complete history.
2. If nothing arrived, check the public URL, provider subscription, account and app IDs, signing secret and delivery log. For Telegram, check the poller and approved business link.
3. If events arrived but History is missing, check **System health** for failed or queued ingest jobs. Check the worker, database, vault and object storage.
4. Check customer identity, duplicates and reader-team membership before assuming a message is absent.
5. Record the possible missing interval. A later successful event does not prove that an earlier failed job recovered.

## Replace credentials in place

Choose **Replace credentials** in the **…** menu on the WhatsApp or Zalo account's row. On a row that says **Deliveries refused**, or whose access needs renewing, it is the row's own button instead; [Fix business messaging](../handbook/business-messaging-recovery.md#how-do-i-replace-expired-credentials) shows the row. For **Deliveries refused**, use it only if the WhatsApp app secret or the Zalo OA secret key changed at the provider: a count alone does not prove the saved one wrong. Supply fresh credentials for the same account. Margince preserves the account, seat, conversation keys and WhatsApp verification token. Configure a changed signing secret in the provider console too.

For Zalo, obtain a fresh access and refresh token pair together. Do not spend its single-use refresh token in another tool. If renewal fails after the provider issued a replacement but before it was stored, obtain a fresh grant. Reusing the old pair cannot repair that failure.

For WhatsApp, **Setup guide → Show verify token** retrieves the token again. This read requires a human administrator and returns no access token or app secret. The response must not be cached.

## Retry retained failures

After correcting the cause, choose **Retry failed events** in the **…** menu on the connection's row. The menu offers it only to a reader with `channel_connection` update permission, on these rows, and its presence does not signal that retained failures exist:

- the Telegram bot in status `connected` or `reauth_required` (`botRetryable`), so not while another reader holds its updates;
- a Telegram Business account in status `connected` with capture on, so an account back in **Waiting for approval** has no retry until it is approved again;
- a WhatsApp or Zalo account in status `connected` or `reauth_required` with capture on.

A paused account offers no retry until capture resumes. The route is `POST /v1/channel-connections/{id}/retry`. It retries up to 100 discarded ingest jobs from the current capture period whose originals remain retained. Repeat when more remain. An ingest job that failed before a pause stays out after resume, even with its original retained, so retry before you pause capture. No route reaches such a job. A customer message lost this way comes back only if the customer sends it again, and a lost reaction or edit does not come back. Running, completed and already queued jobs stay untouched. Unsent author questions refused before delivery are rearmed too, on a connected account, whichever capture period they failed in. A question whose delivery outcome is unknown is not repeated.

Retrying a Telegram Business account selects only its retained failures. Retrying the parent bot skips business links waiting for approval or switched off. Normal admission, erasure, idempotency and reader checks still apply. Missing or erased originals are not recreated.

The response counts queued attempts, not successful filing, and a line on the account's row shows that count. The count can be zero. Check jobs and customer History after the worker completes them. A permanently unavailable file can remain missing even when its text was filed.

## Recover a provider delivery gap

Keep the public endpoint stable and restore it promptly. Provider retries can replay events that the endpoint failed to accept. Once those retries end, this connector has no general history import to fill the gap.

Compare affected native-app conversations with History. Record missing customer information on the contact. Do not infer a complete interval from a later successful webhook or a green readiness check.

## Replace a Telegram bot

Rotating a token for the same bot preserves business links. Switching bots retires them. Each owner links the replacement, selects allowed chats and waits for approval. Messages before approval are discarded. Complete the two-direction test again.
