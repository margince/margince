// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { FxRatesCard } from "./rates";

// READ before create: the card asks for `fx_rate` read first and skips its query
// without it, so a create-only fixture shows the withheld body.
function admin() {
  return () =>
    jsonResponse(meFixture({ allow: { fx_rate: ["read", "create"] } }));
}

const FX = {
  data: [
    {
      from_currency: "USD",
      to_currency: "EUR",
      rate: "0.9200000000",
      effective_date: "2026-07-23",
    },
    {
      from_currency: "GBP",
      to_currency: "EUR",
      rate: "1.1700000000",
      effective_date: "2026-07-01",
    },
  ],
};

const meta: Meta<typeof FxRatesCard> = {
  title: "Settings/Company/Company profile/Currency rates",
  component: FxRatesCard,
};
export default meta;
type Story = StoryObj<typeof FxRatesCard>;

// An admin sees the sheet populated, with its "Set rate" affordance.
export const Populated: Story = {
  render: () => {
    installFetchStub({
      "GET /me": admin(),
      "GET /fx-rates": () => jsonResponse(FX),
    });
    return (
      <StoryProviders>
        <FxRatesCard />
      </StoryProviders>
    );
  },
};

// The sheet at 390px. The card's verbs must wrap rather than push the page
// past the viewport, and this render shows it holds.
//
// No `layout` override: the canvas frame's 2rem gutter puts the card at ~324px.
export const PopulatedPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => {
    installFetchStub({
      "GET /me": admin(),
      "GET /fx-rates": () => jsonResponse(FX),
    });
    return (
      <StoryProviders>
        <FxRatesCard />
      </StoryProviders>
    );
  },
};

// A fresh workspace: the sheet is empty and says so.
export const Empty: Story = {
  render: () => {
    installFetchStub({
      "GET /me": admin(),
      "GET /fx-rates": () => jsonResponse({ data: [] }),
    });
    return (
      <StoryProviders>
        <FxRatesCard />
      </StoryProviders>
    );
  },
};

// A reader with the read grant and no write verb: the sheet, the row that names
// it, and one caption saying why nothing here can be changed. The panel draws no
// action band at all — a withheld write affordance inside a readable surface is
// absent, not disabled, because the surface has already said what this is.
export const ReadOnly: Story = {
  render: () => {
    installFetchStub({
      "GET /me": () =>
        jsonResponse(meFixture({ allow: { fx_rate: ["read"] } })),
      "GET /fx-rates": () => jsonResponse(FX),
    });
    return (
      <StoryProviders>
        <FxRatesCard />
      </StoryProviders>
    );
  },
};

/** Open a dialog the way the reader does: the sheet holds the open state
 *  itself, so the frame has to press the verb in the action band. */
async function openDialog(canvasElement: HTMLElement, name: string) {
  const canvas = within(canvasElement);
  await userEvent.click(await canvas.findByRole("button", { name }));
}

// Setting a currency rate: three boxes submitted together, so they live behind
// the verb rather than on the card, and each one is a `Field` — the label above
// its control, the id owned by the field, the save row right-aligned at the
// bottom.
export const SetRateDialog: Story = {
  name: "Set rate dialog",
  play: async ({ canvasElement }) => {
    // state: the sheet holds its dialog's open state; no prop opens it
    await openDialog(canvasElement, "Set rate");
    await within(canvasElement.ownerDocument.body).findByRole("dialog");
  },
  render: () => {
    installFetchStub({
      "GET /me": admin(),
      "GET /fx-rates": () => jsonResponse(FX),
    });
    return (
      <StoryProviders>
        <FxRatesCard />
      </StoryProviders>
    );
  },
};

// The server's refusal of the date, on the Effective field.
export const SetRateRefused: Story = {
  name: "Set rate dialog, refused",
  play: async ({ canvasElement }) => {
    // state: the refusal answers a typed save; no prop holds a server refusal
    await openDialog(canvasElement, "Set rate");
    const dialog = within(canvasElement.ownerDocument.body);
    await userEvent.type(
      await dialog.findByRole("textbox", { name: "From" }),
      "GBP",
    );
    await userEvent.type(
      dialog.getByRole("textbox", {
        name: englishCopy["settings.rates.rateToBase"],
      }),
      "1.17",
    );
    await userEvent.click(dialog.getByRole("button", { name: "Save" }));
    await dialog.findByText(englishCopy["settings.rates.pastDate"]);
  },
  render: () => {
    installFetchStub({
      "GET /me": admin(),
      "GET /fx-rates": () => jsonResponse(FX),
      "POST /fx-rates": () =>
        jsonResponse(
          {
            status: 422,
            code: "validation_error",
            detail: "effective_date cannot be in the past",
            details: {
              errors: [
                {
                  field: "effective_date",
                  code: "fx_rate_past",
                  message: "effective_date cannot be in the past",
                },
              ],
            },
          },
          422,
        ),
    });
    return (
      <StoryProviders>
        <FxRatesCard />
      </StoryProviders>
    );
  },
};
