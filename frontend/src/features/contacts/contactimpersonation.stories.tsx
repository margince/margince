// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  meRoute,
  permissionDenied,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactImpersonationWarning } from "./contactimpersonation";
import { populated } from "./contactpage.fixtures";

// The warning the contact page draws over a sender that showed a sign of
// impersonation. One story for each reason, one for a reader who may only view
// the contact, and one for a refused clear.

const DETECTED_AT = "2026-08-10T07:30:00Z";

const MAY_EDIT = meRoute({ contact: ["read", "update"] });

const meta: Meta<typeof ContactImpersonationWarning> = {
  title: "Records/Contact/Impersonation warning",
  component: ContactImpersonationWarning,
  args: {
    contact: {
      ...populated.contact,
      impersonation_warning: {
        reason: "punycode_domain",
        detected_at: DETECTED_AT,
      },
    },
  },
  beforeEach: () => installFetchStub({ "GET /me": MAY_EDIT }),
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof ContactImpersonationWarning>;

export const PunycodeDomain: Story = {};

export const DisplayNameOtherDomain: Story = {
  args: {
    contact: {
      ...populated.contact,
      impersonation_warning: {
        reason: "display_name_other_domain",
        detected_at: DETECTED_AT,
      },
    },
  },
};

export const ReasonNotRecorded: Story = {
  args: {
    contact: {
      ...populated.contact,
      impersonation_warning: { detected_at: DETECTED_AT },
    },
  },
};

// The warning stands without its answer; the page's head says why.
export const ViewOnly: Story = {
  args: {
    contact: {
      ...populated.contact,
      writable: false,
      impersonation_warning: {
        reason: "punycode_domain",
        detected_at: DETECTED_AT,
      },
    },
  },
};

export const ClearRefused: Story = {
  beforeEach: () =>
    installFetchStub({
      "GET /me": MAY_EDIT,
      "POST /contacts/p-1/impersonation-warning/clear": permissionDenied,
    }),
  play: async ({ canvasElement }) => {
    // state: the refusal comes back from pressing Looks fine, which no prop does
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: en["contact.impersonation.clear"],
      }),
    );
    await expect(await canvas.findByRole("alert")).toBeVisible();
  },
};

export const PunycodeDomainDark: Story = {
  ...PunycodeDomain,
  globals: { theme: "dark" },
};
