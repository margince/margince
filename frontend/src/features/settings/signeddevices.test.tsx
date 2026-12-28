/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { SignedInDevicesPanel } from "./signeddevices";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const CHROME_MAC =
  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36";
const SAFARI_IPHONE =
  "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1";

const THIS_ID = "00000000-0000-4000-8000-000000000001";
const PHONE_ID = "00000000-0000-4000-8000-000000000002";
const LAPTOP_ID = "00000000-0000-4000-8000-000000000003";
const DESKTOP_ID = "00000000-0000-4000-8000-000000000004";
const OLD_LAPTOP_ID = "00000000-0000-4000-8000-000000000005";

function session(
  id: string,
  userAgent: string | null,
  {
    current = false,
    signedInDay = 1,
    lastActive = "2026-11-02T09:30:00Z",
  } = {},
) {
  return {
    id,
    user_agent: userAgent,
    signed_in_at: `2026-11-0${signedInDay}T08:00:00Z`,
    last_active_at: lastActive,
    current,
  };
}

const THIS = session(THIS_ID, CHROME_MAC, { current: true });
const PHONE = session(PHONE_ID, SAFARI_IPHONE);
const LAPTOP = session(LAPTOP_ID, CHROME_MAC, { signedInDay: 2 });
const DESKTOP = session(DESKTOP_ID, CHROME_MAC, { signedInDay: 3 });
const OLD_LAPTOP = session(OLD_LAPTOP_ID, CHROME_MAC, { signedInDay: 4 });

const refusal = () =>
  new Response(
    JSON.stringify({
      status: 503,
      code: "service_unavailable",
      detail: "The session could not be ended.",
    }),
    { status: 503, headers: { "content-type": "application/problem+json" } },
  );

/** Serves the sessions, drops each one ended and answers the ids asked for. */
function serve(
  sessions: ReturnType<typeof session>[],
  refused: readonly string[] = [],
) {
  const ended: string[] = [];
  let live = sessions;
  installFetchStub({
    "GET /me": () => jsonResponse(meFixture({})),
    "GET /me/sessions": () => jsonResponse({ sessions: live }),
    ...Object.fromEntries(
      sessions.map(({ id }) => [
        `DELETE /me/sessions/${id}`,
        () => {
          ended.push(id);
          if (refused.includes(id)) return refusal();
          live = live.filter((entry) => entry.id !== id);
          return new Response(null, { status: 204 });
        },
      ]),
    ),
  });
  return ended;
}

function draw() {
  render(
    <StoryProviders>
      <SignedInDevicesPanel />
    </StoryProviders>,
  );
}

const SIGN_OUT_PHONE = /^Sign out Safari on iOS, signed in /;
const SIGN_OUT_LAPTOP = /^Sign out Chrome on macOS, signed in /;
const signOutOthers = () =>
  screen.findByRole("button", {
    name: englishCopy["account.devicesSignOutOthers"],
  });
const macToggle = () =>
  screen.findByRole("button", { name: "Sign-ins: Chrome on macOS" });

/** The table of devices; each open group holds a table of its own. */
const devices = () =>
  screen.getByRole("table", { name: englishCopy["account.devicesCard"] });

/** The cell naming each device, in order; a detail's own rows are left out. */
function deviceCells(): Element[] {
  return [...devices().querySelectorAll('[data-fold="title"]')].filter(
    (cell) => cell.closest("table") === devices(),
  );
}

const names = () => deviceCells().map((cell) => cell.textContent);

/** The row a device stands in, by its place among the rows. */
function rowAt(index: number): HTMLElement {
  const row = deviceCells()[index]?.closest("tr");
  if (!row) throw new Error(`the table drew no device row ${index}`);
  return row;
}

/** Ids in one order: the deletes of one press run side by side. */
const sorted = (ids: readonly string[]) =>
  [...ids].sort((a, b) => (a < b ? -1 : a > b ? 1 : 0));

it("puts this session first, marked and with no button, whatever the order sent", async () => {
  serve([PHONE, LAPTOP, THIS]);
  draw();
  await screen.findByText("This device");
  expect(names()).toEqual([
    "Chrome on macOS",
    "Safari on iOS",
    "Chrome on macOS",
  ]);
  expect(within(rowAt(0)).getByText("This device")).toBeInTheDocument();
  expect(within(rowAt(0)).queryByRole("button")).toBeNull();
});

it("says unknown device when the session sent no user agent", async () => {
  serve([session(THIS_ID, null, { current: true })]);
  draw();
  expect(
    await screen.findByText(englishCopy["account.devicesUnknown"]),
  ).toBeInTheDocument();
});

