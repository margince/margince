<!-- describes: scripts/dev-tunnel.sh scripts/dev-tunnel.mjs -->
# Reach a development stack from Meta and Zalo

Meta and Zalo call in with each customer message, so a stack on a laptop needs a public https address.
`make dev-tunnel` gives this worktree's stack one, through a Cloudflare quick tunnel and a small proxy in front of
the API. Telegram needs none of this, because Margince asks Telegram for its messages.

## Why a proxy

A tunnel shows whatever it points at to anyone who knows its address. Pointed at the API, it shows the whole dev
API, and a stack seeded with `make seed-dev` has an administrator whose password is in `scripts/seed-dev.sh`. The
proxy in `scripts/dev-tunnel.mjs` listens on `127.0.0.1` and passes on two kinds of path to the API:

- the webhook routes under `/v1/channel-events/`;
- Zalo's domain file, `/zalo_verifier<code>.html`, which the API serves itself.

One more path never reaches the API: Meta's return from **Connect with Meta**,
`/v1/channel-connections/whatsapp/signup/callback`. The proxy answers a `GET` of it with a redirect to the same path
and query on `http://localhost:<app port>`. The signup's nonce cookie is set on that host, so the signup finishes in
the browser that started it.

Every other path answers `404` and never reaches the API. The proxy reads the API port from the record `make dev`
writes for this worktree on each request, so it follows the stack when `make dev` runs again.

## Start the tunnel

Install `cloudflared`, start the stack with `make dev`, then run:

```sh
make dev-tunnel
```

It opens the tunnel to the proxy, never to the API port, and waits for the address Cloudflare prints, such as
`https://random-words.trycloudflare.com`. It then writes that address to `.env.local` as `MARGINCE_API_BASE_URL`,
restarts the stack, and prints the webhook URLs and the address of Zalo's domain file. The setup guides now show
webhook URLs on that host. The restart leaves out a `MARGINCE_API_BASE_URL` your shell exports, because `make dev`
would let that one win over `.env.local`.

It stays in the foreground. Ctrl-C closes the tunnel and puts `MARGINCE_API_BASE_URL` in `.env.local` back as it
was. Run `make dev` once more to put the stack back on that address. A Ctrl-C while the stack restarts also stops
the restart, and the message says to run `make dev`. A second `make dev-tunnel` in the same worktree is refused while the first runs.

A `429` at start means Cloudflare is throttling new quick tunnels: wait a minute and run it again. The address
changes on every start, and a quick tunnel cannot be pointed elsewhere later. So the steps in Meta and Zalo are redone
each time the tunnel restarts.

## What the address changes

`MARGINCE_API_BASE_URL` is also the Gmail connector's OAuth callback base, which the proxy does not pass on. Gmail on
this stack fails while the tunnel is up.

Two more limits follow from the proxy:

- **Connect with Meta** works only from this machine's browser. Add the `Connect with Meta` address the tunnel prints to
  **Valid OAuth Redirect URIs** in Facebook Login for Business, open the app at `http://localhost:<app port>`, and
  start the signup there. Meta returns to the tunnel, and the proxy sends the browser back to that host.
- The API sees every tunneled request as coming from the proxy, so all senders share one per-IP rate limit. That is
  fine for a short test. To split it, set `MARGINCE_TRUSTED_PROXIES=127.0.0.1/32` in `.env.local`, because the proxy
  connects from `127.0.0.1`. The value is a comma-separated list of CIDR prefixes, as the
  [configuration reference](../reference/configuration.md) describes.

## Pass Zalo's domain check

Zalo refuses a webhook URL until the app has verified its domain. A `trycloudflare.com` host has no DNS you can
edit, so use the HTML file method, which the API serves.

1. In the Zalo console, open **Domain verification**, add the tunnel host and choose the HTML file method.
2. In Margince, open the Zalo setup in **Add customer channel**. On the domain step, choose **Enter Zalo’s file**
   and paste the file name Zalo shows. The name is case sensitive, and Zalo's font draws a lowercase `l` like a
   capital `I`, so copy it rather than typing it.
3. In Zalo, choose **Authentication**. Then save the webhook URL from the setup guide on the app's **Webhook**
   page. Zalo's **Check** posts a sample message, and Margince answers `200` before any OA is connected.

Each new address is a new domain for Zalo, so these steps are redone with the file Zalo then gives. To keep the
code out of the database, set `MARGINCE_CAPTURE_ZALO_DOMAIN_VERIFIER` in `.env.local` to the part of the file name
between `zalo_verifier` and `.html`. The running API does not read `.env.local` again, so run
`env -u MARGINCE_API_BASE_URL make dev` in a second terminal and leave `make dev-tunnel` running. Without the
`env -u`, a base URL your shell exports wins over the tunnel's. Reload the setup step, which then shows the file as set by the server,
before you choose **Authentication** in Zalo.

WhatsApp needs no file: Meta verifies the callback URL with a challenge that the API answers, so only the tunnel
applies.
