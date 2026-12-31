/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { companyNamesAnswer } from "../../testing/companynames.testkit";
import { CompanyProfileDetails } from "./companyprofiledetails";
import {
  company,
  emptyPage,
  jsonResponse,
  render,
  stub,
} from "./companyrail.testkit";

// The fields the details column does not draw live here, all visible and all
// editable. Nothing on the record is reachable only by being folded.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const EDITABLE = { canEdit: true } as const;
const NO_FIELDS = { fields: [], fieldsLoaded: true } as const;

const writableSeat = () =>
  jsonResponse({
    user: { id: "u-1", display_name: "Mira Voss" },
    authorization: {
      objects: { company: { read: true, update: true } },
      seat_type: "full",
    },
  });

describe("CompanyProfileDetails", () => {
  it("reads the same rows and offers no Change when the record cannot be edited", async () => {
    stub();
    render(
      <CompanyProfileDetails
        company={{
          ...company,
          linkedin_url: "https://www.linkedin.com/company/brandt-automotive",
          archived_at: "2026-07-15T00:00:00Z",
        }}
        edit={{ canEdit: false, reason: "This company is archived." }}
        {...NO_FIELDS}
      />,
    );

    expect(
      await screen.findByRole("link", { name: /on LinkedIn$/ }),
    ).toBeVisible();
    expect(screen.queryAllByRole("button", { name: /^Change / })).toHaveLength(
      0,
    );
  });

  it("draws a named row for each registration field, set or not", async () => {
    stub();
    render(
      <CompanyProfileDetails
        company={{ ...company, linkedin_url: null, legal_name: null }}
        edit={EDITABLE}
        {...NO_FIELDS}
      />,
    );

    expect(
      screen
        .getAllByRole("heading", { level: 3 })
        .map((heading) => heading.textContent),
    ).toEqual([
      en["create.legalName"],
      en["co.profileField.registered_address"],
      en["company.relationshipTypes"],
      en["create.linkedin"],
    ]);
  });

  it.each([
    ["an editor", true],
    ["a reader who cannot edit", false],
  ])("says Not set on every empty row for %s", async (_name, canEdit) => {
    stub({ "/me": writableSeat });
    render(
      <CompanyProfileDetails
        company={{
          ...company,
          legal_name: null,
          linkedin_url: null,
          relationship_types: [],
        }}
        edit={{ canEdit }}
        {...NO_FIELDS}
      />,
    );

    for (const name of [
      en["create.legalName"],
      en["co.profileField.registered_address"],
      en["company.relationshipTypes"],
      en["create.linkedin"],
    ]) {
      const row = screen.getByRole("region", { name });
      expect(within(row).getByText(en["field.unset"])).toBeVisible();
      expect(within(row).queryAllByRole("button")).toHaveLength(
        canEdit ? 1 : 0,
      );
    }
  });

  it("says the address could not be loaded rather than that none is set", async () => {
    stub();
    render(
      <CompanyProfileDetails
        company={company}
        edit={EDITABLE}
        fields={[]}
        fieldsLoaded={false}
        fieldsFailed
      />,
    );

    const row = screen.getByRole("region", {
      name: en["co.profileField.registered_address"],
    });
    expect(within(row).getByText(en["state.unavailable"])).toBeVisible();
    expect(within(row).queryByRole("button")).toBeNull();
  });

  it("keeps the LinkedIn URL a link, and edits it from the bubble beside it", async () => {
    let patchBody: unknown;
    stub({
      "/me": writableSeat,
      "/companies/o-1": async (request) => {
        if (request.method === "PATCH") {
          patchBody = await request.json();
          return jsonResponse({ ...company, version: 2 });
        }
        return jsonResponse(company);
      },
    });
    render(
      <CompanyProfileDetails
        company={company}
        edit={EDITABLE}
        {...NO_FIELDS}
      />,
    );

    expect(
      screen.getByRole("link", {
        name: "Brandt Automotive GmbH on LinkedIn",
      }),
    ).toHaveAttribute("href", "https://linkedin.com/company/brandt");
    await userEvent.click(
      await screen.findByRole("button", { name: "Change LinkedIn URL" }),
    );
    const input = screen.getByRole("textbox", {
      name: en["create.linkedinUrl"],
    });
    await userEvent.clear(input);
    await userEvent.type(
      input,
      "https://linkedin.com/company/brandt-gmbh{Enter}",
    );
    await waitFor(() =>
      expect(patchBody).toMatchObject({
        linkedin_url: "https://linkedin.com/company/brandt-gmbh",
      }),
    );
  });

  // No register answers for a postal address, so the VAT verdict mark belongs
  // to the VAT row alone.
  it("reads back a registered address the crawl found, with no verdict on it", async () => {
    stub();
    render(
      <CompanyProfileDetails
        company={company}
        edit={EDITABLE}
        fieldsLoaded
        fields={[
          {
            id: "pf-registered_address",
            field: "registered_address",
            value: "Kaiserdamm 1, 14057 Berlin",
            source: "site_read",
            captured_by: "agent:deepread",
            updated_at: "2026-06-01T08:00:00Z",
            version: 4,
          },
        ]}
      />,
    );

    const value = await screen.findByText("Kaiserdamm 1, 14057 Berlin");
    expect(value).toBeVisible();
    expect(
      value.closest("span")?.querySelector('[class*="vatmark"]'),
    ).toBeNull();
  });
});
