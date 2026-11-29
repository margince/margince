// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ActionVerb } from "./contactmomentverb";

type Contact = components["schemas"]["Contact"];
type ContactMomentAction = components["schemas"]["ContactMomentAction"];

// The moment card's verbs under each answer the activity gate gives.
const meta: Meta = {
  title: "Records/Contact 360/Moment verbs",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const ANNA: Contact = {
  id: "p-1",
  full_name: "Anna Weber",
  source: "manual",
  captured_by: "human:u1",
  attachable: true,
  created_at: "2026-05-01T08:00:00Z",
  updated_at: "2026-07-01T08:00:00Z",
};

const LOG: ContactMomentAction = {
  kind: "log_activity",
  label: "Log an interaction",
  state: "available",
  destination: { surface: "activity_log" },
};

const RESEARCH: ContactMomentAction = {
  kind: "open_research",
  label: "Open research",
  state: "available",
  destination: { surface: "research" },
};

const WRITES: Parameters<typeof meRoute>[0] = {
  contact: ["read", "update"],
  activity: ["read", "create"],
};

function verbs(
  contact: Contact,
  grants: Parameters<typeof meRoute>[0],
  seat: "full" | "read" = "full",
) {
  installFetchStub({ "GET /me": meRoute(grants, { seat }) });
  return (
    <StoryProviders>
      <div style={{ display: "flex", gap: "0.5rem", flexWrap: "wrap" }}>
        <ActionVerb
          action={LOG}
          contact={contact}
          primary
          onAction={() => undefined}
        />
        <ActionVerb
          action={RESEARCH}
          contact={contact}
          onAction={() => undefined}
        />
      </div>
    </StoryProviders>
  );
}

/** A writing role on its own contact: both verbs press. */
export const Writable: Story = { render: () => verbs(ANNA, WRITES) };

/** A writing role on a colleague's contact: Log stays, refused by the row. */
export const NotYours: Story = {
  render: () => verbs({ ...ANNA, attachable: false }, WRITES),
};

/** A role that only reads: the writing verb is not drawn at all. */
export const ReadOnlyRole: Story = {
  render: () => verbs(ANNA, { contact: ["read"], activity: ["read"] }),
};

export const ReadOnlyRolePhone: Story = {
  ...ReadOnlyRole,
  tags: ["uat-phone"],
};

/** A read seat: the writing verb is not drawn, whatever the role holds. */
export const ReadSeat: Story = {
  render: () => verbs(ANNA, WRITES, "read"),
};

/** A writing role whose row is its own but whose role is short this action. */
export const RoleRefusesTheAction: Story = {
  render: () =>
    verbs(ANNA, { contact: ["read", "update"], activity: ["read"] }),
};
