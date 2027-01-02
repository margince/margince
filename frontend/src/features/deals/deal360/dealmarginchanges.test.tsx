/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../../api/schema";
import { en } from "../../../i18n/en";
import { jsonResponse, render, stubApi } from "../../../testing/brief.testkit";
import { meFixture } from "../../../testing/mefixture";
import { automaticStageReceipt } from "../../../testing/worklist.receiptreview.fixtures";
import { DealMarginceChangesCard } from "./dealmarginchanges";

type Check = components["schemas"]["DealMarginceCheck"];

const DEAL = "00000000-0000-4000-8000-000000000001";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function routes(check: Check) {
  stubApi({
    "GET /me": () => jsonResponse(meFixture({ allow: { deal: ["read"] } })),
    [`GET /deals/${DEAL}/margince-changes`]: () =>
      jsonResponse({ changes: [], last_check: check }),
  });
}

it("tells the owner why Margince changed nothing and which sources it read", async () => {
  routes({
    checked_at: "2026-11-04T02:00:00Z",
    next_check_at: "2026-12-02T00:00:00Z",
    explained: true,
    outcomes: [{ kind: "amount", why: "not_sure" }],
    sources: [
      { source: "mail", state: "unavailable" },
      { source: "calls", state: "private" },
      { source: "notes", state: "read" },
    ],
  });
  render(<DealMarginceChangesCard dealId={DEAL} canWrite />);
  expect(
    await screen.findByText(
      /Margince checked this deal on .* and changed nothing/,
    ),
  ).toBeTruthy();
  const sub = screen.getByText(/Amount: not sure enough/).textContent ?? "";
  expect(sub).toContain(
    "Sources: mail not read on time, calls private, left out, notes read",
  );
  expect(sub).toContain("Next check on");
  expect(sub).not.toContain(en["changes.check.ownerOnly"]);
});

it("gives a colleague when the check ran and no reason", async () => {
  routes({
    checked_at: "2026-11-04T02:00:00Z",
    explained: false,
    outcomes: [],
    sources: [],
  });
  render(<DealMarginceChangesCard dealId={DEAL} canWrite />);
  expect(
    await screen.findByText(
      "Only the deal’s owner sees why · Next check when something new arrives",
    ),
  ).toBeTruthy();
  expect(screen.queryByText(/Sources:/)).toBeNull();
});

it("opens a change's Details with the date of the message Margince read", async () => {
  stubApi({
    "GET /me": () => jsonResponse(meFixture({ allow: { deal: ["read"] } })),
    [`GET /deals/${DEAL}/margince-changes`]: () =>
      jsonResponse({
        changes: [
          {
            id: "00000000-0000-7000-8000-000000000101",
            kind: "deal_amount",
            summary: "Changed the amount",
            occurred_at: "2026-11-04T02:00:00Z",
            reason_kind: "inference",
            source_record: {
              type: "activity",
              id: "00000000-0000-7000-8000-000000000201",
              label: "Buyer confirmation",
            },
            source_occurred_at: "2026-11-01T09:30:00Z",
            source_occurred_precision: "instant" as const,
          },
        ],
      }),
  });
  render(<DealMarginceChangesCard dealId={DEAL} canWrite />);
  expect(await screen.findByText(en["receipt.detail.summary"])).toBeTruthy();
  const term = screen.getByText(en["receipt.detail.sourceAt"], {
    selector: "dt",
  });
  expect(term.nextElementSibling?.textContent).toMatch(/1/);
  expect(
    screen.getByText(en["receipt.detail.reasonKind.inference"]),
  ).toBeTruthy();
});

// The Undo writes the deal. The object grant cannot see a colleague's deal
// shared read-only, so the page's own answer for the row decides.
function changeRoutes() {
  return stubApi({
    "GET /me": () =>
      jsonResponse(meFixture({ allow: { deal: ["read", "update"] } })),
    [`GET /deals/${DEAL}/margince-changes`]: () =>
      jsonResponse({ changes: [automaticStageReceipt] }),
  });
}

it("offers Undo on a deal the reader may change", async () => {
  changeRoutes();
  render(<DealMarginceChangesCard dealId={DEAL} canWrite />);
  expect(await screen.findByRole("button", { name: "Undo" })).toBeTruthy();
});

