/** @vitest-environment happy-dom */
import {
  QueryClient,
  QueryClientProvider,
  useQuery,
} from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../design-system/toast";
import { type Locale, LocaleProvider } from "../i18n";
import { loadLocale } from "../i18n/catalogs";
import { en as englishCopy } from "../i18n/en";
import { worklistKey } from "../lib/workkeys";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
} from "../testing/story-utils";
import { NotificationBell } from "./notificationbell";
import { notice, refusal, settlingRoutes } from "./notifications.storykit";

const TWO_WAITING = [
  notice("n1", "A lead is past its deadline"),
  notice("n2", "An automation could not run"),
];

beforeEach(() => vi.stubGlobal("fetch", globalThis.fetch));
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// The Worklist's own read, which shows the same notices on another screen.
function WorklistProbe() {
  const lane = useQuery({
    queryKey: [...worklistKey, "probe"],
    queryFn: () => fetch("/v1/worklist").then((answer) => answer.json()),
  });
  return <output data-testid="worklist">{lane.status}</output>;
}

function renderBell(routes: RouteMap, locale: Locale = "en") {
  const sent: string[] = [];
  const all: RouteMap = {
    "GET /me": meRoute({}),
    "GET /worklist": () => jsonResponse({}),
    ...routes,
  };
  installFetchStub(
    Object.fromEntries(
      Object.entries(all).map(([key, answer]) => [
        key,
        (body: unknown, url: URL) => {
          sent.push(key);
          return answer(body, url);
        },
      ]),
    ),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial={locale}>
        <ToastProvider>
          <NotificationBell />
          <WorklistProbe />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  const times = (key: string) => sent.filter((one) => one === key).length;
  return { times };
}

const button = (key: keyof typeof englishCopy) =>
  screen.findByRole("button", { name: englishCopy[key] });
const waitingBell = (count: number) =>
  screen.findByRole("button", { name: new RegExp(`${count} waiting`) });
const nothingWaits = () =>
  waitFor(() =>
    expect(screen.queryByRole("button", { name: /waiting/ })).toBeNull(),
  );
const heading = () =>
  screen.findByRole("heading", {
    level: 2,
    name: englishCopy["notifications.centre"],
  });

async function markAllRead(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await button("notifications.markAllRead"));
}

describe("undoing Mark all read", () => {
  it("says how many were marked, and Undo makes them unread again", async () => {
    const { times } = renderBell(settlingRoutes(TWO_WAITING));
    const user = userEvent.setup();
    await user.click(await waitingBell(2));
    await markAllRead(user);

    expect(await screen.findByText("2 marked read")).toBeTruthy();
    await nothingWaits();
    const worklistReads = times("GET /worklist");

    await user.click(await button("common.undo"));

    await waitingBell(2);
    expect(await button("notifications.markAllRead")).toBeTruthy();
    expect(times("POST /notices/read-all/press-1/undo")).toBe(1);
    await waitFor(() => expect(times("GET /worklist")).toBe(worklistReads + 1));
    expect(screen.queryByText("2 marked read")).toBeNull();
  });

  it("undoes the press its own toast reports", async () => {
    const { times } = renderBell(settlingRoutes(TWO_WAITING));
    const user = userEvent.setup();
    await user.click(await waitingBell(2));
    await markAllRead(user);
    await user.click(await button("common.undo"));
    await waitingBell(2);

    await markAllRead(user);
    await user.click(await button("common.undo"));

    await waitingBell(2);
    expect(times("POST /notices/read-all/press-1/undo")).toBe(1);
    expect(times("POST /notices/read-all/press-2/undo")).toBe(1);
  });

  it("offers the second press's Undo while the first toast is still up", async () => {
    const { times } = renderBell(
      settlingRoutes(TWO_WAITING, [notice("n3", "Arrived since")]),
    );
    const user = userEvent.setup();
    await user.click(await waitingBell(2));
    await markAllRead(user);
    expect(await screen.findByText("2 marked read")).toBeTruthy();
    await waitingBell(1);

    await markAllRead(user);
    expect(await screen.findByText("1 marked read")).toBeTruthy();
    expect(screen.queryByText("2 marked read")).toBeNull();
    await user.click(await button("common.undo"));

    await waitingBell(1);
    expect(times("POST /notices/read-all/press-2/undo")).toBe(1);
    expect(times("POST /notices/read-all/press-1/undo")).toBe(0);
  });

  it("counts and restores a notice of a muted class as the server does", async () => {
    renderBell(
      settlingRoutes([
        ...TWO_WAITING,
        notice("n3", "Muted", { counted: false }),
      ]),
    );
    const user = userEvent.setup();
    await user.click(await waitingBell(2));
    await markAllRead(user);
    expect(await screen.findByText("2 marked read")).toBeTruthy();

    await user.click(await button("common.undo"));

    await waitingBell(2);
  });

  it("still undoes after the reader closed the centre", async () => {
    renderBell(settlingRoutes(TWO_WAITING));
    const user = userEvent.setup();
    await user.click(await waitingBell(2));
    await markAllRead(user);
    await nothingWaits();
    await user.keyboard("{Escape}");
    await waitFor(() =>
      expect(screen.queryByRole("heading", { level: 2 })).toBeNull(),
    );

    await user.click(await button("common.undo"));

    await waitingBell(2);
  });

  it.each([
    ["nothing was unread", () => new Response(null, { status: 204 })],
    [
      "the badge counted none of them",
      () => jsonResponse({ id: "press-1", marked_read_count: 0 }),
    ],
  ])("shows no toast when %s", async (_, answer) => {
    const { times } = renderBell({
      ...settlingRoutes(TWO_WAITING),
      "POST /notices/read-all": answer,
    });
    const user = userEvent.setup();
    await user.click(await waitingBell(2));
    const reads = times("GET /notices");
    await markAllRead(user);

    await waitFor(() => expect(times("GET /notices")).toBe(reads + 1));
    expect(
      screen.queryByRole("button", { name: englishCopy["common.undo"] }),
    ).toBeNull();
  });

  it("reads the lists again when the undo fails, and Retry sends it again", async () => {
    const routes = settlingRoutes(TWO_WAITING);
    const undoPath = "POST /notices/read-all/press-1/undo";
    const undone = routes[undoPath] ?? refusal;
    let failures = 1;
    const { times } = renderBell({
      ...routes,
      [undoPath]: (body, url) => {
        failures -= 1;
        return failures === 0 ? refusal() : undone(body, url);
      },
    });
    const user = userEvent.setup();
    await user.click(await waitingBell(2));
    await markAllRead(user);
    await nothingWaits();
    const reads = times("GET /notices");
    await user.click(await button("common.undo"));

    expect(
      await screen.findByText(englishCopy["notifications.undoMarkAllFailed"]),
    ).toBeTruthy();
    await waitFor(() => expect(times("GET /notices")).toBe(reads + 1));
    await user.click(await button("common.retry"));

    await waitingBell(2);
    expect(times(undoPath)).toBe(2);
    expect(
      screen.queryByText(englishCopy["notifications.undoMarkAllFailed"]),
    ).toBeNull();
  });

  it("offers no Retry when the server will never take the undo", async () => {
    renderBell({
      ...settlingRoutes(TWO_WAITING),
      "POST /notices/read-all/press-1/undo": () =>
        jsonResponse(
          { title: "Not Found", status: 404, code: "not_found" },
          404,
        ),
    });
    const user = userEvent.setup();
    await user.click(await waitingBell(2));
    await markAllRead(user);
    await user.click(await button("common.undo"));

    expect(
      await screen.findByText(englishCopy["notifications.undoMarkAllFailed"]),
    ).toBeTruthy();
    expect(
      screen.queryByRole("button", { name: englishCopy["common.retry"] }),
    ).toBeNull();
  });

  it("writes the count the way the reader's language does", async () => {
    await loadLocale("de");
    renderBell(
      {
        ...settlingRoutes(TWO_WAITING),
        "POST /notices/read-all": () =>
          jsonResponse({ id: "press-1", marked_read_count: 1234 }),
      },
      "de",
    );
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: /, 2 offen/ }));
    await user.click(
      await screen.findByRole("button", { name: "Alle gelesen" }),
    );

    expect(await screen.findByText("1.234 als gelesen markiert")).toBeTruthy();
  });
});

