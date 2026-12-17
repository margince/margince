// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { within } from "storybook/test";
import type { components } from "../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { EditAttendeesDialog } from "./attendeeedit";

// "Edit attendees" on a call typed by hand: the contacts and colleagues it was
// logged with, and the colleague who logged it, who cannot be taken off.

type Activity = components["schemas"]["Activity"];

const CALL_ID = "01a05500-0000-7000-8000-0000000000d1";

const CALL: Activity = {
  id: CALL_ID,
  kind: "call",
  subject: "Renewal call",
  occurred_at: "2026-07-06T09:00:00Z",
  occurred_precision: "instant",
  writable: true,
  offers_email: false,
  is_done: true,
  source: "manual",
  captured_by: "human:u-me",
  created_at: "2026-07-06T09:00:00Z",
  updated_at: "2026-07-06T09:00:00Z",
  version: 4,
  links: [
    { entity_type: "contact", entity_id: "c-ada" },
    { entity_type: "contact", entity_id: "c-bao" },
  ],
  colleague_ids: ["u-me", "u-ben"],
};

const meta: Meta<typeof EditAttendeesDialog> = {
  title: "Records/Edit attendees",
  component: EditAttendeesDialog,
};
export default meta;
type Story = StoryObj<typeof EditAttendeesDialog>;

/** Two contacts and two colleagues; only the colleague who did not log it can be removed. */
export const TwoContactsTwoColleagues: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read", "update"] }),
      [`GET /activities/${CALL_ID}`]: () => jsonResponse(CALL),
      "GET /records/references": () =>
        jsonResponse({
          data: [
            { id: "c-ada", name: "Ada Open" },
            { id: "c-bao", name: "Bao Nguyen" },
          ],
        }),
      "GET /users": () =>
        jsonResponse({
          data: [
            { id: "u-me", display_name: "Lena Fischer", is_agent: false },
            { id: "u-ben", display_name: "Ben Hartmann", is_agent: false },
            { id: "u-cy", display_name: "Cy Newcomer", is_agent: false },
          ],
          page: { next_cursor: null },
        }),
    });
    return (
      <StoryProviders>
        <EditAttendeesDialog
          id={CALL_ID}
          invalidateKeys={[]}
          onClose={() => {}}
        />
      </StoryProviders>
    );
  },
  play: async () => {
    // state: the attendees arrive with the activity and name reads
    await within(document.body).findByText("Bao Nguyen");
  },
};

export const TwoContactsTwoColleaguesDark: Story = {
  ...TwoContactsTwoColleagues,
  globals: { theme: "dark" },
};
