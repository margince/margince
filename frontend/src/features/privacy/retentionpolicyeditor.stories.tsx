// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import type { RetentionPolicy } from "./retention.logic";
import { DeletePolicyModal, PolicyEditor } from "./retentionpolicyeditor";

const WON_DEALS: RetentionPolicy = {
  id: "00000000-0000-4000-8000-0000000000a2",
  scope: "deal/won",
  object_type: "deal",
  category: "won",
  retain_days: 2555,
  action: "archive",
  lawful_basis: null,
  enabled: true,
  suppressed_by_posture: false,
};

function editing(
  policy: RetentionPolicy,
  { canDelete = true, routes = {} as RouteMap } = {},
) {
  return () => {
    installFetchStub(routes);
    return (
      <StoryProviders>
        <PolicyEditor
          editor={{ id: policy.id, open: true, session: 1 }}
          policies={[policy]}
          canDelete={canDelete}
          onClose={() => undefined}
          onDelete={() => undefined}
        />
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof PolicyEditor> = {
  title: "Settings/Compliance/Privacy and retention/Retention policy editor",
  component: PolicyEditor,
};
export default meta;
type Story = StoryObj<typeof PolicyEditor>;

export const Editing: Story = { render: editing(WON_DEALS) };

export const EditingDark: Story = { ...Editing, globals: { theme: "dark" } };

export const Paused: Story = {
  render: editing({ ...WON_DEALS, enabled: false }),
};

export const WithoutDeleteGrant: Story = {
  render: editing(WON_DEALS, { canDelete: false }),
};

export const SaveRefused: Story = {
  render: editing(WON_DEALS, {
    routes: {
      [`PATCH /retention-policies/${WON_DEALS.id}`]: () =>
        jsonResponse(
          {
            title: "Forbidden",
            status: 403,
            code: "permission_denied",
            detail: "This seat may not change retention.",
          },
          403,
        ),
    },
  }),
  play: async () => {
    // state: the refusal answers a save the reader presses
    const dialog = within(await within(document.body).findByRole("dialog"));
    await userEvent.click(dialog.getByRole("button", { name: /save policy/i }));
    await dialog.findByRole("alert");
  },
};

export const ConfirmDelete: Story = {
  render: () => {
    installFetchStub({});
    return (
      <StoryProviders>
        <DeletePolicyModal policy={WON_DEALS} onClose={() => undefined} />
      </StoryProviders>
    );
  },
};
