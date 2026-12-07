<!-- describes: scripts/dev.sh -->
# Reach a development stack from Meta and Zalo

Meta and Zalo call in with each customer message, so a stack on a laptop needs a public https address. This page
sets one up with a Cloudflare quick tunnel and a small proxy in front of the API, and passes Zalo's domain check on
it. Telegram needs none of this, because Margince asks Telegram for its messages.

## Why a proxy

A tunnel shows whatever it points at to anyone who knows its address. Pointed at the API, it shows the whole dev
API, and a stack seeded with `make seed-dev` has an administrator whose password is in `scripts/seed-dev.sh`. The
proxy passes on only the webhook routes under `/v1/channel-events/`, and it serves Zalo's verifier file. Every other
path answers `404`. Use it even when you need no verifier file.

## Start the proxy

Set the values the commands below read. The API port is the one that `make dev` prints for this worktree: the
first worktree uses `18080`, and a linked worktree uses its own. The proxy port is any free port. The verifier
folder starts empty.

```sh
export API_PORT=18080
export PROXY_PORT=18081
export VERIFIER_DIR="$HOME/zalo-verifier"
export PROXY_SCRIPT="$HOME/zalo-proxy.mjs"
mkdir -p "$VERIFIER_DIR"
```

Save this as the file that `PROXY_SCRIPT` names, outside the checkout and with a name ending in `.mjs`. It serves
the files in the verifier folder and forwards the webhook routes to the API:

```js
import http from "node:http";
import fs from "node:fs";
import path from "node:path";

const [dir, listen, upstream] = [process.argv[2], Number(process.argv[3]), Number(process.argv[4])];
const verifier = /^\/zalo_verifier([A-Za-z0-9_-]+\.html)$/;

http.createServer((req, res) => {
  const url = req.url.split("?")[0];
  const file = verifier.exec(url);
  if (file && fs.existsSync(path.join(dir, file[1]))) {
    res.writeHead(200, { "content-type": "text/html; charset=utf-8" });
    return fs.createReadStream(path.join(dir, file[1])).pipe(res);
  }
  if (!url.startsWith("/v1/channel-events/")) {
    res.writeHead(404);
    return res.end();
  }
  const up = http.request({ host: "127.0.0.1", port: upstream, path: req.url, method: req.method, headers: req.headers }, (r) => {
    res.writeHead(r.statusCode, r.headers);
    r.pipe(res);
  });
  up.on("error", () => { res.writeHead(502); res.end(); });
  req.pipe(up);
}).listen(listen, "127.0.0.1");
```

Run it in its own terminal, because it stays in the foreground:

```sh
node "$PROXY_SCRIPT" "$VERIFIER_DIR" "$PROXY_PORT" "$API_PORT"
```

## Open the tunnel to the proxy

Install `cloudflared`. In a second terminal, with the same variables set, point a tunnel at the proxy port, never at
the API port. It also stays in the foreground:

```sh
cloudflared tunnel --url "http://localhost:$PROXY_PORT"
```

It prints an address like `https://random-words.trycloudflare.com`. A `429` at start means Cloudflare is
throttling new quick tunnels: wait a minute and run it again. The address changes on every start, and a quick
tunnel cannot be pointed elsewhere later. So everything below is redone when the tunnel restarts.

## Give the stack the address

Add the address to `.env.local`, then run `make dev` again:

```sh
MARGINCE_API_BASE_URL=https://random-words.trycloudflare.com
```

The setup guides now show webhook URLs on that host. The same setting is the Gmail connector's OAuth callback
base, which the proxy does not pass on. Gmail on this stack fails until you remove the line.

Delete the line and run `make dev` to put the stack back on `localhost`.

Two limits follow from the proxy:

- **Connect with Meta** does not work. Its callback is under `/v1/channel-connections/`, which the proxy does not
  pass on. Use **Enter details** for WhatsApp.
- The API sees every tunneled request as coming from the proxy, so all senders share one per-IP rate limit. That is
  fine for a short test. To split it, set `MARGINCE_TRUSTED_PROXIES=127.0.0.1/32` in `.env.local`, because the proxy
  connects from `127.0.0.1`. The value is a comma-separated list of CIDR prefixes, as the
  [configuration reference](../reference/configuration.md) describes.

## Pass Zalo's domain check

Zalo refuses a webhook URL until the app has verified its domain. A `trycloudflare.com` host has no DNS you can
edit, and the proxy serves no page to put a meta tag on, so use the HTML file method.

1. In the Zalo console, open **Domain verification**, add the tunnel host, choose the HTML file method and
   download the file.
2. Put the file in the verifier folder under the name Zalo shows after `zalo_verifier`. The name is case
   sensitive, and Zalo's font draws a lowercase `l` like a capital `I`. Copy it from the file Zalo downloaded.
3. In Zalo, choose **Authentication**. Then save the webhook URL from the setup guide on the app's **Webhook**
   page. Zalo's **Check** posts a sample message, and Margince answers `200` before any OA is connected.

WhatsApp needs no file: Meta verifies the callback URL with a challenge that the API answers, so only the proxy,
the tunnel and the address setting above apply.
