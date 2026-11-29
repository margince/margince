// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { SEEDED_ASSIGNABLE_ROLES } from "../../testing/roles.testkit";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { UsersAdminCard } from "./users-admin";
import type { User } from "./users-members";

const ago = (hours: number) =>
  new Date(Date.now() - hours * 3_600_000).toISOString();
const EVERY_VERB: User["allowed_actions"] = [
  "edit",
  "merge",
  "change_role",
  "issue_password_link",
  "deactivate",
];

const TEAMS = [
  { id: "t-dach", name: "DACH Sales" },
  { id: "t-nordics", name: "Nordics" },
  { id: "t-key", name: "Key Accounts" },
  { id: "t-partners", name: "Partner Channel" },
  { id: "t-renewals", name: "Renewals and Expansion" },
];

const LARS: User = {
  id: "u-1",
  email: "lars@brandt.example",
  display_name: "Lars Brandt",
  timezone: "Europe/Berlin",
  status: "active",
  is_agent: false,
  roles: ["admin"],
  team_ids: ["t-dach"],
  last_active_at: ago(2),
  created_at: "2026-01-12T09:00:00Z",
  allowed_actions: ["issue_password_link"],
};

const DANA: User = {
  id: "u-2",
  email: "dana@brandt.example",
  display_name: "Dana Kessler",
  timezone: "Europe/Berlin",
  status: "active",
  is_agent: false,
  roles: ["rep"],
  team_ids: ["t-dach", "t-nordics"],
  last_active_at: ago(30),
  created_at: "2026-02-03T09:00:00Z",
  allowed_actions: EVERY_VERB,
};

const IVY: User = {
  id: "u-4",
  email: "ivy@brandt.example",
  display_name: "Ivy Lindqvist",
  timezone: "Europe/Berlin",
  status: "invited",
  is_agent: false,
  roles: ["rep"],
  team_ids: ["t-nordics"],
  created_at: "2026-09-30T09:00:00Z",
  allowed_actions: EVERY_VERB,
};

const RETIRED: User = {
  id: "u-3",
  email: "otto@brandt.example",
  display_name: "Otto Fischer",
  timezone: "Europe/Berlin",
  status: "deactivated",
  is_agent: false,
  roles: ["rep"],
  team_ids: [],
  last_active_at: ago(24 * 60),
  created_at: "2026-01-20T09:00:00Z",
  allowed_actions: ["edit", "merge", "remove", "change_role", "reactivate"],
};

const HELD: User = {
  id: "u-5",
  email: "sam@brandt.example",
  display_name: "Sam Okafor",
  timezone: "Europe/Berlin",
  status: "suspended",
  is_agent: false,
  roles: ["manager"],
  team_ids: ["t-key"],
  last_active_at: ago(200),
  created_at: "2026-03-01T09:00:00Z",
  allowed_actions: ["change_role", "deactivate"],
};

// The agent seat owns records, so it is listed, and holds no role.
const AGENT: User = {
  id: "u-agent",
  email: "agent@brandt.gradion.local",
  display_name: "Brandt Agent",
  timezone: "Europe/Berlin",
  status: "active",
  is_agent: true,
  roles: [],
  created_at: "2026-01-12T09:00:00Z",
  allowed_actions: ["deactivate"],
};

const LONG: User = {
  id: "u-long",
  email:
    "maximiliane.von-hohenzollern-sigmaringen@vertrieb.brandt-industrieanlagen.example",
  display_name: "Maximiliane Theodora von Hohenzollern-Sigmaringen",
  timezone: "Europe/Berlin",
  status: "active",
  is_agent: false,
  roles: ["manager"],
  team_ids: TEAMS.map((team) => team.id),
  last_active_at: ago(0.2),
  created_at: "2026-04-01T09:00:00Z",
  allowed_actions: EVERY_VERB,
};

const ROSTER = [LARS, DANA, IVY, HELD, RETIRED, AGENT];
const ADMIN: { roles: string[]; allow: GrantSpec } = {
  roles: ["admin"],
  allow: { user_admin: ["read", "create", "update", "delete"] },
};

type Users = () => Response | Promise<Response>;

// The installation as two legal entities, Dana working for the second one.
const ENTITY_ROUTES = {
  "GET /legal-entities": () =>
    jsonResponse({
      data: [
        { id: "le-default", is_default: true, display_name: "Example Germany" },
        { id: "le-vienna", is_default: false, display_name: "Example Vietnam" },
      ].map((entity) => ({
        ...entity,
        address: {},
        member_count: 0,
        version: 1,
        created_at: "2026-01-12T09:00:00Z",
        updated_at: "2026-01-12T09:00:00Z",
      })),
    }),
  "GET /legal-entities/le-vienna/members": () =>
    jsonResponse({
      data: [
        {
          user_id: DANA.id,
          legal_entity_id: "le-vienna",
          assigned_at: "2026-02-03T09:00:00Z",
        },
      ],
    }),
};

function story(
  users: Users,
  identity: { roles: string[]; allow?: GrantSpec } = ADMIN,
  passwordLinks = false,
  extraRoutes: Parameters<typeof installFetchStub>[0] = {},
) {
  return () => {
    installFetchStub({
      ...extraRoutes,
      "GET /me": () =>
        jsonResponse({
          ...meFixture({ roles: identity.roles, allow: identity.allow }),
          admin_password_link: passwordLinks,
        }),
      "GET /users": users,
      "GET /teams": () => jsonResponse({ data: TEAMS, page: {} }),
      "GET /users/assignable-roles": () =>
        jsonResponse({ roles: SEEDED_ASSIGNABLE_ROLES }),
    });
    return (
      <StoryProviders>
        <UsersAdminCard />
      </StoryProviders>
    );
  };
}

