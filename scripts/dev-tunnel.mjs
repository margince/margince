import { spawn } from "node:child_process";
import {
  existsSync,
  mkdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import http from "node:http";
import { dirname, join, resolve } from "node:path";
import { createInterface } from "node:readline";
import { fileURLToPath } from "node:url";

// A tunnel shows what it points at to anyone with its address, and a seeded dev
// stack has an administrator whose password is in the tree. So the tunnel points
// at this proxy, which passes on only what Meta and Zalo call.
const passedPaths = [
  /^\/v1\/channel-events\/[a-z-]+(\/[a-z-]+)?$/,
  /^\/zalo_verifier[A-Za-z0-9_-]+\.html$/,
];

// Meta sends the admin's browser here after Connect with Meta. The signup's
// nonce cookie is on the local app's host, so the browser goes back there with
// the same path and query; the tunnel itself passes nothing to the stack.
export const signupReturnPath = "/v1/channel-connections/whatsapp/signup/callback";

export function isSignupReturn(method, target) {
  return method === "GET" && target.split("?")[0] === signupReturnPath;
}

// Only Meta's query comes from the request; the address and path are fixed here,
// so the tunnel can send a browser nowhere but the stack's own return page.
export function signupReturnLocation(port, target) {
  const query = new URLSearchParams(target.split("?")[1]?.split("#")[0] ?? "");
  const location = new URL(signupReturnPath, `http://localhost:${Number(port)}`);
  location.search = query.toString();
  return location.href;
}

export const baseUrlSetting = "MARGINCE_API_BASE_URL";

const noStack = "No dev stack is running. Start it with make dev.\n";

// Only what a webhook or Zalo's file check reads goes back out: a Location or a
// Set-Cookie from the stack stays behind the tunnel. The body passes as the API
// encoded it, so its encoding goes with it.
const answeredHeaders = [
  "content-type",
  "content-length",
  "content-encoding",
  "vary",
  "cache-control",
];

export function answerHeaders(headers) {
  const kept = {};
  for (const name of answeredHeaders) {
    if (headers[name] !== undefined) kept[name] = headers[name];
  }
  return kept;
}

// `make dev-stop` removes the state file whenever it likes, so a read that
// finds it gone counts as no stack.
export function apiPort(stateFile) {
  return statePort(stateFile, "API_PORT");
}

export function appPort(stateFile) {
  return statePort(stateFile, "FE_PORT");
}

function statePort(stateFile, name) {
  let state;
  try {
    state = readFileSync(stateFile, "utf8");
  } catch {
    return null;
  }
  const port = Number(envValue(state, name));
  return Number.isInteger(port) && port > 0 && port < 65536 ? port : null;
}

export function passes(target) {
  const path = target.split("?")[0];
  return passedPaths.some((route) => route.test(path));
}

export function tunnelAddress(line) {
  return /https:\/\/[a-z0-9-]+\.trycloudflare\.com/.exec(line)?.[0] ?? null;
}

// Every assignment of `name` in an env file, replaced by one set to `value`, or
// removed when `value` is null. Every other line is left as the engineer wrote it.
export function withEnvLine(text, name, value) {
  const assignment = new RegExp(`^\\s*(export\\s+)?${name}=`);
  const lines = text.split("\n").filter((line) => !assignment.test(line));
  while (lines.length > 0 && lines.at(-1) === "") lines.pop();
  if (value !== null) lines.push(`${name}=${value}`);
  return lines.length === 0 ? "" : `${lines.join("\n")}\n`;
}

export function envAssignments(text, name) {
  const assignment = new RegExp(`^\\s*(export\\s+)?${name}=`);
  return text.split("\n").filter((line) => assignment.test(line));
}

// The tunnel's own line out and the engineer's lines back, in their order, so the
// last of them still wins in dev.sh. Lines added while the tunnel ran stay.
export function restoredEnv(text, name, assignments) {
  const kept = withEnvLine(text, name, null);
  return assignments.length === 0
    ? kept
    : `${kept}${assignments.join("\n")}\n`;
}

// The last assignment, because a sourced env file ends on it, read as bash reads a
// plain value: inside one pair of quotes, or up to a comment.
export function envValue(text, name) {
  const assignment = new RegExp(`^\\s*(?:export\\s+)?${name}=(.*)$`);
  let value = null;
  for (const line of text.split("\n")) {
    const match = assignment.exec(line);
    if (match) value = match[1];
  }
  if (value === null) return null;
  const quote = value[0];
  const end = quote === '"' || quote === "'" ? value.indexOf(quote, 1) : -1;
  const after = end > 0 ? value.slice(end + 1).trimStart() : null;
  if (after === "" || after?.startsWith("#")) return value.slice(1, end);
  const comment = value.search(/\s#/);
  return (comment === -1 ? value : value.slice(0, comment)).trim();
}

// The API port is read on every request, because `make dev` may claim the
// stack's ports again while the tunnel stays up.
export function startProxy(stateFile) {
  const server = http.createServer((req, res) => {
    if (isSignupReturn(req.method, req.url ?? "")) {
      const port = appPort(stateFile);
      if (port) {
        res
          .writeHead(302, { location: signupReturnLocation(port, req.url ?? "") })
          .end();
      } else {
        res.writeHead(503, { "content-type": "text/plain" }).end(noStack);
      }
      return;
    }
    if (!passes(req.url ?? "")) {
      res.writeHead(404).end();
      return;
    }
    const port = apiPort(stateFile);
    if (!port) {
      res.writeHead(503, { "content-type": "text/plain" }).end(noStack);
      return;
    }
    const upstream = http.request(
      {
        host: "127.0.0.1",
        port,
        path: req.url,
        method: req.method,
        headers: req.headers,
      },
      (answer) => {
        res.writeHead(answer.statusCode ?? 502, answerHeaders(answer.headers));
        answer.on("error", () => res.destroy());
        answer.pipe(res);
      },
    );
    // A stack restarting mid-answer must not take the proxy down with it: the
    // tunnel would stay open, pointing .env.local at an address that answers nothing.
    upstream.on("error", () => {
      if (!res.headersSent) res.writeHead(502);
      res.end();
    });
    req.on("error", () => upstream.destroy());
    res.on("error", () => upstream.destroy());
    req.pipe(upstream);
  });
  return new Promise((done, fail) => {
    server.once("error", fail);
    server.listen(0, "127.0.0.1", () => done(server));
  });
}

function waitForAddress(tunnel, seconds) {
  return new Promise((done, fail) => {
    const timer = setTimeout(
      () => fail(new Error(`cloudflared printed no address in ${seconds}s`)),
      seconds * 1000,
    );
    createInterface({ input: tunnel.stderr }).on("line", (line) => {
      const address = tunnelAddress(line);
      if (address) {
        clearTimeout(timer);
        done(address);
      }
    });
    tunnel.once("exit", (code) => {
      clearTimeout(timer);
      fail(
        new Error(
          `cloudflared stopped with code ${code}; a 429 means Cloudflare is throttling new tunnels, so wait a minute`,
        ),
      );
    });
  });
}

// dev.sh lets a value the shell exports win over .env.local, so the restart
// must not inherit one, or the stack never reads the tunnel's address.
export function restartEnv(env) {
  const { [baseUrlSetting]: _exported, ...rest } = env;
  return rest;
}

function restartStack(root, slug, signal) {
  return new Promise((done, fail) => {
    spawn(join(root, "scripts", "dev.sh"), ["up", slug], {
      cwd: root,
      env: restartEnv(process.env),
      signal,
      stdio: "inherit",
    })
      .once("error", fail)
      .once("exit", (code) =>
        code === 0
          ? done()
          : fail(
              new Error(`make dev failed with code ${code}; its log says why`),
            ),
      );
  });
}

function running(pid) {
  if (!Number.isInteger(pid) || pid <= 0) return false;
  try {
    process.kill(pid, 0);
    return true;
  } catch (error) {
    return error.code === "EPERM";
  }
}

function claimHolder(claim) {
  try {
    return Number(readFileSync(claim, "utf8"));
  } catch (error) {
    if (error.code === "ENOENT") return null;
    throw error;
  }
}

// Two tunnels on one .env.local would each put back what the other wrote, and the
// last to close would leave a dead address. So the second is refused while the
// first runs, and a claim whose process is gone is taken over. The read and the
// write happen inside a directory only one process can make, so two tunnels
// starting at once cannot both take the claim.
export function claimEnvFile(envFile) {
  const claim = `${envFile}.tunnel`;
  const guard = `${claim}.lock`;
  try {
    mkdirSync(guard);
  } catch (error) {
    if (error.code !== "EEXIST") throw error;
    throw new Error(
      `another make dev-tunnel is starting or stopping for this worktree; if none is, remove ${guard}`,
    );
  }
  try {
    const holder = claimHolder(claim);
    if (running(holder)) {
      throw new Error(
        `make dev-tunnel is already running for this worktree (pid ${holder}); close it first`,
      );
    }
    writeFileSync(claim, String(process.pid));
  } finally {
    rmSync(guard, { recursive: true, force: true });
  }
  return () => rmSync(claim, { force: true });
}

function readEnv(envFile) {
  return existsSync(envFile) ? readFileSync(envFile, "utf8") : null;
}

// openTunnel leaves nothing behind when it fails or `signal` aborts it: the tunnel
// and the proxy stop, .env.local gets its own base URL lines back, and a file the
// tunnel made is gone again unless the engineer has written to it since.
// close() does the same after success.
export async function openTunnel({
  root,
  stateFile,
  cloudflared,
  restart,
  signal,
}) {
  const envFile = join(root, ".env.local");
  // What close() puts back is taken when the address is written, not at start:
  // the engineer may make .env.local while cloudflared is still starting.
  let written = null;
  let created = false;
  let assignments = [];
  let before = null;

  const release = claimEnvFile(envFile);
  let proxy;
  try {
    proxy = await startProxy(stateFile);
  } catch (error) {
    release();
    throw error;
  }
  const tunnel = spawn(
    cloudflared,
    [
      "tunnel",
      "--no-autoupdate",
      "--url",
      `http://127.0.0.1:${proxy.address().port}`,
    ],
    {
      stdio: ["ignore", "ignore", "pipe"],
    },
  );
  const stopped = new Promise((done) => tunnel.once("exit", done));
  let closed = false;
  const close = async () => {
    if (closed) return;
    closed = true;
    tunnel.kill();
    proxy.close();
    const now = readEnv(envFile);
    if (written !== null && now !== null) {
      const restored = restoredEnv(now, baseUrlSetting, assignments);
      if (created && now === written) rmSync(envFile, { force: true });
      else writeFileSync(envFile, restored);
    }
    release();
    await stopped;
  };
  // A stop that came while the proxy started has already fired its event.
  const aborted = new Promise((_, fail) => {
    const stop = () => fail(new Error("stopped before the tunnel was ready"));
    if (signal?.aborted) stop();
    else signal?.addEventListener("abort", stop, { once: true });
  });
  aborted.catch(() => {});
  try {
    const address = await Promise.race([waitForAddress(tunnel, 60), aborted]);
    const current = readEnv(envFile);
    const seed = current ?? readEnv(join(root, ".env.example")) ?? "";
    created = current === null;
    assignments = envAssignments(seed, baseUrlSetting);
    before = envValue(seed, baseUrlSetting);
    written = withEnvLine(seed, baseUrlSetting, address);
    writeFileSync(envFile, written);
    await Promise.race([restart(), aborted]);
    return { address, before, stopped, close };
  } catch (error) {
    await close();
    // The stack may already have started on the address this close took away.
    if (written !== null && signal?.aborted) {
      throw new Error(
        `stopped while the stack restarted. Run make dev to put it back on ${before ?? "localhost"}.`,
      );
    }
    throw error;
  }
}

function printAddress(address) {
  process.stdout.write(`
dev-tunnel: ${address} reaches this stack's webhooks and Zalo's domain file, and sends Meta's signup return to this machine's browser.
  Zalo webhook:      ${address}/v1/channel-events/zalo-oa
  WhatsApp webhook:  ${address}/v1/channel-events/whatsapp
  Connect with Meta: ${address}${signupReturnPath} (Valid OAuth Redirect URIs; start it from http://localhost in this browser)
  Zalo domain file:  ${address}/zalo_verifier<code>.html, once Zalo's file is entered in the
                     Zalo setup's domain step, or set as MARGINCE_CAPTURE_ZALO_DOMAIN_VERIFIER in .env.local
Ctrl-C closes the tunnel and puts back the ${baseUrlSetting} .env.local held before.\n`);
}

async function main(stateFile, slug, cloudflared) {
  const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
  if (!/^[a-z0-9-]*$/.test(slug)) {
    process.stderr.write(`dev-tunnel: ${slug} is not a stack name.\n`);
    process.exit(1);
  }
  // Signals are caught before .env.local is first written, so a Ctrl-C while the
  // address or the restart is awaited still puts the file back.
  const starting = new AbortController();
  let tunnel;
  let closing = false;
  const close = async (code, why) => {
    if (closing) return;
    closing = true;
    if (why) process.stderr.write(`dev-tunnel: ${why}\n`);
    await tunnel.close();
    process.stdout.write(
      `dev-tunnel: closed. Run make dev to put the stack back on ${tunnel.before ?? "localhost"}.\n`,
    );
    process.exit(code);
  };
  const onSignal = () => (tunnel ? close(0) : starting.abort());
  process.once("SIGINT", onSignal);
  process.once("SIGTERM", onSignal);
  try {
    tunnel = await openTunnel({
      root,
      stateFile,
      cloudflared,
      restart: () => restartStack(root, slug, starting.signal),
      signal: starting.signal,
    });
  } catch (error) {
    process.stderr.write(`dev-tunnel: ${error.message}\n`);
    process.exit(1);
  }
  printAddress(tunnel.address);
  void tunnel.stopped.then(() =>
    close(1, "cloudflared stopped, so the address no longer works."),
  );
}

if (
  process.argv[1] &&
  resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  await main(process.argv[2], process.argv[3] ?? "", process.argv[4]);
}
