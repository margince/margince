// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { AlsoWorthDoing, type AlsoWorthDoingProps } from "./connect-also";
import "./conversation.css";

// The extras beside the mailbox on the connect step. The overnight question
// shows only once a mailbox is connected; LinkedIn shows either way. The panel
// opens on its rows, with no intro above them.

const NO_PROFILE: components["schemas"]["LinkedInAccount"] = {
  connected: false,
  connections: 0,
};

const SAVED_PROFILE: components["schemas"]["LinkedInAccount"] = {
  ...NO_PROFILE,
  profile_url: "https://www.linkedin.com/in/anna-example",
};

const ANSWERS: AlsoWorthDoingProps = {
  wantsOvernight: true,
  onWantsOvernightChange: () => {},
  overnightFailed: false,
  linkedinStatus: "pending",
  onLinkedinSave: () => {},
  onLinkedinSkip: () => {},
  linkedinPending: false,
  linkedinError: null,
};

function panel(
  mailConnected: boolean,
  account = NO_PROFILE,
  answers = ANSWERS,
) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ channel_connection: ["read", "create"] }),
      "GET /me/linkedin-account": () => jsonResponse(account),
    });
    return (
      <StoryProviders>
        <AlsoWorthDoing {...answers} mailConnected={mailConnected} />
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof AlsoWorthDoing> = {
  title: "Onboarding/Conversation/Also worth doing",
  component: AlsoWorthDoing,
};
export default meta;
type Story = StoryObj<typeof AlsoWorthDoing>;

export const MailConnected: Story = { render: panel(true) };

export const NoMailbox: Story = { render: panel(false) };

// A profile stored on an earlier visit still shows after a reload.
export const ProfileSaved: Story = {
  render: panel(true, SAVED_PROFILE, { ...ANSWERS, linkedinStatus: "saved" }),
};

// The overnight answer could not be recorded; the step goes on and says so.
export const OvernightFailed: Story = {
  render: panel(true, NO_PROFILE, { ...ANSWERS, overnightFailed: true }),
};
