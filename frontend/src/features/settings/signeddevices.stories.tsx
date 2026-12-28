// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { SignedInDevicesPanel } from "./signeddevices";

type MySession = components["schemas"]["MySession"];

const meta: Meta<typeof SignedInDevicesPanel> = {
  title: "Settings/You/Account/Signed-in devices",
  component: SignedInDevicesPanel,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof SignedInDevicesPanel>;

function sessionsStory(sessions: readonly MySession[]) {
  return () => {
    installFetchStub({
      "GET /me": () => jsonResponse(meFixture({ roles: ["rep"] })),
      "GET /me/sessions": () => jsonResponse({ sessions }),
    });
    return (
      <StoryProviders>
        <SignedInDevicesPanel />
      </StoryProviders>
    );
  };
}

const PHONE_AGENT =
  "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1";
const LAPTOP_AGENT =
  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36";

const THIS_SESSION: MySession = {
  id: "00000000-0000-4000-8000-0000000000a1",
  user_agent: LAPTOP_AGENT,
  signed_in_at: "2026-11-01T08:00:00Z",
  last_active_at: "2026-11-02T09:30:00Z",
  current: true,
};
const PHONE_SESSION: MySession = {
  id: "00000000-0000-4000-8000-0000000000a2",
  user_agent: PHONE_AGENT,
  signed_in_at: "2026-10-20T18:10:00Z",
  last_active_at: "2026-10-30T07:45:00Z",
  current: false,
};

function laptopSession(day: number): MySession {
  const date = String(day).padStart(2, "0");
  return {
    id: `00000000-0000-4000-8000-0000000001${date}`,
    user_agent: LAPTOP_AGENT,
    signed_in_at: `2026-10-${date}T08:00:00Z`,
    last_active_at: `2026-10-${date}T16:20:00Z`,
    current: false,
  };
}

// This browser is marked and has no button; the phone can be signed out.
export const OneOther: Story = {
  render: sessionsStory([THIS_SESSION, PHONE_SESSION]),
};

// Other sign-ins of the same browser and system share a row that opens. The phone
// and the session that sent no name keep a plain row each.
export const Many: Story = {
  render: sessionsStory([
    THIS_SESSION,
    PHONE_SESSION,
    ...Array.from({ length: 11 }, (_, index) => laptopSession(28 - index)),
    {
      ...PHONE_SESSION,
      id: "00000000-0000-4000-8000-0000000000a3",
      user_agent: null,
      signed_in_at: "2026-10-02T11:05:00Z",
      last_active_at: "2026-10-02T12:00:00Z",
    },
  ]),
};

export const GroupOpen: Story = {
  ...Many,
  play: async ({ canvasElement }) => {
    // state: a group starts closed, and no prop of the panel opens it
    const canvas = within(canvasElement);
    const device = en["account.devicesBrowserOn"]
      .replace("{browser}", "Chrome")
      .replace("{system}", "macOS");
    await userEvent.click(
      await canvas.findByRole("button", {
        name: en["account.devicesSignInsOf"].replace("{device}", device),
      }),
    );
  },
};

export const GroupOpenDark: Story = {
  ...GroupOpen,
  globals: { theme: "dark" },
};

export const GroupOpenPhone: Story = {
  ...GroupOpen,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
