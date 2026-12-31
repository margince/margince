// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { recordNamesRoutes } from "../testing/recordnames.testkit";
import { StoryProviders, stubWithSession } from "../testing/story-utils";
import type { Relationship } from "./relationships";
import {
  EditRelationshipAction,
  RemoveRelationshipAction,
  useRelationshipRemoval,
} from "./relationshipverbs";

// One stakeholder edge's two verbs, as the relationship rows draw them.

const SCOPE = { deal_id: "01a03000-0000-7000-8000-00000000d001" };

const EDGE = {
  id: "rel-1",
  kind: "deal_stakeholder",
  deal_id: SCOPE.deal_id,
  contact_id: "c1",
  role: "champion",
  is_current_primary: false,
  source: "manual",
  can_archive: true,
  can_update: true,
  version: 1,
  created_at: "2026-12-09T09:00:00Z",
  updated_at: "2026-12-09T09:00:00Z",
} as Relationship;

function Verbs() {
  stubWithSession(recordNamesRoutes({ contact: { c1: "Mai Trần" } }), {
    relationship: ["read", "update", "delete"],
  });
  const removal = useRelationshipRemoval(SCOPE);
  return (
    <div style={{ display: "flex", gap: "var(--space-2)" }}>
      <EditRelationshipAction rel={EDGE} scope={SCOPE} />
      <RemoveRelationshipAction
        counterparty={{ kind: "contact", id: "c1" }}
        onRemove={() => removal.ask(EDGE)}
      />
      {removal.dialog}
    </div>
  );
}

const meta: Meta<typeof EditRelationshipAction> = {
  title: "Records/Relationships/Edge verbs",
  component: EditRelationshipAction,
};
export default meta;

type Story = StoryObj<typeof EditRelationshipAction>;

/** Edit opens the edge's role and dates; Remove asks before it deletes. */
export const EdgeVerbs: Story = {
  render: () => (
    <StoryProviders>
      <Verbs />
    </StoryProviders>
  ),
};
