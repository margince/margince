import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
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
import { createInterface } from "node:readline";
import test from "node:test";
import { fileURLToPath } from "node:url";
import {
  answerHeaders,
  apiPort,
  claimEnvFile,
  envValue,
  isSignupReturn,
  restartEnv,
  openTunnel,
  passes,
  signupReturnLocation,
  signupReturnPath,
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
    if (req.url === "/v1/channel-events/redirects") {
      res
        .writeHead(302, { location: "/v1/me", "set-cookie": "session=s" })
        .end();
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

test("Meta's signup return sends the browser to the local app with its query, and reaches no API", async (t) => {
  const { proxy, call, seen } = await stack(t);
  const target = `${signupReturnPath}?code=c-1&state=s.2#_=_`;
  const answer = await fetch(`http://127.0.0.1:${proxy.address().port}${target}`, {
    redirect: "manual",
  });

  assert.equal(answer.status, 302);
  assert.equal(
    answer.headers.get("location"),
    `http://localhost:8080${signupReturnPath}?code=c-1&state=s.2`,
  );
  assert.equal(answer.headers.get("set-cookie"), null);
  assert.deepEqual(await call("POST", "/v1/channel-events/whatsapp", "{}"), [
    200,
    "api /v1/channel-events/whatsapp",
  ]);
  assert.deepEqual(seen, ["POST /v1/channel-events/whatsapp {}"]);
});

test("the signup return keeps Meta's query and nothing else of the request's address", () => {
  assert.equal(
    signupReturnLocation("5173", `${signupReturnPath}?code=a%2Fb&state=s.1#_=_`),
    `http://localhost:5173${signupReturnPath}?code=a%2Fb&state=s.1`,
  );
  assert.equal(
    signupReturnLocation("5173", "//elsewhere.example/x?code=c"),
    `http://localhost:5173${signupReturnPath}?code=c`,
  );
});

test("only a GET of the exact signup return is sent back; the rest of signup stays behind the tunnel", async (t) => {
  const { call, seen } = await stack(t);

  assert.equal((await call("POST", signupReturnPath))[0], 404);
  for (const path of [
    "/v1/channel-connections/whatsapp/signup",
    "/v1/channel-connections/whatsapp/signup/numbers",
    "/v1/channel-connections/whatsapp/signup/connect",
    `${signupReturnPath}/x`,
    `${signupReturnPath}/../numbers`,
  ]) {
    assert.equal((await call("GET", path))[0], 404, path);
  }
  assert.deepEqual(seen, []);
  assert.equal(isSignupReturn("GET", `${signupReturnPath}?code=x`), true);
  assert.equal(isSignupReturn("HEAD", signupReturnPath), false);
});

test("with no app port recorded the signup return says to start the stack", async (t) => {
  const { call, stateFile } = await stack(t);
  writeFileSync(stateFile, "SLUG=\n");

  const [status, body] = await call("GET", `${signupReturnPath}?code=x`);
  assert.equal(status, 503);
  assert.match(body, /make dev/);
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

test("a redirect or cookie from the stack does not leave through the tunnel", async (t) => {
  const { proxy } = await stack(t);
  const answer = await fetch(
    `http://127.0.0.1:${proxy.address().port}/v1/channel-events/redirects`,
    { redirect: "manual" },
  );
  assert.equal(answer.status, 302);
  assert.equal(answer.headers.get("location"), null);
  assert.equal(answer.headers.get("set-cookie"), null);
  assert.deepEqual(
    answerHeaders({ "content-type": "text/html", location: "/", "x-a": "1" }),
    { "content-type": "text/html" },
  );
  assert.deepEqual(
    answerHeaders({ "content-encoding": "gzip", vary: "Accept-Encoding" }),
    { "content-encoding": "gzip", vary: "Accept-Encoding" },
  );
});

test("a recorded port that is not a port counts as no stack", (t) => {
  const dir = mkdtempSync(join(tmpdir(), "margince-dev-tunnel-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const stateFile = join(dir, "env");
  for (const [value, port] of [
    ["8081", 8081],
    ["", null],
    ["0", null],
    ["70000", null],
    ["80;x", null],
  ]) {
    writeFileSync(stateFile, `API_PORT=${value}\n`);
    assert.equal(apiPort(stateFile), port, value);
  }
  assert.equal(apiPort(join(dir, "missing")), null);
});

test("a stack name that make dev could not have made is refused before anything starts", () => {
  const run = spawnSync(
    process.execPath,
    [
      fileURLToPath(new URL("./dev-tunnel.mjs", import.meta.url)),
      "env",
      "a;b",
      "cloudflared",
    ],
    { encoding: "utf8" },
  );
  assert.equal(run.status, 1);
  assert.match(run.stderr, /a;b is not a stack name/);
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

test("a base URL is read as bash reads it: without its quotes or a comment after it", () => {
  const read = (line) => envValue(`${line}\n`, "MARGINCE_API_BASE_URL");
  assert.equal(read('MARGINCE_API_BASE_URL="https://old.example" # local'), "https://old.example");
  assert.equal(read("MARGINCE_API_BASE_URL='https://old.example'"), "https://old.example");
  assert.equal(read("MARGINCE_API_BASE_URL=https://old.example # local"), "https://old.example");
  assert.equal(read("MARGINCE_API_BASE_URL=https://old.example/#frag"), "https://old.example/#frag");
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

test("close keeps what the engineer wrote to .env.local while the tunnel ran", async (t) => {
  const root = fakeRoot(t, "GEMINI_API_KEY=k\n");
  const envFile = join(root, ".env.local");
  const tunnel = await openTunnel({
    root,
    stateFile: join(root, "env"),
    cloudflared: fakeCloudflared(root, printsAnAddress),
    restart: async () => {},
  });
  writeFileSync(
    envFile,
    `${readFileSync(envFile, "utf8")}MARGINCE_CAPTURE_ZALO_DOMAIN_VERIFIER=abc\n`,
  );

  await tunnel.close();
  assert.equal(
    readFileSync(envFile, "utf8"),
    "GEMINI_API_KEY=k\nMARGINCE_CAPTURE_ZALO_DOMAIN_VERIFIER=abc\n",
  );
});

test("a .env.local the tunnel made stays once the engineer has written to it", async (t) => {
  const root = fakeRoot(t, null);
  const envFile = join(root, ".env.local");
  const tunnel = await openTunnel({
    root,
    stateFile: join(root, "env"),
    cloudflared: fakeCloudflared(root, printsAnAddress),
    restart: async () => {},
  });
  writeFileSync(
    envFile,
    `${readFileSync(envFile, "utf8")}MARGINCE_CAPTURE_ZALO_DOMAIN_VERIFIER=abc\n`,
  );

  await tunnel.close();
  assert.equal(
    readFileSync(envFile, "utf8"),
    "MARGINCE_CAPTURE_ZALO_DOMAIN_VERIFIER=abc\n",
  );
});

test("a .env.local the engineer makes while cloudflared starts is theirs, not the tunnel's", async (t) => {
  const root = fakeRoot(t, null);
  const envFile = join(root, ".env.local");
  writeFileSync(join(root, ".env.example"), "# MARGINCE_API_BASE_URL=\n");
  const opening = openTunnel({
    root,
    stateFile: join(root, "env"),
    cloudflared: fakeCloudflared(root, printsAnAddress),
    restart: async () => {},
  });
  writeFileSync(envFile, "GEMINI_API_KEY=k\nMARGINCE_API_BASE_URL=https://mine.example\n");
  const tunnel = await opening;

  assert.equal(tunnel.before, "https://mine.example");
  await tunnel.close();
  assert.equal(
    readFileSync(envFile, "utf8"),
    "GEMINI_API_KEY=k\nMARGINCE_API_BASE_URL=https://mine.example\n",
  );
});

test("repeated base URL lines come back in their order, so the same one wins", async (t) => {
  const before =
    "MARGINCE_API_BASE_URL=https://first.example\nGEMINI_API_KEY=k\nexport MARGINCE_API_BASE_URL=https://last.example\n";
  const root = fakeRoot(t, before);
  const tunnel = await openTunnel({
    root,
    stateFile: join(root, "env"),
    cloudflared: fakeCloudflared(root, printsAnAddress),
    restart: async () => {},
  });

  assert.equal(tunnel.before, "https://last.example");
  await tunnel.close();
  assert.equal(
    readFileSync(join(root, ".env.local"), "utf8"),
    "GEMINI_API_KEY=k\nMARGINCE_API_BASE_URL=https://first.example\nexport MARGINCE_API_BASE_URL=https://last.example\n",
  );
});

test("a stop while the stack restarts closes the tunnel and puts .env.local back", async (t) => {
  const root = fakeRoot(t, "GEMINI_API_KEY=k\n");
  const starting = new AbortController();

  await assert.rejects(
    openTunnel({
      root,
      stateFile: join(root, "env"),
      cloudflared: fakeCloudflared(root, printsAnAddress),
      restart: () => {
        starting.abort();
        return new Promise(() => {});
      },
      signal: starting.signal,
    }),
    /stopped while the stack restarted\. Run make dev to put it back on localhost\./,
  );
  assert.equal(
    readFileSync(join(root, ".env.local"), "utf8"),
    "GEMINI_API_KEY=k\n",
  );
});

test("the restart does not inherit a base URL the shell exports, so .env.local's wins", () => {
  assert.deepEqual(
    restartEnv({ PATH: "/bin", MARGINCE_API_BASE_URL: "https://old.example" }),
    { PATH: "/bin" },
  );
});

test("a state file that cannot be read counts as no stack", (t) => {
  const dir = mkdtempSync(join(tmpdir(), "margince-dev-tunnel-state-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));

  assert.equal(apiPort(join(dir, "gone")), null);
  assert.equal(apiPort(dir), null);
});

test("a stop that came before openTunnel looked writes nothing and restarts nothing", async (t) => {
  const root = fakeRoot(t, "GEMINI_API_KEY=k\n");
  let restarted = false;

  await assert.rejects(
    openTunnel({
      root,
      stateFile: join(root, "env"),
      cloudflared: fakeCloudflared(root, printsAnAddress),
      restart: async () => {
        restarted = true;
      },
      signal: AbortSignal.abort(),
    }),
    /stopped before the tunnel was ready/,
  );
  assert.equal(restarted, false);
  assert.equal(
    readFileSync(join(root, ".env.local"), "utf8"),
    "GEMINI_API_KEY=k\n",
  );
});

test("a second tunnel on the same .env.local is refused until the first closes", async (t) => {
  const root = fakeRoot(t, "MARGINCE_API_BASE_URL=https://mine.example\n");
  const open = () =>
    openTunnel({
      root,
      stateFile: join(root, "env"),
      cloudflared: fakeCloudflared(root, printsAnAddress),
      restart: async () => {},
    });
  const first = await open();

  await assert.rejects(open(), /already running for this worktree/);
  assert.equal(
    envValue(readFileSync(join(root, ".env.local"), "utf8"), "MARGINCE_API_BASE_URL"),
    first.address,
  );
  await first.close();
  const second = await open();
  await second.close();
  assert.equal(
    readFileSync(join(root, ".env.local"), "utf8"),
    "MARGINCE_API_BASE_URL=https://mine.example\n",
  );
  assert.equal(existsSync(join(root, ".env.local.tunnel")), false);
});

test("a claim left by a tunnel whose process is gone is taken over", (t) => {
  const root = fakeRoot(t, "");
  const gone = spawnSync(process.execPath, ["-e", ""]).pid;
  writeFileSync(join(root, ".env.local.tunnel"), String(gone));

  const release = claimEnvFile(join(root, ".env.local"));
  assert.equal(
    readFileSync(join(root, ".env.local.tunnel"), "utf8"),
    String(process.pid),
  );
  release();
  assert.equal(existsSync(join(root, ".env.local.tunnel")), false);
});

test("tunnels that start at once leave exactly one holding the claim", async (t) => {
  const root = fakeRoot(t, "");
  const envFile = join(root, ".env.local");
  writeFileSync(`${envFile}.tunnel`, String(spawnSync(process.execPath, ["-e", ""]).pid));
  const module = new URL("./dev-tunnel.mjs", import.meta.url).href;
  // Every child loads the module first and claims only on the shared go, so the
  // claims race. Each keeps what it took until the test ends, so no later child
  // can take a claim over from a winner that already left.
  const contender = `
    const { claimEnvFile } = await import(${JSON.stringify(module)});
    console.log("ready");
    process.stdin.once("data", () => {
      try { claimEnvFile(${JSON.stringify(envFile)}); console.log("took"); }
      catch { console.log("refused"); }
    });`;
  const children = Array.from({ length: 16 }, () =>
    spawn(process.execPath, ["--input-type=module", "-e", contender], {
      stdio: ["pipe", "pipe", "inherit"],
    }),
  );
  t.after(() => {
    for (const child of children) child.kill();
  });
  const lines = children.map((child) => {
    const reader = createInterface({ input: child.stdout });
    const next = () => new Promise((done) => reader.once("line", done));
    return { child, next };
  });
  await Promise.all(lines.map(({ next }) => next()));
  const answers = lines.map(({ next }) => next());
  for (const { child } of lines) child.stdin.write("go\n");

  const taken = (await Promise.all(answers)).filter((answer) => answer === "took");
  assert.equal(taken.length, 1);
  assert.equal(existsSync(`${envFile}.tunnel.lock`), false);
});
