<!-- describes: scripts/dev.sh -->
# Reach a development stack from Meta and Zalo

Meta and Zalo call in with each customer message, so a stack on a laptop needs a public https address. This page
sets one up with a Cloudflare quick tunnel, and passes Zalo's domain check on it. Telegram needs none of this,
because Margince asks Telegram for its messages.

## Open the tunnel

Install `cloudflared`, start the stack with `make dev`, and open a tunnel to the API port that `make dev` prints:

```sh
cloudflared tunnel --url http://localhost:18080
```

It prints an address like `https://random-words.trycloudflare.com`. A `429` at start means Cloudflare is
throttling new quick tunnels: wait a minute and run it again. The address changes on every start, so everything
below is redone when the tunnel restarts.

## Give the stack the address

Add the address to `.env.local`, then run `make dev` again:

```sh
MARGINCE_API_BASE_URL=https://random-words.trycloudflare.com
```

The setup guides now show webhook URLs on that host. The same setting is the Gmail connector's OAuth callback
base, so Gmail on this stack needs the address registered as a redirect URI, or it fails until you remove the
line.

Delete the line and run `make dev` to put the stack back on `localhost`.

## Pass Zalo's domain check

Zalo refuses a webhook URL until the app has verified its domain. A `trycloudflare.com` host has no DNS you can
edit, and the API serves no page to put a meta tag on, so use the HTML file method. Zalo asks for the file at
`<address>/zalo_verifier<name>.html`, and the API does not serve that path, so a small proxy in front of the API
does.

1. In the Zalo console, open **Domain verification**, add the tunnel host, choose the HTML file method and
   download the file.
2. Put the file in an empty folder under the name Zalo shows after `zalo_verifier`. The name is case sensitive,
   and Zalo's font draws a lowercase `l` like a capital `I`. Copy it from the file Zalo downloaded.
3. Save this as `zalo-proxy.mjs` outside the checkout. It serves the files in that folder and forwards every
   other request to the API:

   ```js
   import http from "node:http";
   import fs from "node:fs";
   import path from "node:path";

   const [dir, listen, upstream] = [process.argv[2], Number(process.argv[3]), Number(process.argv[4])];
   const verifier = /^\/zalo_verifier([A-Za-z0-9_-]+\.html)$/;

   http.createServer((req, res) => {
     const file = verifier.exec(req.url.split("?")[0]);
     if (file && fs.existsSync(path.join(dir, file[1]))) {
       res.writeHead(200, { "content-type": "text/html; charset=utf-8" });
       return fs.createReadStream(path.join(dir, file[1])).pipe(res);
     }
     const up = http.request({ host: "127.0.0.1", port: upstream, path: req.url, method: req.method, headers: req.headers }, (r) => {
       res.writeHead(r.statusCode, r.headers);
       r.pipe(res);
     });
     up.on("error", () => { res.writeHead(502); res.end(); });
     req.pipe(up);
   }).listen(listen, "127.0.0.1");
   ```

4. Run `node zalo-proxy.mjs <folder> 18081 18080`, and open the tunnel to the proxy port, `18081`, instead of the
   API port. A quick tunnel cannot be pointed elsewhere later, so the proxy comes first. Repeat the steps above
   for the new address.
5. In Zalo, choose **Authentication**. Then save the webhook URL from the setup guide on the app's **Webhook**
   page. Zalo's **Check** posts a sample message, and Margince answers `200` before any OA is connected.

WhatsApp needs no file: Meta verifies the callback URL with a challenge that the API answers, so only the tunnel and the address setting above apply.