const roster = (data: Partial<User>[]) => () =>
  jsonResponse({ data, page: {} });

const meta = {
  title: "Settings/People/Members/Members",
  component: UsersAdminCard,
} satisfies Meta<typeof UsersAdminCard>;
export default meta;
type Story = StoryObj<typeof meta>;

// Every status a seat can be in, the agent seat, and Lars as the one admin.
// His role reads as words; the reason is on hover and for a screen reader.
export const Roster: Story = { render: story(roster(ROSTER), ADMIN, true) };

// Under 36rem the table folds: member with its status and the menu on line
// one; role, teams and activity on line two.
export const RosterPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: story(roster(ROSTER), ADMIN, true),
};

// A roster of 450: the first 100 rows are drawn, the next batches as the
// reader scrolls, and the caption counts all 450.
const LARGE_ROSTER = Array.from({ length: 450 }, (_, at) => {
  const n = String(at).padStart(3, "0");
  return {
    ...DANA,
    id: `u-roster-${n}`,
    display_name: `Roster Member ${n}`,
    email: `roster-${n}@example.test`,
  };
});
export const LargeRoster: Story = {
  render: story(roster(LARGE_ROSTER), ADMIN, true),
};

export const LongContent: Story = {
  render: story(roster([LARS, LONG, DANA]), ADMIN, true),
};

// The relay refused Ivy's invitation mail: the row says so, and its menu
// offers a resend.
export const InvitationMailFailed: Story = {
  render: story(
    roster([
      LARS,
      {
        ...IVY,
        invite_email_state: "failed",
        allowed_actions: ["resend_invite", ...(EVERY_VERB ?? [])],
      },
    ]),
    ADMIN,
    true,
  ),
};

export const OnlyTheAdmin: Story = { render: story(roster([LARS])) };

export const Empty: Story = { render: story(roster([])) };

export const Loading: Story = {
  render: story(() => new Promise<Response>(() => undefined)),
};

export const Failed: Story = {
  render: story(() =>
    jsonResponse(
      { title: "Internal Server Error", status: 500, detail: "Read failed." },
      500,
    ),
  ),
};

// A delegated administrator. Last activity and the role change are withheld
// on members they do not outrank, and read as not available and outside their
// access.
export const Delegated: Story = {
  render: story(
    roster(
      ROSTER.map((member) =>
        (member.roles ?? []).includes("admin")
          ? { ...member, last_active_at: undefined, allowed_actions: [] }
          : member,
      ),
    ),
    {
      roles: ["custom"],
      allow: { user_admin: ["read", "create", "update", "delete"] },
    },
  ),
};

// The roster read without `user_admin:read`: no roles, teams, activity or
// verbs. The settings page, not the card, says the page is read-only.
export const NotAnAdmin: Story = {
  render: story(
    roster(
      ROSTER.filter((member) => member.status !== "deactivated").map(
        ({
          roles: _roles,
          allowed_actions: _actions,
          team_ids: _teams,
          last_active_at: _activity,
          ...rest
        }) => rest,
      ),
    ),
    { roles: ["ops"] },
  ),
};

// Invite and deactivate without the role change: roles read as words under one
// card sentence.
export const RolesWithheld: Story = {
  render: story(roster(ROSTER), {
    roles: ["custom"],
    allow: { user_admin: ["read", "create", "delete"] },
  }),
};

// A press on a role opens its dialog, and the chooser in it lists the roles.
export const RoleChooser: Story = {
  render: story(roster([LARS, DANA, IVY]), ADMIN),
  play: async ({ canvasElement }) => {
    // state: the chooser opens through a press and a combobox open; no arg opens it.
    const canvas = within(canvasElement);
    const roleOf = /Dana Kessler’s role/;
    await userEvent.click(await canvas.findByRole("button", { name: roleOf }));
    const body = within(canvasElement.ownerDocument.body);
    const dialog = await body.findByRole("dialog", { name: roleOf });
    await userEvent.click(
      within(dialog).getByRole("combobox", { name: roleOf }),
    );
    await body.findByRole("listbox");
  },
};

export const InviteDialog: Story = {
  render: story(roster([LARS, DANA]), {
    roles: ["admin"],
    allow: { user_admin: ["read", "create"] },
  }),
  play: async ({ canvasElement }) => {
    // state: the dialog opens on a press of Invite; no arg opens it.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: englishCopy["users.inviteOpen"],
      }),
    );
    await within(document.body).findByRole("dialog");
  },
};

export const RowMenuOpen: Story = {
  render: story(roster(ROSTER), ADMIN, true),
  play: async ({ canvasElement }) => {
    // state: the menu opens on a press; no arg opens it.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: "Actions for Dana Kessler" }),
    );
    await canvas.findByRole("button", {
      name: "Actions for Dana Kessler",
      expanded: true,
    });
  },
};

// With a second legal entity the roster names each member's, and an admin who
// may assign one changes it in place.
export const TwoLegalEntities: Story = {
  render: story(
    roster(ROSTER),
    {
      roles: ["admin"],
      allow: {
        user_admin: ["read", "create", "update", "delete"],
        legal_entity: ["read", "update"],
      },
    },
    false,
    ENTITY_ROUTES,
  ),
};

export const LongLabelsAndDeactivatedMember: Story = {
  render: story(
    roster([
      LARS,
      { ...LONG, roles: ["ops"] },
      { ...RETIRED, team_ids: TEAMS.map((team) => team.id) },
    ]),
    {
      roles: ["admin"],
      allow: {
        user_admin: ["read", "create", "update", "delete"],
        legal_entity: ["read", "update"],
      },
    },
    false,
    ENTITY_ROUTES,
  ),
};
