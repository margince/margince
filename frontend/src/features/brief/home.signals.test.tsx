/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { ViewerZoneProvider } from "../../lib/viewerzone";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { dealRow, homeDeals, withLeads } from "../../testing/home.fixtures";
import { BriefScreen } from "./brief";

vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const RECOMMENDATION = "a".repeat(64);
const inMinutes = (minutes: number) =>
  new Date(Date.now() + minutes * 60_000).toISOString();

const callable = (over: Partial<HomeDealRow> = {}): HomeDealRow =>
  dealRow("d1", "act_now", {
    recommendation_id: RECOMMENDATION,
    due: { at: inMinutes(60), has_time: true, owner: "buyer" },
    action: { kind: "call", label: { verb: "call", object: "Mira Lang" } },
    contact: {
      id: "c1",
      name: "Mira Lang",
      time_zone: "Asia/Bangkok",
      has_phone: true,
      has_email: true,
      call: { permitted: true, verdict: "allowed", consent_recorded: true },
      email: { permitted: true, verdict: "allowed", consent_recorded: true },
      missing: [],
    },
    ...over,
  });

async function openDrawer(
  day: HomeDeals,
  dismiss: () => Response = () => new Response(null, { status: 204 }),
) {
  const calls = stubApi({
    "GET /home/deals": () => jsonResponse(day),
    "POST /deals/d1/move/dismiss": dismiss,
  });
  render(
    <ViewerZoneProvider zone="Europe/Berlin">
      <BriefScreen />
    </ViewerZoneProvider>,
  );
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: en["home.workThrough"] }),
  );
  return { user, calls };
}

it("stores the reason the seller picks with the advice it refuses", async () => {
  const { user, calls } = await openDrawer(homeDeals([callable()]));
  await user.click(
    await screen.findByRole("button", { name: en["home.notRight.label"] }),
  );
  await user.click(
    await screen.findByRole("button", {
      name: en["home.notRight.reason.too_early"],
    }),
  );
  await waitFor(() =>
    expect(
      calls.find((call) => call.path === "/deals/d1/move/dismiss")?.body,
    ).toEqual({ fingerprint: RECOMMENDATION, reason: "too_early" }),
  );
});

it("offers all four reasons and no free text", async () => {
  const { user } = await openDrawer(homeDeals([callable()]));
  await user.click(
    await screen.findByRole("button", { name: en["home.notRight.label"] }),
  );
  for (const reason of [
    "wrong_contact",
    "already_done",
    "too_early",
    "not_a_request",
  ] as const) {
    expect(
      (
        await screen.findAllByRole("button", {
          name: en[`home.notRight.reason.${reason}`],
        })
      ).length,
    ).toBeGreaterThan(0);
  }
  expect(screen.queryByRole("textbox")).toBeNull();
});

it("has no Not right link where the row gives no advice to refuse", async () => {
  await openDrawer(homeDeals([callable({ recommendation_id: null })]));
  await within(await screen.findByRole("dialog")).findByRole("heading", {
    name: "Deal d1",
  });
  expect(
    screen.queryByRole("button", { name: en["home.notRight.label"] }),
  ).toBeNull();
});

it("shows both clocks beside the call button when the buyer is behind the seller", async () => {
  // 10:00 UTC reads 17:00 in Bangkok and 11:00 in Berlin, the seller's zone here.
  await openDrawer(
    homeDeals([
      callable({
        due: { at: "2026-12-15T10:00:00Z", has_time: true, owner: "buyer" },
      }),
    ]),
  );
  const clocks = await screen.findAllByText(/Bangkok/);
  expect(clocks[0]?.textContent).toBe("17:00 Bangkok / 11:00 Berlin");
});

it("says so when the buyer's time zone is not known", async () => {
  await openDrawer(
    homeDeals([
      callable({
        contact: { ...callable().contact, time_zone: null } as never,
      }),
    ]),
  );
  expect(
    (await screen.findAllByText(en["home.clocks.unknown"])).length,
  ).toBeGreaterThan(0);
});

