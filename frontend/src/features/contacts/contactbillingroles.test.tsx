/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render as rtlRender, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, it } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { ContactBillingRoles } from "./contactbillingroles";

afterEach(cleanup);

const render = (ui: ReactNode) =>
  rtlRender(<LocaleProvider initial="en">{ui}</LocaleProvider>);

it("shows nothing on a contact who handles nobody's invoices", () => {
  // Unlike the company panel, an empty list renders nothing: most contacts
  // handle no invoices, and an empty panel on every contact page in the
  // product would be noise stating the obvious.
  render(<ContactBillingRoles companies={[]} />);
  expect(screen.queryByText(englishCopy["billing.contactTitle"])).toBeNull();
});

it("names the companies a contact bills for", () => {
  render(
    <ContactBillingRoles
      companies={[
        {
          relationship_id: "r-9",
          company_id: "o-1",
          company_name: "Acme",
          role: "approver",
        },
      ]}
    />,
  );
  expect(screen.getByText(englishCopy["billing.contactTitle"])).toBeTruthy();
  expect(screen.getByText("Acme")).toBeTruthy();
  expect(screen.getByText("Approver")).toBeTruthy();
});
