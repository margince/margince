/** @vitest-environment happy-dom */
import { focusManager } from "@tanstack/react-query";
import { cleanup, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  readStored,
  removeStored,
  STORAGE_KEYS,
  writeStored,
} from "./lib/storage";
import {
  memoryStorage,
  renderApp,
  teardownApp,
  wizardRow,
} from "./testing/appharness";
import { meFixture } from "./testing/mefixture";

// Home's day and receipt are its slowest reads. On a browser that saw its
// reader finish onboarding they start with the session probe, not after the
// gates it opens. An answer that sends the reader elsewhere stops them.

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

type Seen = { path: string; signal: AbortSignal | undefined };

// A server that holds each answer named in held until the test releases it.
// The rest answer 503, so no screen draws past its error state.
function server(answers: Record<string, () => Response>, held: string[]) {
  const seen: Seen[] = [];
  const release = new Map<string, () => void>();
  const fetch = vi.fn(async (input: Request | string | URL) => {
    const request = input instanceof Request ? input : new Request(input);
    const path = new URL(request.url).pathname.replace(/^\/v1/, "");
    seen.push({ path, signal: request.signal });
    if (held.includes(path)) {
      await new Promise<void>((resolve) => {
        release.set(path, resolve);
        request.signal.addEventListener("abort", () => resolve());
      });
    }
    const answer = answers[path];
    return answer ? answer() : json({ code: "service_unavailable" }, 503);
  });
  vi.stubGlobal("fetch", fetch);
  return { seen, release: (path: string) => release.get(path)?.() };
}

const asked = (seen: Seen[], path: string) => seen.find((s) => s.path === path);

// A browser that had a session, and saw its reader finish onboarding.
function returningFinished() {
  writeStored(STORAGE_KEYS.sessionSeen, "1");
  writeStored(
    { family: STORAGE_KEYS.onboardingComplete, member: meFixture().user.id },
    "1",
  );
}

beforeEach(() => {
  vi.stubGlobal("localStorage", memoryStorage());
  vi.stubGlobal("scrollTo", vi.fn());
  window.location.hash = "#/home";
});

afterEach(async () => {
  cleanup();
  await teardownApp();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  window.location.hash = "";
});

it("asks for Home's read only once the grant is known", async () => {
  returningFinished();
  const { seen, release } = server(
    {
      "/me": () =>
        json(meFixture({ roles: ["rep"], allow: { deal: ["read"] } })),
    },
    ["/me"],
  );
  renderApp();
  await waitFor(() => expect(asked(seen, "/me")).toBeDefined());
  expect(asked(seen, "/home/deals")).toBeUndefined();
  release("/me");
  await waitFor(() => expect(asked(seen, "/home/deals")).toBeDefined());
});

it("keeps the read in flight when the probe answers again", async () => {
  returningFinished();
  const { seen } = server(
    {
      "/me": () =>
        json(meFixture({ roles: ["rep"], allow: { deal: ["read"] } })),
    },
    ["/home/deals"],
  );
  renderApp();
  await waitFor(() => expect(asked(seen, "/home/deals")).toBeDefined());
  const reads = seen.filter((s) => s.path === "/home/deals");
  expect(reads).toHaveLength(1);
  expect(reads[0]?.signal?.aborted).toBe(false);
});

it("sends no Home read for a reader the probe answers without the deal grant", async () => {
  writeStored(STORAGE_KEYS.sessionSeen, "1");
  const { seen } = server(
    { "/me": () => json(meFixture({ roles: ["rep"] })) },
    [],
  );
  renderApp();
  await waitFor(() =>
    expect(asked(seen, "/installation/settings")).toBeDefined(),
  );
  expect(asked(seen, "/home/deals")).toBeUndefined();
});

it("stops Home's read once the gate sends the reader to describe the company", async () => {
  returningFinished();
  const { seen } = server(
    {
      "/me": () =>
        json(meFixture({ roles: ["admin"], allow: { deal: ["read"] } })),
      "/company": () => new Response(null, { status: 204 }),
    },
    ["/home/deals"],
  );
  renderApp();
  await waitFor(() =>
    expect(window.location.hash).toBe("#/onboarding/company"),
  );
  await waitFor(() =>
    expect(asked(seen, "/home/deals")?.signal?.aborted).toBe(true),
  );
});

it("leaves a browser that had no session to its sign-in, asking for nothing of Home", async () => {
  const { seen } = server(
    { "/me": () => json({ title: "unauthorized" }, 401) },
    [],
  );
  renderApp();
  await waitFor(() => expect(asked(seen, "/me")).toBeDefined());
  await waitFor(() => expect(asked(seen, "/auth/capabilities")).toBeDefined());
  expect(asked(seen, "/home/deals")).toBeUndefined();
});

