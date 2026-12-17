/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { messageText } from "../../design-system/richtext-testing";
import { en } from "../../i18n/en";
import type { HomeDealRow } from "../../lib/homedeals";
import {
  emptyPage,
  jsonResponse,
  render,
  stubApi,
} from "../../testing/brief.testkit";
import {
  activity202,
  ChannelReplyHost,
  installComposeClock,
  NO_VOICE_PROFILE,
} from "../../testing/compose.testkit";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { CONNECTED_ROSTER } from "../../testing/mailroster.testkit";
import { BriefScreen } from "./brief";
// The drawer loads on first open; a module transform outlasts the fake clock's wait.
import "./home.drawer";

vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

beforeEach(() => {
  installComposeClock();
  window.location.hash = "#/?edition=daily";
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.localStorage.clear();
  window.sessionStorage.clear();
  window.location.hash = "";
});

const mailRow = (id: string, rank = 1): HomeDealRow =>
  dealRow(id, "act_now", {
    rank,
    action: { kind: "email", label: { verb: "Write", object: "Ana" } },
    source: { kind: "request", ref: { type: "activity", id: `mail-${id}` } },
    contact: {
      id: `contact-${id}`,
      name: "Ana Kessler",
      has_phone: false,
      has_email: true,
      call: { permitted: false, verdict: "unknown", consent_recorded: false },
      email: { permitted: true, verdict: "allowed", consent_recorded: true },
      missing: [],
    },
  } as Partial<HomeDealRow>);

function stubMorning() {
  return stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals([mailRow("a"), dealRow("b", "act_now", { rank: 2 })]),
      ),
    "GET /connectors": () => jsonResponse(CONNECTED_ROSTER),
    "GET /voice-profiles": () => jsonResponse(NO_VOICE_PROFILE),
    "GET /shared-mailboxes/replyable": () => jsonResponse({ data: [] }),
    "GET /activities": () => jsonResponse(emptyPage),
    "GET /deals/a": () => jsonResponse({ id: "a", name: "Deal a" }),
    "GET /deals/b": () => jsonResponse({ id: "b", name: "Deal b" }),
    "GET /deals/b/coverage": () => jsonResponse({ stakeholders: [] }),
    "POST /emails:sign-off": () => jsonResponse({}),
    "PUT /mail-drafts": (body) =>
      jsonResponse({
        ...(body as object),
        id: "draft-a",
        version: 1,
        agent_drafted: false,
        created_at: "2026-08-31T05:00:00Z",
        updated_at: "2026-08-31T05:00:00Z",
      }),
    "GET /mail-drafts": () => new Response(null, { status: 204 }),
    "GET /activities/mail-a": () =>
      jsonResponse({ ...activity202, id: "mail-a", direction: "inbound" }),
    "GET /activities/mail-a/reply-recipient": () =>
      jsonResponse({ address: "ana@kessler.test", mailbox_user_ids: [] }),
    "POST /activities/mail-a/draft-email": () =>
      jsonResponse({
        subject: "Re: Q3",
        body: "Guten Tag Frau Kessler,",
        to: ["ana@kessler.test"],
        ai_generated: true,
        ai_disclosure: "Drafted with AI assistance. Review before sending.",
        draft_ref: "vd-a",
      }),
  });
}

const draftAsks = (calls: ReturnType<typeof stubMorning>) =>
  calls.filter((call) => call.path.endsWith("/draft-email"));

/** The edition's priority opens the Worklist on its own entry, in the Focus tab. */
async function openPriority() {
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
  render(
    <ChannelReplyHost>
      <BriefScreen />
    </ChannelReplyHost>,
  );
  await user.click(
    await screen.findByRole("button", { name: en["daily.priority.followUp"] }),
  );
  expect(await screen.findByRole("heading", { name: "Deal a" })).not.toBeNull();
  return user;
}

it("opens the priority's own entry and asks for no draft on the way", async () => {
  const calls = stubMorning();
  await openPriority();
  const drawer = screen.getByRole("dialog");
  expect(
    within(drawer)
      .getByRole("button", { name: new RegExp(en["daily.drawer.focus"]) })
      .getAttribute("aria-pressed"),
  ).toBe("true");
  await vi.advanceTimersByTimeAsync(1_000);
  expect(draftAsks(calls)).toEqual([]);
  expect(
    screen.queryByRole("region", { name: en["home.draft.title"] }),
  ).toBeNull();
});

it("drafts once, and only when the reader asks for it", async () => {
  const calls = stubMorning();
  const user = await openPriority();
  await user.click(
    screen.getByRole("button", { name: en["daily.draft.start"] }),
  );
  await waitFor(() => expect(messageText("Body")).toContain("Guten Tag"));
  expect(draftAsks(calls)).toHaveLength(1);
});

it("opens an empty draft with no model request when the reader writes it", async () => {
  const calls = stubMorning();
  const user = await openPriority();
  await user.click(
    screen.getByRole("button", { name: en["daily.draft.self"] }),
  );
  expect(
    await screen.findByRole("region", { name: en["home.draft.title"] }),
  ).not.toBeNull();
  await vi.advanceTimersByTimeAsync(1_000);
  expect(draftAsks(calls)).toEqual([]);
});

it("skips to the next entry without marking the first one done", async () => {
  const calls = stubMorning();
  const user = await openPriority();
  await user.click(
    screen.getByRole("button", { name: en["daily.drawer.skip"] }),
  );
  const drawer = screen.getByRole("dialog");
  expect(
    await within(drawer).findByRole("heading", { name: "Deal b" }),
  ).not.toBeNull();
  const queue = screen.getByRole("list", { name: en["brief.queue.title"] });
  expect(within(queue).getByRole("button", { name: /Deal a/ })).not.toBeNull();
  expect(calls.filter((call) => call.method !== "GET")).toEqual([]);
});
