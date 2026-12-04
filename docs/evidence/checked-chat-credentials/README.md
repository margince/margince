# Video walkthrough: chat credentials are checked before they are saved

`walkthrough.gif` (6 MB, 860 pixels wide, 0:41) is one continuous Playwright session against a
local `make dev` stack with `make seed-dev` data, played at 1.33 times the speed. Nothing is cut or
re-ordered. The dark strip at the bottom is a caption the recording script adds; everything above
it is the application. The times below are those of the recording, before the speed-up.

## How the stack was set up

- The API and worker are the binaries `make dev` builds from this branch.
- Zalo and Meta are one local fake, served over TLS on `openapi.zalo.me`, `oauth.zaloapp.com` and
  `graph.facebook.com` through hosts entries, with a throwaway certificate authority the API was
  started to trust. The real Zalo and Graph clients run unchanged.
- The Zalo fake answers the OA profile read and the token refresh. A refresh token works once, as on
  Zalo: the fake deletes it and issues a new pair. So the script can check after each scene whether
  a token was spent.
- The Meta fake answers the app, phone number and subscription reads, and refuses an
  `appsecret_proof` made with another app's secret, as Meta does.
- The Graph client refuses private and loopback addresses, so `graph.facebook.com` points at a
  public test address added to the loopback interface.

## Timeline

| Time | What is on screen |
|---|---|
| 0:06 | **1** Connect a Zalo Official Account with an access and a refresh token of another OA. |
| 0:09 | Refused: the tokens belong to another OA, and the message says to create a new pair. The script checks that the fake still holds the pasted refresh token, so Zalo did not spend it. |
| 0:14 | **2** The same form with this OA's own tokens. |
| 0:16 | Connected. The setup guide opens; Margince sealed the pair Zalo renewed, not the pasted one. |
| 0:24 | **3** Replace credentials with a wrong app secret. |
| 0:26 | Refused: Zalo refused the refresh token with this app ID and app secret. Nothing was saved. |
| 0:31 | **4** The right app secret. The dialog closes, capture stays connected, and the fake shows the new refresh token used. |
| 0:39 | **5** Connect a WhatsApp number: find numbers, pick one, verify and connect. |
| 0:42 | The Meta setup guide: number verified and app subscribed. |
| 0:49 | **6** Replace the WhatsApp credentials with the secret of another app. |
| 0:50 | Refused: the app secret is not the secret of the app that issued the token. Nothing was saved. |
