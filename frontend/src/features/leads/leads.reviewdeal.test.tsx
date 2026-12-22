/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient } from "@tanstack/react-query";
import { act, cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { leadKey } from "../../lib/leadkeys";
import { buyerReview } from "../../testing/leadreview.fixture";
import { meFixture, WRITES_RECORDS } from "../../testing/mefixture";
import { LeadScreen } from "./leads";
import { jsonResponse, lead, render, stubFetch } from "./leads.testkit";

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.localStorage.clear();
  window.location.hash = "";
});

describe("Review a buyer for a deal", () => {
  const me = meFixture({ allow: WRITES_RECORDS });
  const buyer = { ...lead, ...buyerReview };
  it("opens the existing preview with the evidence and never promotes on arrival", async () => {
    const writes: string[] = [];
    stubFetch(async (url, method) => {
      if (method !== "GET" && url.endsWith("/promote")) writes.push(url);
      return jsonResponse(url.endsWith("/me") ? me : buyer);
    });
    window.location.hash = "#/leads/l-1?action=review-deal";
    render(<LeadScreen id="l-1" />);
    const dialog = await screen.findByRole("dialog", { name: /^Qualify / });
    expect(
      await within(dialog).findByText(buyer.assessment_reason),
    ).toBeVisible();
    expect(
      within(dialog).getByText(englishCopy["lead.intent.dealOptions"]),
    ).toBeVisible();
    expect(writes).toEqual([]);
  });
  it("rechecks a freshly cached buyer before opening the dialog", async () => {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false, staleTime: 60_000 } },
    });
    client.setQueryData(leadKey("l-1"), buyer);
    stubFetch(async (url) =>
      jsonResponse(
        url.endsWith("/me")
          ? me
          : {
              ...buyer,
              assessment_reason: "Scope changed.",
              suggest_deal: false,
            },
      ),
    );
    window.location.hash = "#/leads/l-1?action=review-deal";
    render(<LeadScreen id="l-1" />, client);
    expect(await screen.findByText("Scope changed.")).toBeVisible();
    expect(screen.queryByRole("dialog", { name: /^Qualify / })).toBeNull();
  });
  it("keeps a qualification draft through a failed refresh and withdrawn advice", async () => {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    let state = "review";
    stubFetch(async (url) => {
      if (url.endsWith("/me")) return jsonResponse(me);
      if (url.endsWith("/leads/l-1") && state === "failed")
        return new Response(null, { status: 503 });
      return jsonResponse({ ...buyer, suggest_deal: state === "review" });
    });
    window.location.hash = "#/leads/l-1?action=review-deal";
    render(<LeadScreen id="l-1" />, client);
    const dialog = await screen.findByRole("dialog", { name: /^Qualify / });
    const note = await within(dialog).findByRole("textbox", {
      name: englishCopy["lead.evidenceNote"],
    });
    await userEvent.setup().type(note, "Scope confirmed");
    for (state of ["failed", "withdrawn"]) {
      await act(() => client.refetchQueries({ queryKey: leadKey("l-1") }));
      expect(note).toBeVisible();
      expect(note).toHaveValue("Scope confirmed");
    }
    expect(
      await within(dialog).findByText(englishCopy["lead.intent.withdrawn"]),
    ).toBeVisible();
  });
  it.each([
    { lead_intent: "vendor" },
    { suggest_deal: false },
    { email: null },
    { owner_id: "another" },
    { writable: false },
    { qualified_deal_id: "d-1" },
  ])(
    "refuses a stale recommendation on the current record %o",
    async (patch) => {
      stubFetch(async (url) =>
        jsonResponse(url.endsWith("/me") ? me : { ...buyer, ...patch }),
      );
      window.location.hash = "#/leads/l-1?action=review-deal";
      render(<LeadScreen id="l-1" />);
      await screen.findByText(buyer.assessment_reason);
      expect(screen.queryByRole("dialog", { name: /^Qualify / })).toBeNull();
      expect(
        screen.queryByRole("button", {
          name: englishCopy["lead.intent.reviewDeal"],
        }),
      ).toBeNull();
    },
  );
});

it.each(["automatic_reply", "delivery_failed"] as const)(
  "keeps an old Engaged stage and saved score from turning %s into a human reply",
  async (assessment_status) => {
    const me = meFixture({ allow: WRITES_RECORDS });
    const record = {
      ...lead,
      ...buyerReview,
      status: "engaged",
      assessment_status,
      assessment_reason: undefined,
      score_reason: "reply",
    };
    stubFetch(async (url) => {
      if (url.endsWith("/me")) return jsonResponse(me);
      if (url.endsWith("/score"))
        return jsonResponse({
          explained: true,
          current: {
            score_computed: 45,
            factors: [{ factor: "reply", points: 45 }],
          },
        });
      return jsonResponse(record);
    });
    window.location.hash = "#/leads/l-1?action=review-deal";
    render(<LeadScreen id="l-1" />);
    expect(
      await screen.findByText(englishCopy["lead.scoreReplyUnconfirmed"]),
    ).toBeVisible();
    expect(screen.queryByText(englishCopy["lead.factor.reply"])).toBeNull();
    expect(screen.queryByRole("dialog", { name: /^Qualify / })).toBeNull();
    expect(screen.queryByText(englishCopy["lead.next.ready"])).toBeNull();
  },
);
