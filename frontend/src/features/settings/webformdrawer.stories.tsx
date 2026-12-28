// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  INQUIRY_FORM,
  INQUIRY_GRANTS,
  INQUIRY_MEMBERS,
} from "../../components/websiteinquiry.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { WebFormDrawer } from "./webformdrawer";
import { WEB_FORM_SENDERS } from "./webformkinds";
import { SenderField } from "./webformsender";
import "./webforms.css";

const meta: Meta<typeof WebFormDrawer> = {
  title: "Settings/Data/Website forms/Form settings",
  component: WebFormDrawer,
};
export default meta;
type Story = StoryObj<typeof WebFormDrawer>;

function setup(linked: boolean, notifyOwner = false) {
  return () => {
    installFetchStub({
      "GET /me": meRoute(INQUIRY_GRANTS),
      "GET /users": () => jsonResponse({ data: INQUIRY_MEMBERS }),
      "GET /users/names": () => jsonResponse({ data: INQUIRY_MEMBERS }),
    });
    return (
      <StoryProviders>
        <WebFormDrawer
          form={{
            ...INQUIRY_FORM,
            notify_owner: notifyOwner,
            handling_automation_id: linked
              ? INQUIRY_FORM.handling_automation_id
              : null,
          }}
          onClose={() => {}}
        />
      </StoryProviders>
    );
  };
}
export const LegacyOwner: Story = { render: setup(false) };
export const OwnerNotified: Story = { render: setup(false, true) };
export const LinkedInquiryPolicy: Story = { render: setup(true) };

/** Where a new form lives: the tiles that need no developer come first. */
export const SenderOfANewForm: Story = {
  render: () => (
    <StoryProviders>
      <div style={{ maxInlineSize: "36rem" }}>
        <SenderField
          sender="tally"
          editing={false}
          senders={WEB_FORM_SENDERS}
          onChange={() => {}}
        />
      </div>
    </StoryProviders>
  ),
};
