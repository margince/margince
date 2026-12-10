// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, waitFor, within } from "storybook/test";
import type { components } from "../../api/schema";
import { browserZone } from "../../format/timezone";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { OpenActivityDrawer } from "./activitydrawer";
import { WebFormSubmission } from "./webformsubmission";

const id = "11111111-1111-4111-8111-111111111111";
const meta: Meta<typeof OpenActivityDrawer> = {
  title: "Records/Record 360/Activity source review",
  component: OpenActivityDrawer,
  args: { activityId: id, zone: browserZone(), onClose: () => {} },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof OpenActivityDrawer>;

export const HistoricalMeeting: Story = {
  render: (args) => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      [`GET /activities/${id}`]: () =>
        jsonResponse({
          id,
          kind: "meeting",
          subject: "Pricing discussion",
          body: "Pat: I will send revised pricing.",
          occurred_at: "2024-10-18T10:00:00Z",
          content_state: "available",
          links: [],
          commitment_admissions: [
            {
              locator: "pricing",
              summary: "Send revised pricing",
              source_quote: "I will send revised pricing.",
              outcome: "historical_without_current_deadline",
              current_work: false,
              rule_version: "1",
              evidence_ids: [id],
              evaluated_at: "2026-10-18T10:00:00Z",
            },
          ],
        }),
    });
    return <OpenActivityDrawer {...args} />;
  },
};

// A meeting logged with its date and no time: the When line shows the date alone.
export const DateOnlyMeeting: Story = {
  render: (args) => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      [`GET /activities/${id}`]: () =>
        jsonResponse({
          id,
          kind: "meeting",
          subject: "Site visit",
          body: "Walked the depot with the operations lead.",
          occurred_at: "2024-10-18T10:00:00Z",
          occurred_precision: "day",
          content_state: "available",
          links: [],
        }),
    });
    return <OpenActivityDrawer {...args} />;
  },
};

// An archived note an assistant helped write: both marks sit on the eyebrow's line.
export const ArchivedAiAssisted: Story = {
  render: (args) => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      [`GET /activities/${id}`]: () =>
        jsonResponse({
          id,
          kind: "note",
          subject: "Follow-up on the depot visit",
          body: "Operations wants the revised rollout plan by Friday.",
          occurred_at: "2024-10-18T10:00:00Z",
          content_state: "available",
          ai_assisted: true,
          archived_at: "2024-11-02T09:00:00Z",
          links: [],
        }),
    });
    return <OpenActivityDrawer {...args} />;
  },
};
export const ArchivedAiAssistedDark: Story = {
  ...ArchivedAiAssisted,
  globals: { theme: "dark" },
};

export const WithheldSource: Story = {
  render: (args) => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      [`GET /activities/${id}`]: () =>
        jsonResponse({
          id,
          kind: "meeting",
          content_state: "withheld",
          occurred_at: "2024-10-18T10:00:00Z",
          links: [],
        }),
    });
    return <OpenActivityDrawer {...args} />;
  },
};

export const MissingSource: Story = {
  render: (args) => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      [`GET /activities/${id}`]: () =>
        jsonResponse(
          {
            type: "urn:margince:problem:not_found",
            status: 404,
            code: "not_found",
            title: "Not found",
          },
          404,
        ),
    });
    return <OpenActivityDrawer {...args} />;
  },
};
export const MissingSourceDark: Story = {
  ...MissingSource,
  globals: { theme: "dark" },
};
export const WithheldSourceDark: Story = {
  ...WithheldSource,
  globals: { theme: "dark" },
};

// A meeting carrying a value in a field the workspace added to activities: one
// more line among who was there and where it is filed.
export const WithCustomFieldValue: Story = {
  render: (args) => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      "GET /custom-fields": () =>
        jsonResponse({
          data: [
            {
              id: "cf-visit-type",
              object: "activity",
              label: "Visit type",
              slug: "visit_type",
              type: "picklist",
              options: ["On site", "Remote"],
              status: "active",
              column_name: "cf_visit_type",
              show_in_create: true,
              created_by: "human:u-1",
              created_at: "2026-01-01T00:00:00Z",
              updated_at: "2026-01-01T00:00:00Z",
            },
          ],
          page: { has_more: false },
        }),
      [`GET /activities/${id}`]: () =>
        jsonResponse({
          id,
          kind: "meeting",
          subject: "Plant walk-through",
          body: "Walked the line with the shift lead.",
          occurred_at: "2024-10-18T10:00:00Z",
          content_state: "available",
          links: [],
          cf_visit_type: "On site",
        }),
    });
    return <OpenActivityDrawer {...args} />;
  },
};
export const WithCustomFieldValueDark: Story = {
  ...WithCustomFieldValue,
  globals: { theme: "dark" },
};

const WEB_FORM: components["schemas"]["WebFormSubmission"] = {
  message: "Second send, right after Back",
  full_name: "Bea Probe",
  email: "back.probe@example.com",
  extra: [{ name: "Fleet size", value: "12 vans" }],
  page_url: "https://www.example.com/quote",
  campaign: [{ name: "utm_source", value: "newsletter" }],
  consent: {
    ticked: true,
    wording: "I agree that Brandt Automotive may contact me about my enquiry.",
    policy_version: "2026-10",
  },
};

// A note a website form wrote. Each field it sent sits under its own label,
// with the page as a link and the consent with its policy.
export const WebFormNote: Story = {
  render: (args) => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      [`GET /activities/${id}`]: () =>
        jsonResponse({
          id,
          kind: "note",
          subject: "Website form: Website quote request",
          body: "> Second send, right after Back",
          occurred_at: "2026-10-28T13:33:00Z",
          content_state: "available",
          source_system: "web_form",
          links: [],
          web_form: WEB_FORM,
        }),
    });
    return <OpenActivityDrawer {...args} />;
  },
  play: async ({ canvasElement }) => {
    // state: the form's fields arrive with the activity
    await within(canvasElement.ownerDocument.body).findByText("Agreed");
  },
};
export const WebFormNoteDark: Story = {
  ...WebFormNote,
  globals: { theme: "dark" },
};

export const WebFormFields: Story = {
  render: () => <WebFormSubmission sent={WEB_FORM} filed={[]} />,
};
export const WebFormFieldsDark: Story = {
  ...WebFormFields,
  globals: { theme: "dark" },
};

export const MeetingNotesNeedConnection: Story = {
  render: (args) => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      "GET /attachments": () =>
        jsonResponse({
          data: [
            {
              id: "gemini-notes",
              entity_type: "activity",
              entity_id: id,
              category: "link",
              filename: "Notes by Gemini",
              url: "https://docs.google.com/document/d/demo-notes/edit",
              created_at: "2026-11-14T11:00:00Z",
              source: "capture",
              captured_by: "connector:gcal",
            },
          ],
          page: { has_more: false, next_cursor: null },
        }),
      [`GET /activities/${id}`]: () =>
        jsonResponse({
          id,
          kind: "meeting",
          subject: "Discovery call",
          occurred_at: "2026-11-14T10:00:00Z",
          content_state: "available",
          meeting_notes_connection: "connect",
          links: [],
        }),
    });
    return <OpenActivityDrawer {...args} />;
  },
  play: async ({ canvasElement }) => {
    // state: the hint arrives with the activity and fades in
    const hint = await within(canvasElement.ownerDocument.body).findByText(
      englishCopy["activity.notes.connectHint"],
    );
    await waitFor(() => expect(hint).toBeVisible());
  },
};
