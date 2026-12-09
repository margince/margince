import assert from "node:assert/strict";
import {
  existsSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import http from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import {
  envValue,
  openTunnel,
  passes,
  startProxy,
  tunnelAddress,
  withEnvLine,
} from "./dev-tunnel.mjs";

function listen(server) {
  return new Promise((done) =>
    server.listen(0, "127.0.0.1", () => done(server.address().port)),
  );
}

async function stack(t) {
  const dir = mkdtempSync(join(tmpdir(), "margince-dev-tunnel-"));
  const seen = [];
  const api = http.createServer((req, res) => {
    if (req.url === "/v1/channel-events/cut-off") {
      res.writeHead(200, { "content-type": "text/plain" });
      res.write("half an answer");
      setTimeout(() => res.socket.destroy(), 10);
      return;
    }
    let body = "";
    req.on("data", (chunk) => {
      body += chunk;
    });
    req.on("end", () => {
      seen.push(`${req.method} ${req.url} ${body}`);
      res
        .writeHead(200, { "content-type": "text/plain" })
        .end(`api ${req.url}`);
    });
  });
  const apiPort = await listen(api);
  const stateFile = join(dir, "env");
  writeFileSync(stateFile, `SLUG=\nAPI_PORT=${apiPort}\nFE_PORT=8080\n`);
  const proxy = await startProxy(stateFile);
  t.after(() => {
    api.close();
    proxy.close();
    rmSync(dir, { recursive: true, force: true });
  });
  const call = (method, path, body) =>
    fetch(`http://127.0.0.1:${proxy.address().port}${path}`, {
      method,
      body,
    }).then(async (r) => [r.status, await r.text()]);
  return { proxy, stateFile, seen, call };
}

test("the proxy passes the webhooks and Zalo's domain file on to the stack's API", async (t) => {
  const { call, seen } = await stack(t);

  assert.deepEqual(await call("POST", "/v1/channel-events/zalo-oa", "{}"), [
    200,
    "api /v1/channel-events/zalo-oa",
  ]);
  assert.deepEqual(
    await call("GET", "/v1/channel-events/whatsapp?hub.challenge=7"),
    [200, "api /v1/channel-events/whatsapp?hub.challenge=7"],
  );
  assert.deepEqual(await call("GET", "/v1/channel-events/teams/graph"), [
    200,
    "api /v1/channel-events/teams/graph",
  ]);
  assert.deepEqual(await call("GET", "/zalo_verifierAbC_12-x.html"), [
    200,
    "api /zalo_verifierAbC_12-x.html",
  ]);
  assert.equal(seen[0], "POST /v1/channel-events/zalo-oa {}");
});

test("every other path answers 404 without reaching the API", async (t) => {
  const { call, seen } = await stack(t);

  for (const path of [
    "/",
    "/v1/me",
    "/v1/channel-connections/zalo-oa",
    "/v1/channel-events/../me",
    "/v1/channel-events/%2e%2e/me",
    "/v1/channel-events//me",
    "/zalo_verifier.html",
    "/zalo_verifierabc.html/x",
    "/healthz",
    "/mcp",
  ]) {
    assert.equal((await call("GET", path))[0], 404, path);
  }
  assert.deepEqual(seen, []);
});

test("a path that a client would clean up is refused as written", () => {
  for (const path of [
    "/v1/channel-events/../me",
    "/v1/channel-events/%2e%2e/me",
    "/v1/channel-events/zalo-oa/..",
    "/zalo_verifier../x.html",
    "/v1/channel-events/Zalo-OA",
  ]) {
    assert.equal(passes(path), false, path);
  }
  assert.equal(passes("/v1/channel-events/zalo-oa?x=../y"), true);
});

test("the proxy listens on this machine only", async (t) => {
  const { proxy } = await stack(t);
  assert.equal(proxy.address().address, "127.0.0.1");
});

test("with no stack recorded the proxy says to start one", async (t) => {
  const { call, stateFile } = await stack(t);
  rmSync(stateFile);

  const [status, body] = await call("POST", "/v1/channel-events/zalo-oa", "{}");
  assert.equal(status, 503);
  assert.match(body, /make dev/);
});

test("the address is read from what cloudflared prints", () => {
  assert.equal(
    tunnelAddress(
      "2026-12-09T10:00:00Z INF |  https://random-words-here.trycloudflare.com  |",
    ),
    "https://random-words-here.trycloudflare.com",
  );
  assert.equal(
    tunnelAddress("INF Requesting new quick Tunnel on trycloudflare.com..."),
    null,
  );
});

test("the base URL replaces its own line in .env.local and leaves the rest", () => {
  const before =
    "# MARGINCE_API_BASE_URL=\nGEMINI_API_KEY=k\nMARGINCE_API_BASE_URL=https://old.example\n";

  const tunnelled = withEnvLine(
    before,
    "MARGINCE_API_BASE_URL",
    "https://a-b.trycloudflare.com",
  );
  assert.equal(
    tunnelled,
    "# MARGINCE_API_BASE_URL=\nGEMINI_API_KEY=k\nMARGINCE_API_BASE_URL=https://a-b.trycloudflare.com\n",
  );
  assert.equal(
    envValue(tunnelled, "MARGINCE_API_BASE_URL"),
    "https://a-b.trycloudflare.com",
  );

  assert.equal(
    withEnvLine(tunnelled, "MARGINCE_API_BASE_URL", null),
    "# MARGINCE_API_BASE_URL=\nGEMINI_API_KEY=k\n",
  );
  assert.equal(
    withEnvLine("", "MARGINCE_API_BASE_URL", "https://x.trycloudflare.com"),
    "MARGINCE_API_BASE_URL=https://x.trycloudflare.com\n",
  );
  assert.equal(
    withEnvLine("MARGINCE_API_BASE_URL=x\n", "MARGINCE_API_BASE_URL", null),
    "",
  );
  assert.equal(
    envValue("# MARGINCE_API_BASE_URL=x\n", "MARGINCE_API_BASE_URL"),
    null,
  );
});

function fakeCloudflared(dir, script) {
  const path = join(dir, "cloudflared");
  writeFileSync(path, `#!${process.execPath}\n${script}\n`, { mode: 0o755 });
  return path;
}

function fakeRoot(t, envLocal) {
  const root = mkdtempSync(join(tmpdir(), "margince-dev-tunnel-root-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  if (envLocal !== null) writeFileSync(join(root, ".env.local"), envLocal);
  return root;
}

const printsAnAddress = `
  process.stderr.write("INF Requesting new quick Tunnel on trycloudflare.com...\\n");
  process.stderr.write("INF |  https://fake-words.trycloudflare.com  |\\n");
  setInterval(() => {}, 1000);`;

test("an open tunnel puts its address in .env.local before the stack restarts, and close puts the old one back", async (t) => {
  const root = fakeRoot(
    t,
    "GEMINI_API_KEY=k\nMARGINCE_API_BASE_URL=https://mine.example\n",
  );
  let seenAtRestart = "";
  const tunnel = await openTunnel({
    root,
    stateFile: join(root, "env"),
    cloudflared: fakeCloudflared(root, printsAnAddress),
    restart: async () => {
      seenAtRestart = readFileSync(join(root, ".env.local"), "utf8");
    },
  });

  assert.equal(tunnel.address, "https://fake-words.trycloudflare.com");
  assert.equal(
    envValue(seenAtRestart, "MARGINCE_API_BASE_URL"),
    "https://fake-words.trycloudflare.com",
  );
  await tunnel.close();
  assert.equal(
    readFileSync(join(root, ".env.local"), "utf8"),
    "GEMINI_API_KEY=k\nMARGINCE_API_BASE_URL=https://mine.example\n",
  );
});

test("a tunnel that prints no address leaves .env.local as it was", async (t) => {
  const root = fakeRoot(t, "GEMINI_API_KEY=k\n");
  let restarted = false;

  await assert.rejects(
    openTunnel({
      root,
      stateFile: join(root, "env"),
      cloudflared: fakeCloudflared(
        root,
        `process.stderr.write("ERR 429 Too Many Requests\\n"); process.exit(1);`,
      ),
      restart: async () => {
        restarted = true;
      },
    }),
    /cloudflared stopped with code 1; a 429 means/,
  );
  assert.equal(restarted, false);
  assert.equal(
    readFileSync(join(root, ".env.local"), "utf8"),
    "GEMINI_API_KEY=k\n",
  );
});

test("a stack that fails to restart closes the tunnel and takes the address back out", async (t) => {
  const root = fakeRoot(t, null);

  await assert.rejects(
    openTunnel({
      root,
      stateFile: join(root, "env"),
      cloudflared: fakeCloudflared(root, printsAnAddress),
      restart: async () => {
        throw new Error("make dev failed with code 1; its log says why");
      },
    }),
    /make dev failed/,
  );
  assert.equal(existsSync(join(root, ".env.local")), false);
});

test("an API that drops an answer halfway leaves the proxy serving", {
  timeout: 5000,
}, async (t) => {
  const { call } = await stack(t);

  await assert.rejects(call("GET", "/v1/channel-events/cut-off"));
  assert.deepEqual(await call("POST", "/v1/channel-events/zalo-oa", "{}"), [
    200,
    "api /v1/channel-events/zalo-oa",
  ]);
});

test("an API that is not listening answers 502", async (t) => {
  const { call, stateFile } = await stack(t);
  writeFileSync(stateFile, "API_PORT=1\n");

  assert.equal(
    (await call("POST", "/v1/channel-events/zalo-oa", "{}"))[0],
    502,
  );
});

test("a .env.local the tunnel had to make from the example is gone again after a failure", async (t) => {
  const root = fakeRoot(t, null);
  writeFileSync(join(root, ".env.example"), "# MARGINCE_API_BASE_URL=\n");

  await assert.rejects(
    openTunnel({
      root,
      stateFile: join(root, "env"),
      cloudflared: fakeCloudflared(root, printsAnAddress),
      restart: async () => {
        throw new Error("make dev failed with code 1; its log says why");
      },
    }),
    /make dev failed/,
  );
  assert.equal(existsSync(join(root, ".env.local")), false);
});
