// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  permissionDenied,
  StoryProviders,
} from "../../testing/story-utils";
import { RecordRolesCard } from "./recordroles";

// Settings › the responsibilities somebody can hold on a record.
// The retired role stays listed with its switch off, because assignments still
// carry it. Applies to is read-only: the server refuses narrowing a live role.

function role(
  key: string,
  label: string,
  recordTypes: string[],
  assigneeKinds: string[],
  extra: Record<string, unknown> = {},
) {
  return {
    id: `role-${key}`,
    key,
    label,
    record_types: recordTypes,
    assignee_kinds: assigneeKinds,
    sort_order: 10,
    active: true,
    system: true,
    version: 1,
    created_at: "2026-08-01T08:00:00Z",
    updated_at: "2026-08-01T08:00:00Z",
    ...extra,
  };
}

const ROLES = {
  data: [
    role(
      "account_manager",
      "Account manager",
      ["company", "deal", "project"],
      ["user"],
    ),
    role("sales_engineer", "Sales engineer", ["deal"], ["user"]),
    role("delivery_lead", "Delivery lead", ["project"], ["user"]),
    role(
      "technical_contact",
      "Technical contact",
      ["company", "deal", "project"],
      ["user", "team"],
    ),
    role("support_team", "Support team", ["company", "project"], ["team"]),
    // Added by this workspace and since withdrawn. Still listed, because
    // assignments made while it was live still carry it.
    role("launch_buddy", "Launch buddy", ["project"], ["user"], {
      system: false,
      active: false,
    }),
  ],
};

const ADMIN = { custom_field: ["read", "create", "update", "delete"] } as const;
const READER = { custom_field: ["read"] } as const;
const ADDER = { custom_field: ["read", "create"] } as const;

const DUPLICATE = {
  type: "about:blank",
  title: "Conflict",
  status: 409,
  code: "name_taken",
  detail:
    'a record role called "Technical contact" already exists; choose a different name',
};

function story(
  allow: Parameters<typeof meRoute>[0],
  refuseName = false,
  refuseFlip = false,
) {
  return () => {
    installFetchStub({
      "GET /me": meRoute(allow),
      "GET /record-roles": () => jsonResponse(ROLES),
      ...(refuseName && {
        "POST /record-roles": () => jsonResponse(DUPLICATE, 409),
      }),
      ...(refuseFlip && {
        "PATCH /record-roles/role-delivery_lead": permissionDenied,
      }),
    });
    return (
      <StoryProviders>
        <RecordRolesCard />
      </StoryProviders>
    );
  };
}

const meta = {
  title: "Settings/Sales/Records and fields/Responsibility roles",
  component: RecordRolesCard,
} satisfies Meta<typeof RecordRolesCard>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Admin: Story = { render: story(ADMIN) };

// Every control refused, the list still readable: the page is a report to a
// holder who may not change it, not a wall.
export const Reader: Story = { render: story(READER) };

// May add but not edit: no page callout covers it, so the card says why.
export const Adder: Story = {
  render: story(ADDER),
  play: async ({ canvasElement }) => {
    // state: the notice draws once the stubbed session answers.
    await within(canvasElement).findByText(
      englishCopy["leadSources.addOnlyTitle"],
    );
  },
};

export const AdminDark: Story = {
  globals: { theme: "dark" },
  render: story(ADMIN),
};

// At 390 each row folds: the name with its switch and menu, over where it applies.
export const AdminPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: story(ADMIN),
};

export const RenamingRole: Story = {
  render: story(ADMIN),
  play: async ({ canvasElement }) => {
    // state: the rename dialog opens only from a row's action menu.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: "Actions for Sales engineer" }),
    );
    const page = within(canvasElement.ownerDocument.body);
    await userEvent.click(page.getByRole("button", { name: "Rename" }));
    await page.findByRole("dialog");
  },
};

// The server refuses a name whose key is taken: the dialog says so on the field.
export const DuplicateRole: Story = {
  render: story(ADMIN, true),
  play: async ({ canvasElement }) => {
    // state: the duplicate-name notice comes back only from a submit the server turns down.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: "Add role" }),
    );
    const page = within(canvasElement.ownerDocument.body);
    const dialog = within(await page.findByRole("dialog"));
    await userEvent.type(dialog.getByLabelText(/^Name/), "Sales engineer");
    await userEvent.click(dialog.getByRole("checkbox", { name: "Deal" }));
    await userEvent.click(dialog.getByRole("checkbox", { name: "Colleague" }));
    await userEvent.click(dialog.getByRole("button", { name: "Add role" }));
    await dialog.findByText(englishCopy["recordRoles.duplicate"]);
  },
};

// The press both add-form frames make, named rather than inherited.
//
// A story that picks up its `play` through a spread of another story is indexed
// WITHOUT the `play-fn` tag — the indexer reads the object literal in front of
// it, not what the spread resolves to — and the capture gate keys its settle on
// that tag. The dark frame was therefore screenshotted 250ms after paint rather
// than 1.5s, which is before the dialog this story is named for has opened.
const openTheAddForm: Story["play"] = async ({ canvasElement }) => {
  // state: the form opens only from the card's Add role button.
  const canvas = within(canvasElement);
  await userEvent.click(
    await canvas.findByRole("button", { name: "Add role" }),
  );
  await within(canvasElement.ownerDocument.body).findByRole("dialog");
};

// The add form is a dialog behind the header verb rather than a row under the
// list, where its own label would have read as one of the roles.
export const AddingRole: Story = {
  render: story(ADMIN),
  play: openTheAddForm,
};

export const AddingRoleDark: Story = {
  render: story(ADMIN),
  play: openTheAddForm,
  globals: { theme: "dark" },
};

export const RefusedSwitch: Story = {
  render: story(ADMIN, false, true),
  play: async ({ canvasElement }) => {
    // state: the refusal comes back only from a switch the server turns down.
    const canvas = within(canvasElement);
    const refused = await canvas.findByRole("switch", {
      name: "Delivery lead can be newly assigned",
    });
    await userEvent.click(refused);
    await canvas.findByText(englishCopy["leadSources.notSaved"]);
  },
};