it("marks advice unchanged where the New mark would sit", async () => {
  await openDrawer(homeDeals([callable({ unchanged_since_brief: true })]));
  const drawer = await within(await screen.findByRole("dialog")).findByRole(
    "heading",
    { name: "Deal d1" },
  );
  expect(
    within(drawer.closest(".home-focus") as HTMLElement).getByText(
      en["home.row.unchanged"],
    ),
  ).toBeTruthy();
});

it("lists the deals to work next outside the counts when no deal needs the seller", async () => {
  const day = homeDeals(
    [dealRow("w1", "waiting"), dealRow("w2", "waiting")],
    [],
    {
      work_next: [
        {
          id: "w1",
          name: "Deal w1",
          company: "Company w1",
          reason: "Quiet for weeks.",
        },
      ],
    },
  );
  stubApi({ "GET /home/deals": () => jsonResponse(day) });
  render(<BriefScreen />);
  const drawer = await openWorklistFromFoot();
  expect(await drawer.findByText(en["home.workNext.title"])).toBeTruthy();
  expect(drawer.getByText("Quiet for weeks.")).toBeTruthy();
  expect(day.counts.work_through).toBe(0);
});

/** Opens the Worklist from the paper's foot, which offers it on any day. */
async function openWorklistFromFoot() {
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: en["daily.end.worklist"] }),
  );
  return within(await screen.findByRole("dialog"));
}

it("lists no work next while a deal needs the seller", async () => {
  const day = homeDeals([callable()], [], {
    work_next: [{ id: "w1", name: "Deal w1", reason: "Quiet for weeks." }],
  });
  stubApi({ "GET /home/deals": () => jsonResponse(day) });
  render(<BriefScreen />);
  await screen.findByText(`Deal d1`);
  expect(screen.queryByText(en["home.workNext.title"])).toBeNull();
});

it("names a lead's planned retry as the next commitment and does not say all clear", async () => {
  const retry = new Date();
  retry.setHours(retry.getHours() + 3);
  const day = withLeads(homeDeals([]), [], {
    count: 1,
    next_due_at: retry.toISOString(),
  });
  stubApi({ "GET /home/deals": () => jsonResponse(day) });
  render(<BriefScreen />);
  const drawer = await openWorklistFromFoot();
  expect(
    await drawer.findByRole("heading", { name: en["home.drawer.nothingNow"] }),
  ).toBeTruthy();
  expect(drawer.getByText(/^Next: Leads, /)).toBeTruthy();
  expect(screen.queryByText(en["home.drawer.allClear"])).toBeNull();
});

it("says all clear only when nothing is planned", async () => {
  stubApi({ "GET /home/deals": () => jsonResponse(homeDeals([])) });
  render(<BriefScreen />);
  expect(
    (await screen.findByRole("heading", { name: en["daily.priority.quiet"] }))
      .id,
  ).toBe("brief-today");
  const drawer = await openWorklistFromFoot();
  expect(
    await drawer.findByRole("heading", { name: en["home.drawer.allClear"] }),
  ).toBeTruthy();
});

it("reads Home again and says so when the advice changed under the reader", async () => {
  const { user, calls } = await openDrawer(homeDeals([callable()]), () =>
    jsonResponse(
      { status: 409, code: "advice_changed", detail: "changed" },
      409,
    ),
  );
  const reads = () =>
    calls.filter((call) => call.path === "/home/deals").length;
  const before = reads();
  await user.click(
    await screen.findByRole("button", { name: en["home.notRight.label"] }),
  );
  await user.click(
    await screen.findByRole("button", {
      name: en["home.notRight.reason.too_early"],
    }),
  );
  expect((await screen.findByRole("alert")).textContent).toContain(
    en["home.notRight.changed"],
  );
  await waitFor(() => expect(reads()).toBeGreaterThan(before));
});