describe("the line under the unread notices", () => {
  const upToDate = () =>
    screen.queryByText(englishCopy["notifications.upToDate"]);
  const older = () => screen.queryByRole("button", { name: "Show 1 older" });

  it("says the reader is up to date only while nothing is unread", async () => {
    renderBell(
      settlingRoutes([
        ...TWO_WAITING,
        notice("n3", "Read before", { read_at: "2026-09-14T10:00:00Z" }),
      ]),
    );
    const user = userEvent.setup();
    await user.click(await waitingBell(2));
    await screen.findByText("A lead is past its deadline");
    expect(upToDate()).toBeNull();
    expect(older()).toBeTruthy();

    await markAllRead(user);
    await nothingWaits();
    expect(upToDate()).toBeTruthy();
    expect(older()).toBeTruthy();

    await user.click(await button("common.undo"));
    await waitingBell(2);
    expect(upToDate()).toBeNull();
    expect(older()).toBeTruthy();
  });

  it("draws no empty line when every notice is unread", async () => {
    renderBell(settlingRoutes(TWO_WAITING));
    const user = userEvent.setup();
    await user.click(await waitingBell(2));
    await screen.findByText("A lead is past its deadline");

    expect(document.querySelector(".notifbell-end")).toBeNull();
  });
});

describe("focus once Mark all read is gone", () => {
  it("goes to the centre's heading", async () => {
    renderBell(settlingRoutes(TWO_WAITING));
    const user = userEvent.setup();
    await user.click(await waitingBell(2));
    await markAllRead(user);
    await nothingWaits();

    expect(document.activeElement).toBe(await heading());
  });

  it("stays where the reader moved it before the answer came", async () => {
    const answers: (() => void)[] = [];
    const routes = settlingRoutes(TWO_WAITING);
    const settle = routes["POST /notices/read-all"] ?? refusal;
    renderBell({
      ...routes,
      "POST /notices/read-all": (body, url) =>
        new Promise<Response>((resolve) => {
          answers.push(async () => resolve(await settle(body, url)));
        }),
    });
    const user = userEvent.setup();
    await user.click(await waitingBell(2));
    await markAllRead(user);
    const all = await button("notifications.filter.all");
    await user.click(all);
    for (const answer of answers) answer();
    await nothingWaits();

    expect(document.activeElement).toBe(all);
  });
});