it("folds other sessions of one browser and system, this one left out of the count", async () => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-11-05T12:00:00Z"));
  serve([
    THIS,
    { ...LAPTOP, last_active_at: "2026-11-05T09:00:00Z" },
    PHONE,
    { ...DESKTOP, last_active_at: "2026-11-03T10:00:00Z" },
  ]);
  draw();
  expect(await macToggle()).toHaveAttribute("aria-expanded", "false");
  expect(names()).toEqual([
    "Chrome on macOS",
    "Chrome on macOS",
    "Safari on iOS",
  ]);
  expect(within(rowAt(1)).getByText("2 sign-ins")).toBeInTheDocument();
  expect(within(rowAt(1)).getByText("3 hours ago")).toBeInTheDocument();
  expect(
    within(rowAt(2)).queryByRole("button", { name: /^Sign-ins/ }),
  ).toBeNull();
});

it("groups the sessions that sent no name", async () => {
  serve([THIS, session(PHONE_ID, null), session(LAPTOP_ID, null)]);
  draw();
  expect(
    await screen.findByRole("button", {
      name: "Sign out all 2: Unknown device",
    }),
  ).toHaveTextContent("Sign out all 2");
});

it("names every sign out button apart, by device and sign-in time", async () => {
  const user = userEvent.setup();
  serve([THIS, LAPTOP, DESKTOP, PHONE]);
  draw();
  await user.click(await macToggle());
  const buttons = screen
    .getAllByRole("button", { name: /^Sign out/ })
    .map((button) => button.getAttribute("aria-label") ?? button.textContent);
  expect(buttons).toHaveLength(5);
  expect(new Set(buttons).size).toBe(5);
  expect(
    screen.getByRole("button", {
      name: /^Sign out Chrome on macOS, signed in 02\/11\/2026/,
    }),
  ).toBeInTheDocument();
});

it("ends one other session and drops its row", async () => {
  const user = userEvent.setup();
  const ended = serve([THIS, PHONE]);
  draw();
  await user.click(await screen.findByRole("button", { name: SIGN_OUT_PHONE }));
  await vi.waitFor(() =>
    expect(screen.queryByText("Safari on iOS")).toBeNull(),
  );
  expect(ended).toEqual([PHONE_ID]);
  expect(screen.getByText("Chrome on macOS")).toBeInTheDocument();
});

it("keeps a group open while its sessions are signed out one by one", async () => {
  const user = userEvent.setup();
  const ended = serve([THIS, LAPTOP, DESKTOP, OLD_LAPTOP]);
  draw();
  await user.click(await macToggle());
  const [first] = screen.getAllByRole("button", { name: SIGN_OUT_LAPTOP });
  if (!first) throw new Error("the open group offers no sign out");
  await user.click(first);
  await screen.findByRole("button", { name: /^Sign out all 2: / });
  expect(ended).toEqual([LAPTOP_ID]);
  expect(await macToggle()).toHaveAttribute("aria-expanded", "true");
  expect(screen.getAllByRole("button", { name: SIGN_OUT_LAPTOP })).toHaveLength(
    2,
  );
});

it("signs a whole group out and nothing else", async () => {
  const user = userEvent.setup();
  const ended = serve([THIS, LAPTOP, PHONE, DESKTOP]);
  draw();
  await user.click(
    await screen.findByRole("button", {
      name: "Sign out all 2: Chrome on macOS",
    }),
  );
  await vi.waitFor(() =>
    expect(names()).toEqual(["Chrome on macOS", "Safari on iOS"]),
  );
  expect(sorted(ended)).toEqual(sorted([LAPTOP_ID, DESKTOP_ID]));
});

it("signs out all others without ending this session", async () => {
  const user = userEvent.setup();
  const ended = serve([THIS, PHONE, LAPTOP]);
  draw();
  await user.click(await signOutOthers());
  await vi.waitFor(() => expect(names()).toEqual(["Chrome on macOS"]));
  expect(sorted(ended)).toEqual(sorted([PHONE_ID, LAPTOP_ID]));
});

it("offers no sign out all others when this is the only session", async () => {
  serve([THIS]);
  draw();
  await screen.findByText("Chrome on macOS");
  expect(screen.queryByRole("button", { name: /Sign out/ })).toBeNull();
});

