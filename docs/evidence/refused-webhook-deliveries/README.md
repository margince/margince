# Video walkthrough: webhook deliveries refused for a bad signature

[`walkthrough.gif`](walkthrough.gif) (5 MB, 860 pixels wide, 0:40) is one continuous Playwright session against a
local `make dev` stack, played at normal speed. The first four seconds, while the page loads, are
trimmed; nothing else is cut or re-ordered. The times below are times in the trimmed clip. The dark strip at the bottom is a caption the recording
script adds; everything above it is the application.

## How the stack was set up

- The API and worker are the binaries `make dev` builds from this branch, on an empty database.
  Before recording, the script described the company, finished the setup wizard and made a reader
  team through the API, so the settings pages open.
- Meta and Zalo are one local fake, served over TLS on `graph.facebook.com`, `openapi.zalo.me` and
  `oauth.zaloapp.com` through hosts entries, with a throwaway certificate authority the API was
  started to trust. The WhatsApp number was connected with the verify step, against that fake.
- The script posts each webhook delivery straight to the API's `/v1/channel-events/whatsapp` and
  `/v1/channel-events/zalo-oa` routes, signed the way Meta and Zalo sign them, and checks the
  status code of each answer.

## Timeline

| Time | What is on screen |
|---|---|
| 0:03 | **1** A connected WhatsApp number. A delivery signed with the saved app secret is answered 200; the row says Events received. |
| 0:07 | **2** The app secret is reset in Meta. Three deliveries signed with the new secret arrive; each is answered 403. |
| 0:12 | The row says Deliveries refused, names the count and the time of the first refusal, and puts Replace credentials first. |
| 0:19 | **3** Replace credentials: the access token and the new app secret. Margince checks them with the fake before it saves them. |
| 0:25 | **4** The next delivery verifies and is stored. The refused count is gone and the row says Events received. |
| 0:31 | **5** A Zalo Official Account event signed with an OA secret key Margince does not hold is refused, and the row counts it in the singular. |
