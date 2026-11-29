/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import type { GrantSpec } from "../../testing/mefixture";
import {
  emptyPage,
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DealDetails } from "./deals.details";

// Every partner is a company, so the partner picker asks /partners only for a
// reader who may read companies.

afterEach(cleanup);

const deal: components["schemas"]["Deal"] = {
  id: "d1",
  name: "Fleet retrofit",
  status: "open",
  writable: true,
  version: 4,
  pipeline_id: "p1",
  stage_id: "s1",
  currency: "EUR",
  amount_minor: 4800000,
  source: "manual",
  captured_by: "human:u",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

const partnerCompany = { id: "c-partner", display_name: "Nordlicht Partners" };

function mount(allow: GrantSpec) {
  const reads = { partners: 0 };
  installFetchStub({
    "GET /me": meRoute(allow, { seat: "full" }),
    "GET /partners": () => {
      reads.partners += 1;
      return jsonResponse({
        data: [
          {
            company_id: partnerCompany.id,
            partner_role: "hosting",
            cert_status: "certified",
            margin_tier: "tier2_20",
            relationship_stage: "active",
            version: 1,
            created_at: "2026-01-01T00:00:00Z",
            updated_at: "2026-01-01T00:00:00Z",
          },
        ],
        page: emptyPage.page,
      });
    },
    "GET /companies": () =>
      jsonResponse({ data: [partnerCompany], page: emptyPage.page }),
  });
  render(
    <StoryProviders>
      <DealDetails deal={deal} meId="u" stages={[]} />
    </StoryProviders>,
  );
  return reads;
}

describe("the partner picker on a deal's details", () => {
  it("offers the partners to a reader of companies, after one read", async () => {
    const reads = mount({ deal: ["read", "update"], company: ["read"] });
    const user = userEvent.setup();

    await user.click(
      await screen.findByRole("button", { name: /^Change Referring partner/ }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: en["deal.partnerCompany"],
    });
    await user.click(
      await within(dialog).findByRole("combobox", {
        name: en["deal.partnerCompany"],
      }),
    );

    expect(
      await screen.findByRole("option", { name: partnerCompany.display_name }),
    ).toBeTruthy();
    expect(reads.partners).toBe(1);
  });

  it("asks nothing about partners of a reader who may not read companies", async () => {
    const reads = mount({ deal: ["read", "update"] });

    await screen.findByRole("button", { name: /^Change Deal brief/ });
    await waitFor(() =>
      expect(
        screen.queryByRole("button", { name: /^Change Referring partner/ }),
      ).toBeNull(),
    );
    expect(reads.partners).toBe(0);
  });
});
