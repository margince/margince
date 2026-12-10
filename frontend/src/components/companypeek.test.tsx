// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { en } from "../i18n/en";
import { company } from "../testing/company.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { CompanyPeekLink } from "./companypeek";

afterEach(cleanup);

async function openPeek(archivedAt: string | null) {
  installFetchStub({
    "GET /me": meRoute({ company: ["read"] }),
    [`GET /companies/${company.id}`]: () =>
      jsonResponse({ ...company, status: "customer", archived_at: archivedAt }),
  });
  render(
    <StoryProviders>
      <CompanyPeekLink companyId={company.id} />
    </StoryProviders>,
  );
  const user = userEvent.setup();
  await screen.findByRole("link", { name: company.display_name });
  await user.tab();
  return screen.findByRole("region", { name: company.display_name });
}

describe("the account a record belongs to", () => {
  it("says the account is archived once it is", async () => {
    const card = await openPeek("2026-09-01T08:00:00Z");
    expect(within(card).getByText(en["record.archived"])).toBeTruthy();
  });

  it("shows the account's stage while it is live", async () => {
    const card = await openPeek(null);
    expect(within(card).queryByText(en["record.archived"])).toBeNull();
    expect(
      within(card).getByText(en["company.lifecycle.customer"]),
    ).toBeTruthy();
  });
});
