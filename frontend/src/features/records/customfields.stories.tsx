// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { CustomFieldsAdmin } from "./customfields";
import { FieldBuilder } from "./customfields.builder";

// The custom-fields admin sub-components rendered with direct props so the
// fe-uat render lane exercises them without a network round-trip. FieldBuilder
// owns its own type/label state internally, so the currency / picklist /
// refusal variants drive it there with `play` before the frame is taken — a
// story that only mounted the default builder three times captured the same
// screenshot three times and proved nothing about any of the three branches.
const meta: Meta = {
  title: "Settings/Sales/Records and fields/Custom fields",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

type CustomField = components["schemas"]["CustomField"];

const field = (over: Partial<CustomField> = {}): CustomField => ({
  id: "01J2Z3K4M5N6P7Q8R9S0T1U2V3",
  object: "deal",
  label: "Renewal date",
  slug: "renewal_date",
  type: "date",
  status: "active",
  column_name: "cf_renewal_date",
  show_in_create: true,
  reportable: false,
  created_by: "u1",
  created_at: "2026-06-22T14:09:00Z",
  updated_at: "2026-06-22T14:09:00Z",
  version: 1,
  ...over,
});

const dealFields: CustomField[] = [
  field(),
  field({
    id: "01J2Z3K4M5N6P7Q8R9S0T1U2V4",
    label: "Deal stage reason",
    slug: "deal_stage_reason",
    type: "picklist",
    column_name: "cf_deal_stage_reason",
    options: ["Budget", "Timing", "Champion left"],
    created_by: "admin-user",
    version: 2,
  }),
  field({
    id: "01J2Z3K4M5N6P7Q8R9S0T1U2V5",
    label: "Ceiling",
    slug: "ceiling",
    type: "currency",
    column_name: "cf_ceiling",
    currency: "EUR",
    created_by: "u1",
    version: 1,
  }),
];

const noop = () => {};

const pickType = async (canvasElement: HTMLElement, type: string) => {
  await userEvent.click(
    within(canvasElement).getByRole("combobox", { name: "Type" }),
  );
  const page = within(canvasElement.ownerDocument.body);
  await userEvent.click(await page.findByRole("option", { name: type }));
};

export const BuilderText: Story = {
  render: () => (
    <StoryProviders>
      <FieldBuilder
        object="company"
        pending={false}
        error={null}
        onSubmit={noop}
        onCancel={noop}
      />
    </StoryProviders>
  ),
};

// The builder in dark, for the consent callout it always carries. The autonomy
// dot in the callout title is colour-only, and it marks this as a confirm-tier
// action.
export const BuilderTextDark: Story = {
  globals: { theme: "dark" },
  render: () => (
    <StoryProviders>
      <FieldBuilder
        object="company"
        pending={false}
        error={null}
        onSubmit={noop}
        onCancel={noop}
      />
    </StoryProviders>
  ),
};

// The Currency type, chosen: the ISO-4217 currency-code input appears under
// the type control and the DDL preview below picks up the numeric column.
export const BuilderCurrency: Story = {
  render: () => (
    <StoryProviders>
      <FieldBuilder
        object="deal"
        pending={false}
        error={null}
        onSubmit={noop}
        onCancel={noop}
      />
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // state: the currency code input appears only once the type is picked.
    const canvas = within(canvasElement);
    await userEvent.type(
      canvas.getByRole("textbox", { name: "Label" }),
      "Ceiling",
    );
    await pickType(canvasElement, "Currency");
    await canvas.findByRole("textbox", {
      name: englishCopy["cf.currencyCode"],
    });
  },
};

// The Picklist type, chosen, with two options typed in: the options editor is
// the only type whose shape the builder validates before Confirm goes live.
export const BuilderPicklist: Story = {
  render: () => (
    <StoryProviders>
      <FieldBuilder
        object="deal"
        pending={false}
        error={null}
        onSubmit={noop}
        onCancel={noop}
      />
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // state: options exist only once the type is picked and a second is added.
    const canvas = within(canvasElement);
    await userEvent.type(
      canvas.getByRole("textbox", { name: "Label" }),
      "Stage reason",
    );
    await pickType(canvasElement, "Picklist");
    const [first] = await canvas.findAllByLabelText(
      englishCopy["cf.optionPlaceholder"],
    );
    if (first === undefined) throw new Error("the picklist drew no option");
    await userEvent.type(first, "Budget");
    await userEvent.click(canvas.getByRole("button", { name: "Add option" }));
    const added = (
      await canvas.findAllByLabelText(englishCopy["cf.optionPlaceholder"])
    ).at(-1);
    if (added === undefined) throw new Error("Add option drew no option");
    await userEvent.type(added, "Timing");
    await canvas.findByDisplayValue("Timing");
  },
};

// A structural label refused up front: the banner explains why a link between
// objects is not a field, and Confirm stays dead while the label says it.
export const BuilderRefusal: Story = {
  render: () => (
    <StoryProviders>
      <FieldBuilder
        object="company"
        pending={false}
        error={null}
        onSubmit={noop}
        onCancel={noop}
      />
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // state: the standing refusal shows only for a label that names a relationship.
    const canvas = within(canvasElement);
    await userEvent.type(
      canvas.getByRole("textbox", { name: "Label" }),
      "Link to parent account",
    );
    await canvas.findByText(englishCopy["cf.refuse.title"]);
  },
};

// The whole card, in the row language the settings page speaks: the object
// picker answers its row from the right column, the field table is the subject
// so it takes the full width, and the builder — several inputs confirmed
// together — sits behind a verb. Nothing here was capturable before: every
// story above mounts a sub-component, so the card's own composition, and the
// hairline rhythm the SettingList draws between its rows, went unreviewed.
const CARD_ROUTES = {
  "GET /me": meRoute(
    { custom_field: ["read", "create", "update"] },
    { roles: ["admin"] },
  ),
  "GET /custom-fields": () =>
    jsonResponse({ page: { has_more: false }, data: dealFields }),
  "GET /audit-log": () => jsonResponse({ data: [] }),
  "GET /users/names": () =>
    jsonResponse({ data: [{ id: "admin-user", display_name: "Anna Weber" }] }),
};

export const CardRows: Story = {
  render: () => {
    installFetchStub(CARD_ROUTES);
    return (
      <StoryProviders>
        <CustomFieldsAdmin />
      </StoryProviders>
    );
  },
};

// The same card in dark, because the row hairline is a token
// (`--borderSubtle`) that has to stay visible against the panel ground in both
// themes — a rule that disappears turns a list of decisions back into a wall.
export const CardRowsDark: Story = {
  globals: { theme: "dark" },
  render: () => {
    installFetchStub(CARD_ROUTES);
    return (
      <StoryProviders>
        <CustomFieldsAdmin />
      </StoryProviders>
    );
  },
};

// The verb pressed: the builder is a dialog now, so what a reviewer has to see
// is the form over the card rather than an inline disclosure pushing the change
// trail down the page.
export const CardAddDialog: Story = {
  render: () => {
    installFetchStub(CARD_ROUTES);
    return (
      <StoryProviders>
        <CustomFieldsAdmin />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the add dialog opens only from the card's New field button.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: "New field",
      }),
    );
    await within(canvasElement.ownerDocument.body).findByRole("dialog");
  },
};

