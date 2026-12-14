<!-- describes: frontend/src/components/oauth-app-steps.tsx frontend/src/components/meta-app-check.tsx backend/internal/modules/capture/metaappcheck.go backend/internal/modules/capture/whatsapp/appcheck.go backend/internal/modules/capture/whatsapp/appevents.go -->
# Set up the Meta app for WhatsApp

**Connect with Meta** logs each business in to one shared Meta app. This page sets up that app once for the
installation and checks it. Connecting a number through it is in [connect-whatsapp.md](connect-whatsapp.md), and
[connecting-whatsapp-and-zalo.md](../handbook/connecting-whatsapp-and-zalo.md) covers the screen.

## Set it up

Follow these steps in the order of the **Set up Meta app** drawer:

1. Tech Provider first. The business that owns the app must be verified, onboard as a
   [Tech Provider](https://developers.facebook.com/documentation/business-messaging/whatsapp/solution-providers/get-started-for-tech-providers),
   and pass App Review for `whatsapp_business_management` and `whatsapp_business_messaging`. Onboarding cannot be
   undone. Until then Meta's window stops a business outside the app with "can't onboard customers right now", and
   only users with a role on the app can test.
2. A Meta app of type **Business** with the use case **Connect with customers through WhatsApp**.
3. In **Facebook Login for Business → Settings**, turn on **Client OAuth login**, **Web OAuth login** and
   **Use Strict Mode for redirect URIs**. Add the address that Margince lists for the app as **Connect with Meta return**
   (`<api base>/v1/channel-connections/whatsapp/signup/callback`) to **Valid OAuth Redirect URIs**.
4. In **Facebook Login for Business → Configurations**, **Create from template** with **WhatsApp Embedded Signup
   Configuration With 60 Expiration Token**. A **General** configuration does not work and cannot be changed to
   another type later. The token this configuration issues to a business expires after 60 days. Keep the
   configuration id.
5. In **Use cases → Customize → Configuration**, subscribe the webhook fields `messages` and `smb_message_echoes`.
   The signup's `override_callback_uri` changes only where Meta sends an account's events. Meta's
   [webhook override guide](https://developers.facebook.com/docs/whatsapp/embedded-signup/webhooks/override) sends
   only the fields the app subscribes, so the app-level subscription stays needed. Meta's panel asks for an app
   callback URL and verify token before it lists the fields. That address receives only the events no override
   names. This installation's webhook answers Meta's check only with the verify token of a connected number.
6. In Margince, the app id, app secret and configuration id in **Meta app for WhatsApp**, the row under the
   numbers of the **WhatsApp Business** card
   (`PUT /v1/installation/oauth-apps/meta` with `client_id`, `client_secret` and `config_id`). The secret is sealed.
   The drawer labels them **App ID**, **App secret** and **Configuration ID**, as Meta does.

## Check the Meta app

After a save, the drawer runs **Check Meta app** and stays open on the result. The row's **…** menu runs it again
(`POST /v1/installation/oauth-apps/meta/check`, admin only, nothing written). It reads the stored app with its
sealed secret and answers one line per check:

| Line | Meta call | Result |
|---|---|---|
| `app_secret` | `GET /oauth/access_token` with `grant_type=client_credentials`, then `GET /{app-id}?fields=name` with that app token | `passed` with the app's name, or `failed`: Meta refused the pair, so the secret does not belong to the app id |
| `webhook_messages` | `GET /{app-id}/subscriptions`, the `whatsapp_business_account` object | `passed`, or `failed` when `messages` is missing |
| `webhook_smb_message_echoes` | the same answer | `passed`, or `warning` when `smb_message_echoes` is missing; only a Coexistence number needs it |
| `signup_configuration` | none | always `at_first_signup`: Meta documents no read of a login configuration, so its dialog judges the configuration id and the return address at the first signup |

A line Meta did not answer for is `not_run`. When `app_secret` fails, the check stops there and the webhook lines are
`not_run` too. The check still answers `200`, so a save made while Meta is down stays saved. The server log line
`meta app check: a step did not pass` holds the step, Meta's error code and `meta_message`; never the secret.

## What the tests cover, and what needs a live app

The integration tests in `backend/internal/compose/integration/metaappcheck_http_integration_test.go` run against
the Graph fake in `whatsapptest`. The right pair names the app, and a secret of another app fails. A missing webhook
field fails or warns. Meta down keeps the save, with every line but `signup_configuration` not run.

These need a live Meta app before you trust them:

- Meta's refusal of a secret of another app, and its error code.
- The shape of `fields` in `GET /{app-id}/subscriptions`. Meta's reference lists names, and Margince reads objects
  with a name, as Meta's answers carry them.
