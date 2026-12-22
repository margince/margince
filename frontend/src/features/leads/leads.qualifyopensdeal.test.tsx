/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { carryCard } from "../../testing/boardcarry";
import { UNNARROWED_LIST_QUERY } from "../../testing/listquery.fixture";
import { LeadBoard } from "./leadpresentation.board";
import { LeadScreen } from "./leads";
import { jsonResponse, lead, render, stubFetch } from "./leads.testkit";

beforeEach(() => {
  localStorage.setItem("margince.workspaceSlug", "acme");
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
  window.location.hash = "";
});

// A lead with no deal at its employer, and what the promotion was sent.
function qualifying(ui: ReactNode) {
  let sent: unknown;
  stubFetch(async (url, method, request) => {
    if (url.includes("/promote-preview")) {
      return jsonResponse({ outcome: "create", existing_deals: [] });
    }
    if (method === "POST" && url.includes("/promote")) {
      const body = JSON.parse(await request.text());
      sent = body;
      return jsonResponse({
        contact: { id: "contact-one" },
        merged: false,
        deal_id: body.deal ? "deal-new" : null,
      });
    }
    if (url.includes(`/leads/${lead.id}`)) return jsonResponse(lead);
    return jsonResponse({ data: [], rows: [] });
  });
  render(ui);
  return () => sent;
}

const board = (
  <LeadBoard
    query={UNNARROWED_LIST_QUERY}
    rows={[lead]}
    onMoved={() => undefined}
    hasMore={false}
    loadMore={() => undefined}
  />
);

async function openNewDeal(user: UserEvent) {
  await user.click(
    await screen.findByRole("radio", { name: en["lead.qualify.newDeal"] }),
  );
  await user.click(
    screen.getByRole("button", { name: en["lead.qualify.confirmWithDeal"] }),
  );
}

it("opens the new deal, named after the company alone, from the lead's page", async () => {
  const user = userEvent.setup();
  const sent = qualifying(<LeadScreen id={lead.id} />);
  await user.click(
    await screen.findByRole("button", { name: en["lead.qualify.confirm"] }),
  );
  await openNewDeal(user);
  await waitFor(() => expect(window.location.hash).toBe("#/deals/deal-new"));
  expect(sent()).toMatchObject({ deal: { name: lead.company_name } });
});

it("opens the new deal from a card dropped on Qualified", async () => {
  const user = userEvent.setup();
  qualifying(board);
  carryCard(lead.id, "promoted");
  await openNewDeal(user);
  await waitFor(() => expect(window.location.hash).toBe("#/deals/deal-new"));
});

it("stays on the board when the lead qualifies without a deal", async () => {
  const user = userEvent.setup();
  const sent = qualifying(board);
  carryCard(lead.id, "promoted");
  await screen.findByText(en["lead.previewCreate"]);
  await user.click(
    screen.getByRole("radio", { name: en["lead.qualify.withoutDeal"] }),
  );
  await user.click(
    screen.getByRole("button", { name: en["lead.qualify.confirm"] }),
  );
  await waitFor(() => expect(sent()).toBeTruthy());
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(window.location.hash).toBe("");
});

it("leaves the reader where they went when they moved on while the save ran", async () => {
  const user = userEvent.setup();
  let finish: () => void = () => undefined;
  const held = new Promise<void>((resolve) => {
    finish = resolve;
  });
  let asked = false;
  stubFetch(async (url, method) => {
    if (url.includes("/promote-preview")) {
      return jsonResponse({ outcome: "create", existing_deals: [] });
    }
    if (method === "POST" && url.includes("/promote")) {
      asked = true;
      await held;
      return jsonResponse({
        contact: { id: "contact-one" },
        merged: false,
        deal_id: "deal-new",
      });
    }
    if (url.includes(`/leads/${lead.id}`)) return jsonResponse(lead);
    return jsonResponse({ data: [], rows: [] });
  });
  render(board);
  carryCard(lead.id, "promoted");
  await openNewDeal(user);
  await waitFor(() => expect(asked).toBe(true));
  window.location.hash = "#/contacts";
  finish();
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(window.location.hash).toBe("#/contacts");
});