// Relabelling a live field: one input, so the dialog is the short-form box.
export const CardRenameDialog: Story = {
  render: () => {
    installFetchStub(CARD_ROUTES);
    return (
      <StoryProviders>
        <CustomFieldsAdmin />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the rename dialog opens only from a row's action menu.
    const body = within(canvasElement.ownerDocument.body);
    await userEvent.click(
      await body.findByRole("button", { name: "Actions for Renewal date" }),
    );
    await userEvent.click(
      await body.findByRole("button", { name: "Edit label" }),
    );
    await body.findByRole("dialog", { name: "Edit label" });
  },
};

// An object with no fields yet: the empty sentence sits in the card body.
export const CardEmpty: Story = {
  render: () => {
    installFetchStub({
      ...CARD_ROUTES,
      "GET /custom-fields": () =>
        jsonResponse({ page: { has_more: false }, data: [] }),
    });
    return (
      <StoryProviders>
        <CustomFieldsAdmin />
      </StoryProviders>
    );
  },
};

// At a phone width the field table folds each row onto two lines.
export const CardRowsPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => {
    installFetchStub(CARD_ROUTES);
    return (
      <StoryProviders>
        <CustomFieldsAdmin />
      </StoryProviders>
    );
  },
};

// A seat that may read the catalogue and change nothing. The add verb and the
// intro about adding are absent; the settings page says it is read-only.
export const CardReadOnly: Story = {
  render: () => {
    installFetchStub({
      ...CARD_ROUTES,
      "GET /me": meRoute({ custom_field: ["read"] }),
    });
    return (
      <StoryProviders>
        <CustomFieldsAdmin />
      </StoryProviders>
    );
  },
};

// The same seat on an object with no fields: the empty line states the fact
// and asks for nothing this reader cannot do.
export const CardReadOnlyEmpty: Story = {
  render: () => {
    installFetchStub({
      ...CARD_ROUTES,
      "GET /me": meRoute({ custom_field: ["read"] }),
      "GET /custom-fields": () =>
        jsonResponse({ page: { has_more: false }, data: [] }),
    });
    return (
      <StoryProviders>
        <CustomFieldsAdmin />
      </StoryProviders>
    );
  },
};

// Six objects fit a phone only as a dropdown, so the picker opens as a list.
export const CardObjectPickerPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => {
    installFetchStub(CARD_ROUTES);
    return (
      <StoryProviders>
        <CustomFieldsAdmin />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the object list opens only from its combobox.
    const body = within(canvasElement.ownerDocument.body);
    await userEvent.click(
      await body.findByRole("combobox", { name: "Object" }),
    );
    await body.findByRole("option", { name: "Contract" });
  },
};

// The gesture both multiple-choice frames make, named rather than inherited.
//
// A story that picks up its `play` through a spread of another story is indexed
// WITHOUT the `play-fn` tag — the indexer reads the object literal in front of
// it, not what the spread resolves to — and the capture gate keys its settle on
// that tag. So the dark frame used to be screenshotted 250ms after paint rather
// than 1.5s, which is before this interaction has landed. Naming the `play` on
// each frame is what earns the tag back; the `render` can still be spread,
// because nothing is keyed on it.
const chooseMultiple: Story["play"] = async ({ canvasElement }) => {
  // state: the choice list appears only once the type is picked.
  const canvas = within(canvasElement);
  await userEvent.type(
    canvas.getByRole("textbox", { name: "Label" }),
    "Capabilities",
  );
  await pickType(canvasElement, "Multiple choice");
  const [first] = await canvas.findAllByLabelText(
    englishCopy["cf.optionPlaceholder"],
  );
  if (first === undefined) throw new Error("the choice list drew no option");
  await userEvent.type(first, "Fit, scope");
};

export const BuilderMultipleChoices: Story = {
  ...BuilderPicklist,
  play: chooseMultiple,
};
export const BuilderMultipleChoicesDark: Story = {
  ...BuilderPicklist,
  play: chooseMultiple,
  globals: { theme: "dark" },
};
