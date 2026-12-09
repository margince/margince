// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { RecordDetails } from "../../design-system/recorddetails";
import { company } from "../../testing/company.fixtures";
import {
  installFetchStub,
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

function reachStory(record: Company, canEdit: boolean) {
  return () => {
    installFetchStub({ "GET /me": meRoute({ company: ["read", "update"] }) });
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
