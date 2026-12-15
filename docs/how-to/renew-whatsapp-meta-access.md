# Renew a WhatsApp number's Meta access

A number connected with **Connect with Meta** holds a token that Meta ends after 60 days. Margince keeps that day,
warns two weeks ahead, and renews the same connection when an admin connects with Meta again. This page is for
whoever runs the installation; [connecting-whatsapp-and-zalo.md](../handbook/connecting-whatsapp-and-zalo.md) covers
the screen, and [connect-whatsapp.md](connect-whatsapp.md) covers the signup itself.

## Where the end comes from

The configuration template **WhatsApp Embedded Signup Configuration With 60 Expiration Token** issues a token that
Meta ends after 60 days. At the code exchange, `GET /debug_token` answers `expires_at` and `data_access_expires_at` in
Unix seconds, `0` for never. A token keeps its `expires_at` in `channel_connection.token_expires_at`, and a token whose
`expires_at` is `0` keeps no end. `data_access_expires_at` is never the end, whether it comes first or alone: no test
shows Meta refusing Cloud API calls once data access ends, and a false end would ask for a renewal of a working number.

A number connected by hand with **Enter details** keeps no end, because its system-user token does not run out.
**Replace credentials** (`PATCH /v1/channel-connections/whatsapp/{id}/credentials`) clears the end for the same
reason.

## The warning

`WhatsAppConnection` carries the end as `tokenExpiresAt`, and `tokenWarnsAt` 14 days earlier. The window is
`WhatsAppTokenWarnWithin` in `backend/internal/modules/capture/whatsapptokenexpiry.go`. Only someone with the
business's Meta login can renew the token, and two weeks leave time to reach whoever holds that login.

- From `tokenWarnsAt`, the number's row reads **Meta access ends soon** with the day. System health counts the number
  under `messaging_token_expiring`, and Home lists it, unless a concern that ranks higher in `messagingConcernOf` holds,
  such as failed filing or refused deliveries.
- From `tokenExpiresAt`, the row reads **Meta access ended**. System health counts the number under
  `messaging_token_refused`, even before a call to Meta has met the refusal.
- A Zalo row also has a `token_expires_at`, but Margince renews that token on its own, so it counts under neither.

Inbound text messages still file after the end, because Meta signs them with the app secret. Replies, media downloads and
**Check setup** need the token and fail. When Meta refuses a file's download for the token, the message and its
caption are not filed.

## Renew the token

The row's **Connect with Meta again** runs the same signup as a first connect. The admin picks the same business and
number in Meta's window.

1. `GET /v1/channel-connections/whatsapp/signup/numbers` names a live number's `connectionId`, and the pick says
   **Connected** for it. Its `renewal` says whether the connect renews it: `renews`, `entered_by_hand` or `own_app`.
2. `POST /v1/channel-connections/whatsapp/signup/connect` for that number renews the connection and answers `200`.
   `readerTeamId` may be left out, because the connection keeps its readers. The admin needs update on
   `channel_connection`. Only a number a signup through this Meta app connected is renewed; the next list says which.

A signup seals the Meta app's id with the number's secrets, and the renewal compares that id, never the secret. So
after an admin resets the app secret in Meta and saves the new one, **Connect with Meta again** gives each number the
new secret. A number of the other two kinds below answers `409` and keeps its credentials; **Replace credentials**
changes them.

| The number | `renewal` | The connect answers |
|---|---|---|
| Connected by a signup through this Meta app | `renews` | `200`, renewed |
| Connected by a signup through another Meta app | `own_app` | `409` `whatsapp_number_on_own_app`: that app keeps sending its deliveries, signed with its own secret |
| Entered by hand, or after **Replace credentials** | `entered_by_hand` | `409` `whatsapp_number_entered_by_hand`: its pasted token may never end, and the signup's would |

A number a signup connected before the app id was sealed has none. It counts as `renews` when it keeps a token end,
which only a signup records, and as `entered_by_hand` without one.

A renewal then takes two more steps:

1. It refuses an account whose events another address receives, as a first connect does. It subscribes the app again
   with the number's own verify token, and confirms the subscription.
2. It seals the new token, the app secret and the app id in place of the old ones. It keeps the new end and the kind
   of number the signup chose, in one transaction with the audit row. The audit row records the old and the new
   `token_expires_at` and `signup_kind`.

`WhatsAppConnection.signupKind` is that kind: `coexistence` or `cloud_api`. A renewal sets it to the kind its own
signup chose. It is absent for a number entered by hand and after **Replace credentials**, and for a number a signup
connected before the column existed until its next signup.

The connection id, seat, readers, verify token and filed messages stay, and the number is not registered again. When
Meta refuses a step, nothing is written and the number keeps its old token until that token ends.

## Why there is no background renewal

Meta documents a server-side refresh (`fb_exchange_token` with `set_token_expires_in_60_days=true`) only for expiring
tokens a business makes for its own system users, in
[Install Apps, Generate, Refresh, and Revoke Tokens](https://developers.facebook.com/docs/business-management-apis/system-users/install-apps-and-generate-tokens).
It documents no refresh for the business integration token that Embedded Signup issues. So Margince renews nothing in
the background, and only a new login renews the token.

## What the tests prove, and what needs a live account

`backend/internal/compose/whatsappedge/whatsapptokenexpiry_integration_test.go` fakes Meta and proves:

- the end read from `debug_token` and kept with the connection;
- no warning before the window, `messaging_token_expiring` in System health and on Home inside it, and
  `messaging_token_refused` past the end;
- no end for a number connected by hand, and none after **Replace credentials**;
- a second signup for the number renewing the same connection with the new end, and a refused renewal leaving the
  old token.

`whatsapprenewal_integration_test.go` beside it proves a renewal after the app secret is reset, and the refusals of a
number entered by hand and of one connected through another Meta app.

These need a live Meta app: that `debug_token` answers the 60-day `expires_at` for a signup token, and that a second
signup for a connected number gives it a new token.