it("offers no Undo on a deal the reader may not change", async () => {
  changeRoutes();
  render(<DealMarginceChangesCard dealId={DEAL} canWrite={false} />);
  expect(await screen.findByText(/Moved PIM Rollout/)).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
});

type Review = components["schemas"]["DealMarginceReview"];

const MEETING = {
  id: "00000000-0000-7000-8000-000000000301",
  subject: "Rollout workshop",
  occurred_at: "2026-11-12T09:00:00Z",
  occurred_precision: "instant" as const,
  answerable: true,
};

function reviewRoutes(review: Review, activityId = MEETING.id) {
  return stubApi({
    "GET /me": () => jsonResponse(meFixture({ allow: { deal: ["read"] } })),
    [`GET /deals/${DEAL}/margince-changes`]: () =>
      jsonResponse({ changes: [], review }),
    [`PUT /activities/${activityId}/deal-relevance`]: () =>
      jsonResponse({ deal_id: DEAL, changed: false }),
  });
}

function show(review: Review) {
  reviewRoutes(review);
  render(<DealMarginceChangesCard dealId={DEAL} canWrite />);
}

it("says so when Margince has not checked the deal yet", async () => {
  show({ messages: [] });
  expect(await screen.findByText(en["changes.review.notYet"])).toBeTruthy();
});

it("keeps the last finished check beside a later one that failed", async () => {
  show({
    checked_at: "2026-11-03T02:00:00Z",
    missed: { at: "2026-11-04T02:00:00Z", result: "failed" },
    messages: [],
  });
  expect(
    await screen.findByText(
      new RegExp(en["changes.review.missed.failed"].replace("{date}", ".*")),
    ),
  ).toBeTruthy();
  expect(screen.getByText(/The last finished check was on/)).toBeTruthy();
});

it("names the date the silence limit is reached", async () => {
  show({
    checked_at: "2026-11-03T02:00:00Z",
    closing: { why: "silence_too_short", next_on: "2027-01-15T12:00:00Z" },
    messages: [],
  });
  expect(await screen.findByText(en["changes.closing.title"])).toBeTruthy();
  expect(screen.getByText(/The earliest close is on .*15/)).toBeTruthy();
});

it("tells the owner their switch is off", async () => {
  show({ closing: { why: "switched_off" }, messages: [] });
  expect(
    await screen.findByText(en["changes.closing.why.switched_off"]),
  ).toBeTruthy();
});

it("lets a reader say the meeting is not about the deal", async () => {
  const calls = reviewRoutes({
    closing: { why: "meeting_ahead", meeting: MEETING },
    messages: [],
  });
  const user = userEvent.setup();
  render(<DealMarginceChangesCard dealId={DEAL} canWrite />);
  expect(await screen.findByText(/“Rollout workshop”/)).toBeTruthy();
  await user.click(
    screen.getByRole("button", { name: en["dealDecline.action"] }),
  );
  await waitFor(() =>
    expect(calls.find((call) => call.method === "PUT")?.body).toEqual({
      deal_id: DEAL,
      deal_relevance: "unrelated",
    }),
  );
});

it("gives a reader who may not see the meeting only that one is planned", async () => {
  show({ closing: { why: "meeting_ahead" }, messages: [] });
  expect(
    await screen.findByText(en["changes.closing.why.meeting_ahead"]),
  ).toBeTruthy();
  expect(screen.queryByRole("button")).toBeNull();
});

it("asks the owner about a message it could not place", async () => {
  const calls = reviewRoutes({
    messages: [{ activity: MEETING, why: "unclear_deal", shared: false }],
  });
  const user = userEvent.setup();
  render(<DealMarginceChangesCard dealId={DEAL} canWrite />);
  expect(
    await screen.findByText(/Is “Rollout workshop” about this deal\?/),
  ).toBeTruthy();
  expect(
    screen.getByRole("button", { name: en["dealDecline.action"] }),
  ).toBeTruthy();
  await user.click(
    screen.getByRole("button", { name: en["dealRelevance.about"] }),
  );
  await waitFor(() =>
    expect(calls.find((call) => call.method === "PUT")?.body).toEqual({
      deal_id: DEAL,
      deal_relevance: "relevant",
    }),
  );
});
