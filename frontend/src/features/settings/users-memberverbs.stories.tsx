// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { browserZone } from "../../format/timezone";
import { en } from "../../i18n/en";
import { openedMenuLines } from "../../testing/overflowmenu.play";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import type { User } from "./users-members";
import { MemberVerbs } from "./users-memberverbs";

function member(over: Partial<User>): User {
  return {
    id: "u-2",
    email: "dana@brandt.example",
    display_name: "Dana Kessler",
    timezone: browserZone(),
    status: "active",
    is_agent: false,
    roles: ["rep"],
    ...over,
  };
}

function verbs(who: User) {
  return () => {
    installFetchStub({
      "POST /users/u-2/deactivate": () => jsonResponse({}),
      "POST /users/u-2/reactivate": () => jsonResponse({}),
    });
    return (
      <StoryProviders>
        <MemberVerbs member={who} />
      </StoryProviders>
    );
  };
}

const open = async ({ canvasElement }: { canvasElement: HTMLElement }) => {
  // state: the actions menu opens only on a press of its trigger.
  await userEvent.click(
    await within(canvasElement).findByRole("button", {
      name: "Actions for Dana Kessler",
    }),
  );
  await within(canvasElement).findByRole("button", {
    name: "Actions for Dana Kessler",
    expanded: true,
  });
};

const meta: Meta<typeof MemberVerbs> = {
  title: "Settings/People/Members/Member actions",
  component: MemberVerbs,
};
export default meta;
type Story = StoryObj<typeof MemberVerbs>;

export const ActiveMember: Story = {
  render: verbs(
    member({ allowed_actions: ["issue_password_link", "deactivate"] }),
  ),
  play: open,
};

const trigger = (canvasElement: HTMLElement) =>
  within(canvasElement).findByRole("button", {
    name: "Actions for Dana Kessler",
  });

/** Every verb offered: Edit, Access, Admin, Remove, each a group of its own. */
export const EveryVerbInItsGroup: Story = {
  render: verbs(
    member({
      allowed_actions: [
        "edit",
        "merge",
        "remove",
        "issue_password_link",
        "resend_invite",
        "remove_mfa",
        "hand_over",
        "deactivate",
      ],
    }),
  ),
  play: async ({ canvasElement }) => {
    // browser: css-visibility, a separator shows only between two runs of lines
    await expect(await openedMenuLines(await trigger(canvasElement))).toEqual([
      en["users.edit"],
      "|",
      en["users.resendInvite"],
      en["users.link.action"],
      en["users.removeMfa"],
      "|",
      en["users.handover.action"],
      en["users.merge"],
      "|",
      en["users.deactivate"],
      en["users.remove"],
    ]);
  },
};

/** Two verbs offered: the empty Edit and Admin groups take their separators. */
export const EmptyGroupsCollapse: Story = {
  render: verbs(
    member({ allowed_actions: ["issue_password_link", "deactivate"] }),
  ),
  play: async ({ canvasElement }) => {
    // browser: css-visibility, an emptied group draws neither itself nor its separator
    await expect(await openedMenuLines(await trigger(canvasElement))).toEqual([
      en["users.link.action"],
      "|",
      en["users.deactivate"],
    ]);
  },
};

export const DeactivatedMember: Story = {
  render: verbs(
    member({ status: "deactivated", allowed_actions: ["reactivate"] }),
  ),
  play: open,
};

// Nothing offered draws no trigger at all.
export const NothingOffered: Story = {
  render: verbs(member({ allowed_actions: [] })),
};
