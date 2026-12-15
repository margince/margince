// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Globe, Mail, Phone } from "lucide-react";
import { expect, fn, userEvent, within } from "storybook/test";
import { en } from "../i18n/en";
import { Badge } from "./atoms";
import { RecordDetails } from "./recorddetails";

const meta: Meta<typeof RecordDetails> = {
  title: "Components/Text and data display/Record details",
  component: RecordDetails,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <div style={{ maxWidth: "21.25rem" }}>
        <Story />
      </div>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof RecordDetails>;

/** A company's details as a reader sees them: one panel per section, the
 *  lists it is on, and More details folded at the foot. */
export const Company: Story = {
  args: {
    sections: [
      {
        key: "about",
        label: "About",
        rows: [
          { key: "lifecycle", term: "Lifecycle", value: "Customer" },
          { key: "industry", term: "Industry", value: "Automotive" },
          { key: "size", term: "Size", value: "201–500" },
          { key: "legal", term: "Legal name", value: "", empty: true },
        ],
      },
      {
        key: "reach",
        tier: "reach",
        label: "Reach",
        rows: [
          {
            key: "phone",
            term: "Phone",
            icon: <Phone />,
            value: "+49 89 1234 5678",
          },
          {
            key: "web",
            term: "Website",
            icon: <Globe />,
            value: "brandt.example",
          },
        ],
      },
      {
        key: "team",
        tier: "team",
        label: en["record.details.team"],
        rows: [{ key: "owner", term: "Owner", value: "Lena Fischer" }],
      },
      {
        key: "more",
        tier: "more",
        label: en["record.details.more"],
        rows: [
          {
            key: "source",
            term: "Added by",
            value: en["trust.addedByYouImported"],
          },
          { key: "created", term: "Created", value: "1 Jun 2026" },
        ],
      },
    ],
    lists: (
      <span>
        <Badge>Key accounts</Badge> <Badge>Q3 renewals</Badge>
      </span>
    ),
  },
};

const editAbout = fn();

/** A reader who may change the record: each panel ends its head in an Edit
 *  named for the section, and a missing way to reach it is offered. */
export const Editable: Story = {
  args: {
    sections: [
      {
        key: "about",
        label: "About",
        help: "What the company is and where it sits.",
        edit: { onEdit: editAbout },
        rows: [
          { key: "lifecycle", term: "Lifecycle", value: "Customer" },
          { key: "industry", term: "Industry", value: "Automotive" },
        ],
      },
      {
        key: "reach",
        tier: "reach",
        label: "Reach",
        edit: { onEdit: fn() },
        rows: [
          {
            key: "email",
            term: "Email",
            icon: <Mail />,
            value: "anna@brandt.example",
            meta: "Work",
          },
        ],
        quickAdd: [{ key: "phone", label: "Add phone", onAdd: fn() }],
      },
      {
        key: "more",
        tier: "more",
        label: en["record.details.more"],
        edit: { onEdit: fn() },
        rows: [{ key: "created", term: "Created", value: "1 Jun 2026" }],
      },
    ],
  },
};

/** On a phone the Edit still closes its panel's head line. */
export const EditablePhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  args: Editable.args,
  play: async ({ canvasElement }) => {
    // browser: layout, the Edit ends at the end of its head's content box
    const canvas = within(canvasElement);
    const link = await canvas.findByRole("button", { name: "Edit About" });
    const head = link.parentElement;
    if (!head) throw new Error("the Edit has no head line");
    const inset = Number.parseFloat(getComputedStyle(head).paddingRight);
    await expect(Math.round(link.getBoundingClientRect().right)).toBe(
      Math.round(head.getBoundingClientRect().right - inset),
    );
  },
};

/** The Edit's touch layer is 44px tall and stops where the panel's rows
 *  start, so a thumb on a row's top edge reaches the row. */
export const EditTouchLayerPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  args: Editable.args,
  play: async ({ canvasElement }) => {
    // browser: resolved-value, the Edit's ::before touch layer is 44px tall and ends at its row
    const canvas = within(canvasElement);
    const link = await canvas.findByRole("button", { name: "Edit About" });
    const row = canvas.getByText("Customer").closest(".factlist-row");
    if (!row) throw new Error("the first row is not a fact list row");
    const layer = getComputedStyle(link, "::before");
    const layerEnd =
      link.getBoundingClientRect().bottom - Number.parseFloat(layer.bottom);
    await expect(Number.parseFloat(layer.height)).toBeGreaterThanOrEqual(44);
    await expect(layerEnd).toBeLessThanOrEqual(
      row.getBoundingClientRect().top + 0.5,
    );
  },
};

/** A section with nothing to show keeps its panel when it names an empty
 *  line: the line, then the verbs that add the first value. */
export const EmptySections: Story = {
  args: {
    sections: [
      {
        key: "reach",
        tier: "reach",
        label: "Reach",
        edit: { onEdit: fn() },
        rows: [],
        empty: "No email or phone yet.",
        quickAdd: [
          { key: "email", label: "Add email", onAdd: fn() },
          { key: "phone", label: "Add phone", onAdd: fn() },
        ],
      },
      {
        key: "team",
        tier: "team",
        label: en["record.details.team"],
        rows: [{ key: "owner", term: "Owner", value: "", empty: true }],
        empty: en["record.team.empty"],
      },
      {
        key: "registration",
        tier: "more",
        label: en["record.details.more"],
        rows: [{ key: "vat", term: "VAT ID", value: "", empty: true }],
      },
    ],
  },
  play: async ({ canvasElement }) => {
    // state: an empty section with a line keeps its panel; one without draws nothing
    const canvas = within(canvasElement);
    await canvas.findByText(en["record.team.empty"]);
    await expect(canvas.queryByText(en["record.details.more"])).toBeNull();
  },
};
export const EmptySectionsPhone: Story = {
  ...EmptySections,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

/** More details opens from its panel's head, and the facts join the panel. */
export const MoreDetailsOpen: Story = {
  args: Company.args,
  play: async ({ canvasElement }) => {
    // state: the press on the head opens the fold
    const canvas = within(canvasElement);
    await userEvent.click(await canvas.findByText(en["record.details.more"]));
    await expect(await canvas.findByText("1 Jun 2026")).toBeVisible();
  },
};

/** German terms are longer than their column: they wrap inside it rather
 *  than running into the value beside them. */
export const LongGermanTerms: Story = {
  decorators: [
    (Story) => (
      <div lang="de" style={{ maxWidth: "21.25rem" }}>
        <Story />
      </div>
    ),
  ],
  args: {
    sections: [
      {
        key: "about",
        label: "Überblick",
        rows: [
          { key: "size", term: "Unternehmensgröße", value: "201–500" },
          {
            key: "register",
            term: "Handelsregisternummer",
            value: "HRB 123456",
          },
        ],
      },
      {
        key: "team",
        tier: "team",
        label: "Personen",
        rows: [{ key: "owner", term: "Zuständig", value: "Lena Fischer" }],
      },
    ],
  },
};

/** A record with nothing to show draws no panel at all. */
export const NothingToShow: Story = {
  args: {
    sections: [
      {
        key: "about",
        label: "About",
        rows: [{ key: "size", term: "Size", value: "", empty: true }],
      },
    ],
  },
  play: async ({ canvasElement }) => {
    // state: a section with every row empty and no empty line draws nothing
    await expect(canvasElement.querySelector(".panel")).toBeNull();
  },
};
