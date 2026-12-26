/** @vitest-environment happy-dom */
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { stable } from "./format/collate";
import { meFixture } from "./testing/mefixture";

vi.mock("react-dom/client", () => ({
  createRoot: vi.fn(() => ({ render: vi.fn() })),
}));

// Boot starts the screen's code and the icons' motion and waits for neither.
// Loaded for real, either could still be on its way as the worker closes.
const screenCodeStarted = vi.hoisted(() => vi.fn());
vi.mock("./App.screencode", async (original) => {
  const actual = await original<typeof import("./App.screencode")>();
  return {
    ...actual,
    addressedScreenCode: (
      ...route: Parameters<typeof actual.addressedScreenCode>
    ) => {
      const code = actual.addressedScreenCode(...route);
      return code && (async () => screenCodeStarted(code));
    },
  };
});
vi.mock("./design-system/icons/startmotion", () => ({
  startIconMotion: () => undefined,
}));

beforeEach(() => {
  vi.resetModules();
  vi.clearAllMocks();
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-09-22T12:00:00Z"));
  localStorage.clear();
  sessionStorage.clear();
  document.body.innerHTML = '<div id="root"></div>';
});
afterEach(async () => {
  const { queryClient } = await import("./app/queryclient.instance");
  queryClient.clear();
  vi.doUnmock("./app/analytics-prefetch");
  vi.restoreAllMocks();
  vi.useRealTimers();
  location.hash = "";
});

// main.tsx mounts once its language and the startup session settle. Awaiting
// those promises waits out the module loads behind them instead of timing them.
// The complete catalog holds up no mount. It is waited out so no case leaves it.
async function mountGates(): Promise<void> {
  const [{ startupSessionReady }, { localeReady }] = await Promise.all([
    import("./app/startup-session"),
    import("./i18n/catalogs"),
  ]);
  await Promise.all([
    startupSessionReady(),
    localeReady("en", "essential"),
    localeReady("en"),
  ]);
}

it("registers the prepared session before mounting when the preparation chunk arrives last", async () => {
  location.hash = "#/analytics/performance";
  localStorage.setItem("margince.session.seen", "1");
  const { loadEssentialLocale } = await import("./i18n/catalogs");
  await loadEssentialLocale("en");
  let releaseChunk: () => void = () => {
    throw new Error("Preparation gate was not initialized");
  };
  const chunk = new Promise<void>((resolve) => {
    releaseChunk = resolve;
  });
  vi.doMock("./app/analytics-prefetch", async () => {
    await chunk;
    return vi.importActual("./app/analytics-prefetch");
  });
  let answerSession: (response: Response) => void = (_response) => {
    throw new Error("Session gate was not initialized");
  };
  const response = new Promise<Response>((resolve) => {
    answerSession = resolve;
  });
  const requests: URL[] = [];
  vi.spyOn(globalThis, "fetch").mockImplementation((input) => {
    requests.push(
      new URL(input instanceof Request ? input.url : String(input)),
    );
    return response;
  });
  await import("./bootstrap");
  await import("./main");
  expect(createRoot).not.toHaveBeenCalled();
  expect(requests).toHaveLength(1);
  expect(requests[0]?.searchParams.get("prepare")).toBe("analytics");

  releaseChunk();
  await mountGates();
  await vi.waitFor(() => expect(createRoot).toHaveBeenCalledTimes(1));
  const { queryClient } = await import("./app/queryclient.instance");
  expect(queryClient.getQueryState(["me"])?.fetchStatus).toBe("fetching");
  expect(requests).toHaveLength(1);

  location.hash = "#/deals";
  const me = meFixture();
  answerSession(Response.json(me));
  await vi.waitFor(() => expect(queryClient.getQueryData(["me"])).toEqual(me));
});

it("asks nothing before mounting another route on a browser that never had a session", async () => {
  location.hash = "#/deals";
  const { loadLocale } = await import("./i18n/catalogs");
  await loadLocale("en");
  const fetch = vi.spyOn(globalThis, "fetch");
  await import("./bootstrap");
  await import("./main");
  await mountGates();
  await vi.waitFor(() => expect(createRoot).toHaveBeenCalledTimes(1));
  expect(fetch).not.toHaveBeenCalled();
});

it("starts the shell's reads and the screen's code together, before the language arrives", async () => {
  location.hash = "#/deals/d1";
  localStorage.setItem("margince.session.seen", "1");
  let releaseLanguage = () => {};
  const language = new Promise<void>((resolve) => {
    releaseLanguage = resolve;
  });
  vi.doMock("./i18n/essential/en_gen.json", async () => {
    await language;
    return vi.importActual("./i18n/essential/en_gen.json");
  });
  vi.doMock("./i18n/en", async () => {
    await language;
    return vi.importActual("./i18n/en");
  });
  const { SCREEN_CODE } = await import("./App.screencode");
  const paths: string[] = [];
  vi.spyOn(globalThis, "fetch").mockImplementation((input) => {
    paths.push(
      new URL(input instanceof Request ? input.url : String(input)).pathname,
    );
    return new Promise<Response>(() => {});
  });
  try {
    await import("./bootstrap");
    const { startupSessionReady } = await import("./app/startup-session");
    await startupSessionReady();
    await vi.waitFor(() => expect(paths).toHaveLength(4));
    expect([...paths].sort(stable)).toEqual([
      "/v1/company/context/capabilities",
      "/v1/installation/settings",
      "/v1/me",
      "/v1/onboarding/state",
    ]);
    expect(screenCodeStarted.mock.calls).toEqual([[SCREEN_CODE.deals]]);
    await import("./main");
    expect(createRoot).not.toHaveBeenCalled();
    releaseLanguage();
    await mountGates();
    await vi.waitFor(() => expect(createRoot).toHaveBeenCalledTimes(1));
    expect(paths).toHaveLength(4);
  } finally {
    vi.doUnmock("./i18n/essential/en_gen.json");
    vi.doUnmock("./i18n/en");
  }
});

it("starts the code and the complete catalog of a record link that arrives as a path", async () => {
  history.replaceState(
    null,
    "",
    "/r/contacts/018f3a1b-0000-7000-8000-0000000000c1",
  );
  const { SCREEN_CODE } = await import("./App.screencode");
  const { completeRequested } = await import("./i18n/catalogs");
  try {
    await import("./bootstrap");
    expect(location.hash).toBe(
      "#/contacts/018f3a1b-0000-7000-8000-0000000000c1",
    );
    expect(screenCodeStarted.mock.calls).toEqual([[SCREEN_CODE.contactPage]]);
    expect(completeRequested("en")).toBe(true);
    // Bootstrap's own import of main is the cold load of the whole app. Left to
    // a waiter's clock, a slow runner finishes it inside the next test.
    await import("./main");
    await mountGates();
    await vi.waitFor(() => expect(createRoot).toHaveBeenCalledTimes(1));
  } finally {
    history.replaceState(null, "", "/");
  }
});
