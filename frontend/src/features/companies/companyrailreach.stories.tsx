// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { RecordDetails } from "../../design-system/recorddetails";
import { en } from "../../i18n/en";
import { company } from "../../testing/company.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { useCompanyEdit } from "./companyrailedit";
import { useReachSection } from "./companyrailreach";

// The account's own phone, email and website in its details. An editor gets a
// quick add for each one missing; a reader sees the section's empty line.

type Company = components["schemas"]["Company"];

function Reach({
  record,
  canEdit,
}: Readonly<{ record: Company; canEdit: boolean }>) {
  const edit = useCompanyEdit(record, canEdit);
  const reach = useReachSection(record, edit);
  return (
    <>
      <RecordDetails sections={[reach.section]} />
      {reach.element}
    </>
  );
}

const PHONE = "+49 711 400 2000";
const LONG_EMAIL =
  "sales-and-project-enquiries.southern-germany@brandt-automotive.example";

function readFrom(field: "phone" | "contact_email", value: string) {
  return {
    id: field,
    category: "company",
    field,
    value,
    value_key: field,
    source: "site_read",
    captured_by: "agent:site-reader",
    updated_at: "2026-06-01T08:00:00Z",
  };
}

function reachStory(record: Company, canEdit: boolean, facts: unknown[] = []) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ company: ["read", "update"] }),
      [`GET /companies/${record.id}/facts`]: () =>
        jsonResponse({ data: facts }),
      [`PATCH /companies/${record.id}`]: () =>
        jsonResponse({ code: "internal", title: "Server error" }, 500),
    });
    return (
      <StoryProviders>
        <div style={{ maxInlineSize: "340px" }}>
          <Reach record={record} canEdit={canEdit} />
        </div>
      </StoryProviders>
    );
  };
}

const meta = {
  title: "Records/Company 360/Reach section",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;

export const AllThree: Story = {
  render: reachStory(
    {
      ...company,
      phone: "+49 711 400 2000",
      email: "info@brandt.example",
      website_url: "https://brandt.example",
    },
    true,
  ),
};

export const NoneForAnEditor: Story = { render: reachStory(company, true) };

export const NoneForAReader: Story = { render: reachStory(company, false) };

const READ = [readFrom("phone", PHONE), readFrom("contact_email", LONG_EMAIL)];
const unfilled = { ...company, phone: undefined, email: undefined };

export const ReadFromTheirWebsite: Story = {
  render: reachStory(unfilled, true, READ),
};

export const ReadFromTheirWebsiteDark: Story = {
  ...ReadFromTheirWebsite,
  globals: { theme: "dark" },
};

export const WriteRefused: Story = {
  ...ReadFromTheirWebsite,
  play: async ({ canvasElement }) => {
    // state: the failure is said only after a value is pressed
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: en["co.reach.useValue"].replace("{value}", PHONE),
      }),
    );
    await within(canvasElement).findByRole("alert");
  },
};