it("refuses every sign out while one runs", async () => {
  const user = userEvent.setup();
  let answer = () => {};
  const held = new Promise<void>((resolve) => {
    answer = resolve;
  });
  const tried: string[] = [];
  installFetchStub({
    "GET /me": () => jsonResponse(meFixture({})),
    "GET /me/sessions": () =>
      jsonResponse({ sessions: [THIS, PHONE, LAPTOP, DESKTOP] }),
    [`DELETE /me/sessions/${PHONE_ID}`]: async () => {
      tried.push(PHONE_ID);
      await held;
      return new Response(null, { status: 204 });
    },
  });
  draw();
  const phone = await screen.findByRole("button", { name: SIGN_OUT_PHONE });
  await user.click(phone);
  for (const button of screen.getAllByRole("button", { name: /^Sign out/ })) {
    expect(button).toHaveAttribute("aria-disabled", "true");
  }
  expect(phone).toHaveAttribute("aria-busy", "true");
  await user.click(await signOutOthers());
  expect(tried).toEqual([PHONE_ID]);
  answer();
  await vi.waitFor(() => expect(phone).not.toHaveAttribute("aria-disabled"));
});

it("hands focus to the panel title when a signed-out row leaves", async () => {
  const user = userEvent.setup();
  serve([THIS, LAPTOP, DESKTOP, PHONE]);
  draw();
  (await screen.findByRole("button", { name: SIGN_OUT_PHONE })).focus();
  await user.keyboard("{Enter}");
  const title = screen.getByRole("heading", {
    name: englishCopy["account.devicesCard"],
  });
  await vi.waitFor(() => expect(title).toHaveFocus());

  await user.click(await macToggle());
  const [first] = screen.getAllByRole("button", { name: SIGN_OUT_LAPTOP });
  first?.focus();
  await user.keyboard("{Enter}");
  await vi.waitFor(() => expect(title).toHaveFocus());
});

it("hands focus to the panel title when sign out all others leaves", async () => {
  const user = userEvent.setup();
  serve([THIS, LAPTOP, DESKTOP, PHONE]);
  draw();
  (await signOutOthers()).focus();
  await user.keyboard("{Enter}");
  await vi.waitFor(() => expect(names()).toEqual(["Chrome on macOS"]));
  expect(
    screen.getByRole("heading", { name: englishCopy["account.devicesCard"] }),
  ).toHaveFocus();
});

it("offers no sign out all others while the list cannot be read", async () => {
  const user = userEvent.setup();
  let reads = 0;
  installFetchStub({
    "GET /me": () => jsonResponse(meFixture({})),
    "GET /me/sessions": () => {
      reads += 1;
      return reads === 1
        ? jsonResponse({ sessions: [THIS, PHONE, LAPTOP] })
        : refusal();
    },
    [`DELETE /me/sessions/${PHONE_ID}`]: () =>
      new Response(null, { status: 204 }),
  });
  draw();
  await user.click(await screen.findByRole("button", { name: SIGN_OUT_PHONE }));
  await screen.findByRole("button", { name: "Retry" });
  expect(screen.queryByRole("table")).toBeNull();
  expect(screen.queryByRole("button", { name: /^Sign out/ })).toBeNull();
});

it("says so when a session could not be ended", async () => {
  const user = userEvent.setup();
  serve([THIS, PHONE], [PHONE_ID]);
  draw();
  await user.click(await screen.findByRole("button", { name: SIGN_OUT_PHONE }));
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "The session could not be ended.",
  );
  expect(screen.getByText("Safari on iOS")).toBeInTheDocument();
});

it("tries every session of a group and says how many were not ended", async () => {
  const user = userEvent.setup();
  const tried = serve([THIS, LAPTOP, DESKTOP, OLD_LAPTOP], [LAPTOP_ID]);
  draw();
  await user.click(
    await screen.findByRole("button", { name: /^Sign out all 3: / }),
  );
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "1 sign-in was not ended. Retry.",
  );
  expect(sorted(tried)).toEqual(sorted([LAPTOP_ID, DESKTOP_ID, OLD_LAPTOP_ID]));
  expect(names()).toEqual(["Chrome on macOS", "Chrome on macOS"]);
});

it("tries every other session and says how many were not ended", async () => {
  const user = userEvent.setup();
  const tried = serve([THIS, PHONE, LAPTOP, DESKTOP], [PHONE_ID, LAPTOP_ID]);
  draw();
  await user.click(await signOutOthers());
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "2 sign-ins were not ended. Retry.",
  );
  expect(sorted(tried)).toEqual(sorted([PHONE_ID, LAPTOP_ID, DESKTOP_ID]));
  expect(names()).toEqual([
    "Chrome on macOS",
    "Safari on iOS",
    "Chrome on macOS",
  ]);
});
