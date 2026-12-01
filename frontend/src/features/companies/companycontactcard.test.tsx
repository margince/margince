// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { vi as vietnamese } from "../../i18n/vi";
import { StoryProviders } from "../../testing/story-utils";
import { CompanyContactCard } from "./companycontactcard";

type Contact = components["schemas"]["Company360Contact"];

afterEach(cleanup);

const LAN: Contact = {
  contact_id: "01930000-0000-7000-8000-0000000000c2",
  attachable: true,
  full_name: "Phạm Thị Lan",
  title: "Trưởng phòng mua hàng",
  primary_email: "lan@minhphat.example",
  strength: {
    score: 72,
    bucket: "strong",
    factors: { recency: 0.8, frequency: 0.6, reciprocity: 0.7, direction: 0.5 },
  },
  deal_roles: [{ deal_id: "d-1", role: "blocker" }],
  consent: {},
};

it("names the deal seat in the reader's language", async () => {
  render(
    <StoryProviders locale="vi">
      <CompanyContactCard contact={LAN} companyName="Minh Phát" />
    </StoryProviders>,
  );

  expect(
    await screen.findByText(vietnamese["co.roleLabel.blocker"]),
  ).toBeVisible();
});
