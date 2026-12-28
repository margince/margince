// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import type { components } from "../../api/schema";
import { useActivityGate, writableTarget } from "../../components/activitygate";
import { en } from "../../i18n/en";
import type { GrantSpec } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { CompanyHeaderActions } from "./companyheaderactions";
// The bar class the stories wrap the verbs in is styled by the record view.
import "../../design-system/recordview.css";

// The account header's verbs on their own: write, then the pair that records
// what already happened. A verb the reader may not use is left out; an
// archived account keeps its verbs, refused.
const meta: Meta = {
  title: "Records/Company 360/Header actions",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;
type Company = components["schemas"]["Company"];
type Contact = Pick<
  components["schemas"]["Contact"],
  "id" | "full_name" | "attachable"
>;

const company: Company = {
  id: "o-1",
  display_name: "Brandt Automotive GmbH",
  source: "manual",
  captured_by: "human:u1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
  writable: true,
  version: 1,
};

const WRITES: GrantSpec = {
  company: ["read", "update"],
  activity: ["create"],
};

function Row({
  record = company,
  grants = WRITES,
  seat = "full",
  contacts = [],
}: Readonly<{
  record?: Company;
  grants?: GrantSpec;
  seat?: "full" | "read";
  contacts?: readonly Contact[];
}>) {
  installFetchStub({
    "GET /me": meRoute(grants, { seat }),
    "GET /contacts": () =>
      jsonResponse({ data: contacts, page: { has_more: false } }),
  });
  return (
    <StoryProviders>
      {/* The head's own bar class, so the verbs and any caption sit at the
          measure the record page gives them. */}
      <div style={{ maxWidth: "18.75rem" }}>
        <div className="record-split-verbs">
          <GatedActions record={record} />
        </div>
      </div>
    </StoryProviders>
  );
}

// The gate is the page's, read inside the providers the way the page reads it.
function GatedActions({ record }: Readonly<{ record: Company }>) {
  const activity = useActivityGate("company", writableTarget(record));
  return (
    <CompanyHeaderActions
      company={record}
      composerOpen={false}
      onComposerOpen={() => undefined}
      drawer={null}
      onDrawer={() => undefined}
      activity={activity}
    />
  );
}

export const Live: Story = { render: () => <Row /> };

// Until `/me` answers, a disabled stand-in holds the picker's place.
async function openMeet(canvasElement: HTMLElement) {
  const meet = () =>
    within(canvasElement).getByRole("button", {
      name: `${en["record.verb.meet"]}, ${en["scheduling.bookContact"]}`,
    });
  await waitFor(() => expect(meet()).toBeEnabled());
  await userEvent.click(meet());
}

// Meet lists the contacts this reader may book with; Jonas, a colleague's
// contact they may only view, is left out.
export const MeetOpen: Story = {
  render: () => (
    <Row
      contacts={[
        { id: "c-1", full_name: "Mara Lenz", attachable: true },
        { id: "c-2", full_name: "Jonas Keller", attachable: false },
        { id: "c-3", full_name: "Ines Brandt", attachable: true },
      ]}
    />
  ),
  play: async ({ canvasElement }) => {
    // state: the picker opens only on a press
    await openMeet(canvasElement);
    await screen.findByRole("option", { name: "Mara Lenz" });
  },
};

// Every contact of the account is a colleague's to book with.
export const MeetNobody: Story = {
  render: () => (
    <Row
      contacts={[{ id: "c-2", full_name: "Jonas Keller", attachable: false }]}
    />
  ),
  play: async ({ canvasElement }) => {
    // state: the picker opens only on a press
    await openMeet(canvasElement);
    await screen.findByText(en["scheduling.bookNobody"]);
  },
};

export const MeetNobodyPhone: Story = { ...MeetNobody, tags: ["uat-phone"] };

// A role that may change neither the account nor an activity: the role only reads.
export const LogRefused: Story = {
  render: () => <Row grants={{ company: ["read"] }} />,
};

// A read seat is offered no verb that writes, whatever its role holds.
export const SeatRefused: Story = {
  render: () => <Row seat="read" />,
};

// A custom role that may change the account but not write an activity.
export const ActionRefused: Story = {
  render: () => <Row grants={{ company: ["read", "update"] }} />,
};

// A writing role on a colleague's account: Book and Log are left out alike.
export const NotYours: Story = {
  render: () => <Row record={{ ...company, writable: false }} />,
};

export const NotYoursPhone: Story = { ...NotYours, tags: ["uat-phone"] };

// An archived account: every verb here refuses on the record's state, and the
// sentence is the component's own when the page has not stated it.
export const Archived: Story = {
  render: () => (
    <Row record={{ ...company, archived_at: "2026-07-13T00:00:00Z" }} />
  ),
};
