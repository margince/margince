/** @vitest-environment happy-dom */
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DealDetails } from "./deals";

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
afterEach(cleanup);
function mount(current = deal) {
  const sent: unknown[] = [];
  installFetchStub({
    "GET /me": meRoute({ deal: ["read", "update"] }, { seat: "full" }),
    "PATCH /deals/d1": (body) => {
      sent.push(body);
      return jsonResponse({ ...current, version: 5 });
    },
  });
  const view = render(
    <StoryProviders>
      <DealDetails deal={current} meId="u" stages={[]} />
    </StoryProviders>,
  );
  return { ...view, sent };
}
const CHANGE_VALUE = /^Change Total we bill over the whole contract/;
const valueDialog = () =>
  screen.findByRole("dialog", {
    name: englishCopy["deals.amount"],
  });
const briefDialog = () => screen.findByRole("dialog", { name: "Deal brief" });
it("saves a brief verbatim without rewriting other commercial fields", async () => {
  const user = userEvent.setup();
  const { sent } = mount();
  await user.click(
    await screen.findByRole("button", { name: "Change Deal brief Not set" }),
  );
  await user.type(
    within(await briefDialog()).getByRole("textbox", { name: "Deal brief" }),
    "  Three warehouses.  ",
  );
  await user.keyboard("{Control>}{Enter}{/Control}");
  await waitFor(() =>
    expect(sent).toEqual([{ description: "  Three warehouses.  " }]),
  );
});
it("clears a brief with null", async () => {
  const user = userEvent.setup();
  const { sent } = mount({ ...deal, description: "Old words" });
  await user.click(
    await screen.findByRole("button", { name: "Change Deal brief Old words" }),
  );
  await user.clear(
    within(await briefDialog()).getByRole("textbox", { name: "Deal brief" }),
  );
  await user.keyboard("{Control>}{Enter}{/Control}");
  await waitFor(() => expect(sent).toEqual([{ description: null }]));
});
it("saves fractional money and ARR together in the chosen currency", async () => {
  const user = userEvent.setup();
  const { sent } = mount();
  await user.click(await screen.findByRole("button", { name: CHANGE_VALUE }));
  const dialog = await valueDialog();
  const amount = within(dialog).getByLabelText(englishCopy["deals.amount"]);
  await user.clear(amount);
  await user.type(amount, "14.60");
  await user.type(
    within(dialog).getByLabelText(englishCopy["deal.expectedArr"]),
    "2.50",
  );
  expect(sent).toEqual([]);
  await user.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(sent).toEqual([{ amount_minor: 1460, expected_arr_minor: 250 }]),
  );
});
it("does not write an unchanged money group", async () => {
  const user = userEvent.setup();
  const { sent } = mount();
  await user.click(await screen.findByRole("button", { name: CHANGE_VALUE }));
  const dialog = await valueDialog();
  await user.click(within(dialog).getByRole("button", { name: "Save" }));
  expect(sent).toEqual([]);
  expect(screen.queryByRole("dialog")).toBeNull();
});
it("locks offer-derived ARR and currency while permitting an amount correction", async () => {
  const user = userEvent.setup();
  const { sent } = mount({
    ...deal,
    expected_arr_minor: 120000,
    arr_source_offer_id: "offer1",
  });
  await user.click(await screen.findByRole("button", { name: CHANGE_VALUE }));
  const dialog = await valueDialog();
  const input = within(dialog).getByRole("textbox", {
    name: englishCopy["deals.amount"],
  });
  const save = within(dialog).getByRole("button", { name: "Save" });
  // Enter in the field saves in a browser, since Save submits the field's own
  // form; happy-dom has no implicit submission to press it with.
  expect(save.getAttribute("type")).toBe("submit");
  expect(save.getAttribute("form")).toBe(input.closest("form")?.id ?? "none");
  await user.clear(input);
  await user.type(input, "49000");
  await user.click(save);
  await waitFor(() => expect(sent).toEqual([{ amount_minor: 4900000 }]));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(screen.getByRole("button", { name: CHANGE_VALUE })).toBeTruthy();
  expect(
    screen.queryByRole("button", { name: /^Change Expected ARR/ }),
  ).toBeNull();
  expect(screen.queryByRole("button", { name: /^Change Currency/ })).toBeNull();
});

it("names masked money as withheld while leaving unrelated fields editable", async () => {
  mount({ ...deal, amount_minor: undefined, masked_fields: ["amount_minor"] });
  expect(await screen.findByText("Not shown")).toBeTruthy();
  expect(screen.queryByRole("button", { name: CHANGE_VALUE })).toBeNull();
  expect(
    await screen.findByRole("button", { name: /^Change Deal brief/ }),
  ).toBeTruthy();
});

it("shows why a company change is refused while the deal's contracts name another company", async () => {
  const user = userEvent.setup();
  const refusal =
    "1 contract on this deal (MSA-2026) belongs to another company. Detach it, or file it against a deal of its own company, before changing the company.";
  installFetchStub({
    "GET /me": meRoute({ deal: ["read", "update"] }, { seat: "full" }),
    "GET /companies": () =>
      jsonResponse({
        data: [{ id: "c2", display_name: "Contoso", writable: true }],
        next_cursor: null,
      }),
    "PATCH /deals/d1": () =>
      jsonResponse(
        {
          code: "validation_error",
          detail: refusal,
          details: {
            errors: [
              {
                field: "company_id",
                code: "deal_contracts_cross_company",
                message: refusal,
              },
            ],
          },
        },
        422,
      ),
  });
  render(
    <StoryProviders>
      <DealDetails deal={deal} meId="u" stages={[]} />
    </StoryProviders>,
  );
  await user.click(
    await screen.findByRole("button", { name: /^Change Company/ }),
  );
  const dialog = await screen.findByRole("dialog");
  await user.type(
    within(dialog).getByRole("combobox", { name: "Company" }),
    "Con",
  );
  await user.click(
    await within(dialog).findByRole("option", { name: /Contoso/ }),
  );
  await user.click(within(dialog).getByRole("button", { name: "Save" }));
  expect(
    await within(dialog).findByText(
      englishCopy["deals.contractCompanyBlocked"],
    ),
  ).toBeTruthy();
});