it("forgets the session it saw once the probe is refused", async () => {
  writeStored(STORAGE_KEYS.sessionSeen, "1");
  server({ "/me": () => json({ title: "unauthorized" }, 401) }, []);
  renderApp();
  await waitFor(() => expect(readStored(STORAGE_KEYS.sessionSeen)).toBeNull());
});

it("forgets the session when a later probe is refused", async () => {
  let probes = 0;
  server(
    {
      "/me": () =>
        ++probes === 1
          ? json(meFixture({ roles: ["rep"] }))
          : json({ title: "unauthorized" }, 401),
    },
    [],
  );
  renderApp();
  await waitFor(() => expect(readStored(STORAGE_KEYS.sessionSeen)).toBe("1"));
  // The reader comes back to the tab, and the probe is asked again.
  focusManager.setFocused(false);
  focusManager.setFocused(true);
  await waitFor(() => expect(probes).toBeGreaterThan(1));
  await waitFor(() => expect(readStored(STORAGE_KEYS.sessionSeen)).toBeNull());
});

it("asks for nothing of Home once the session mark is erased before the probe answers", async () => {
  returningFinished();
  const { seen, release } = server(
    { "/me": () => json({ title: "unauthorized" }, 401) },
    ["/me"],
  );
  renderApp();
  await waitFor(() => expect(asked(seen, "/me")).toBeDefined());
  removeStored(STORAGE_KEYS.sessionSeen);
  release("/me");
  await waitFor(() => expect(readStored(STORAGE_KEYS.sessionSeen)).toBeNull());
  expect(asked(seen, "/home/deals")).toBeUndefined();
});

it("stops Home's read in flight when the next probe refuses the session", async () => {
  returningFinished();
  let probes = 0;
  const { seen } = server(
    {
      "/me": () =>
        ++probes === 1
          ? json(meFixture({ roles: ["rep"], allow: { deal: ["read"] } }))
          : json({ title: "unauthorized" }, 401),
    },
    ["/home/deals"],
  );
  renderApp();
  await waitFor(() => expect(asked(seen, "/home/deals")).toBeDefined());
  removeStored(STORAGE_KEYS.sessionSeen);
  focusManager.setFocused(false);
  focusManager.setFocused(true);
  await waitFor(() => expect(probes).toBeGreaterThan(1));
  await waitFor(() =>
    expect(asked(seen, "/home/deals")?.signal?.aborted).toBe(true),
  );
  expect(seen.filter((s) => s.path === "/home/deals")).toHaveLength(1);
});

describe("a returning browser that never saw its reader finish onboarding", () => {
  const HOME_READS = ["/home/deals"];
  // A member with a step to take: setup holds only a seat that has one.
  const allow = {
    deal: ["read"],
    voice_profile: ["read", "create"],
    activity: ["create"],
  } as const;
  const journey = (row: ReturnType<typeof wizardRow>) => ({
    "/me": () => json(meFixture({ roles: ["rep"], allow })),
    "/company/context/capabilities": () =>
      json({ onboarding_enabled: true, read_enabled: true }),
    "/onboarding/state": () => json(row),
  });

  it("starts the daily read when a reader comes back from Weekly", async () => {
    window.location.hash = "#/home?view=weekly";
    returningFinished();
    const { seen } = server(journey(wizardRow("complete")), []);
    renderApp();
    await waitFor(() => expect(asked(seen, "/onboarding/state")).toBeDefined());
    expect(asked(seen, "/home/deals")).toBeUndefined();
    window.location.hash = "#/home";
    await waitFor(() => expect(asked(seen, "/home/deals")).toBeDefined());
  });

  it("asks nothing of Home for an unfinished member, before or after the gate answers", async () => {
    writeStored(STORAGE_KEYS.sessionSeen, "1");
    const { seen, release } = server(journey(wizardRow("voice")), [
      "/onboarding/state",
    ]);
    renderApp();
    await waitFor(() => expect(asked(seen, "/onboarding/state")).toBeDefined());
    expect(HOME_READS.filter((path) => asked(seen, path))).toEqual([]);
    release("/onboarding/state");
    await waitFor(() =>
      expect(window.location.hash).toMatch(/^#\/onboarding\//),
    );
    expect(HOME_READS.filter((path) => asked(seen, path))).toEqual([]);
  });

  it("asks Home's reads once the gate admits a finished member", async () => {
    writeStored(STORAGE_KEYS.sessionSeen, "1");
    const { seen, release } = server(journey(wizardRow("complete")), [
      "/onboarding/state",
    ]);
    renderApp();
    await waitFor(() => expect(asked(seen, "/onboarding/state")).toBeDefined());
    expect(asked(seen, "/home/deals")).toBeUndefined();
    release("/onboarding/state");
    await waitFor(() =>
      expect(HOME_READS.filter((path) => asked(seen, path))).toEqual(
        HOME_READS,
      ),
    );
  });
});
