// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, within } from "storybook/test";
import { WRITES_RECORDS } from "../../testing/mefixture";
import { COMPANY, project } from "../../testing/projects.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ProjectsScreen } from "./projects";

// The projects list with rows, and with none yet. The page a row leads to is
// the other screen, and its stories live beside it in `project360.stories.tsx`.

const meta: Meta<typeof ProjectsScreen> = {
  title: "Records/Projects",
  component: ProjectsScreen,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof ProjectsScreen>;

const rows = [
  project({ id: "pr-1", name: "CRM rollout", key: "ACME-CRM" }),
  project({
    id: "pr-2",
    name: "Fleet retrofit",
    key: "FLEET",
    phase: "delivering",
    last_activity_at: "2026-07-20T09:00:00Z",
  }),
  project({
    id: "pr-3",
    name: "Warehouse pilot",
    key: null,
    phase: "closed",
    owner_id: null,
    last_activity_at: null,
  }),
  // A customer this seat may not see, and a project with none at all.
  project({
    id: "pr-5",
    name: "Data migration",
    key: null,
    company_id: null,
    masked_fields: ["company_id"],
  }),
  project({
    id: "pr-6",
    name: "Internal tooling",
    key: null,
    company_id: null,
  }),
];

// The list itself plus the directory reads its cells resolve names through: an
// unrouted path answers with an empty page, so a missing route here reads as a
// row whose owner and company are simply blank.
function installList(projects: unknown[]) {
  installFetchStub({
    "GET /me": meRoute(WRITES_RECORDS),
    "GET /projects": () =>
      jsonResponse({
        data: projects,
        page: { next_cursor: null, has_more: false },
      }),
    "GET /companies": () =>
      jsonResponse({ data: [COMPANY], page: { next_cursor: null } }),
    [`GET /companies/${COMPANY.id}`]: () => jsonResponse(COMPANY),
    "GET /records/references": () =>
      jsonResponse({
        data: [
          {
            id: COMPANY.id,
            name: COMPANY.display_name,
            archived: false,
            logo: null,
          },
        ],
      }),
    "GET /users": () =>
      jsonResponse({
        data: [{ id: "u-me", display_name: "Me", status: "active" }],
        page: { next_cursor: null },
      }),
  });
}

export const List: Story = {
  render: () => {
    installList(rows);
    return (
      <StoryProviders>
        <ProjectsScreen />
      </StoryProviders>
    );
  },
};

/** At 390px line one ends in the phase and line two names the customer, when there is one. */
export const ListPhone: Story = {
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => {
    installList(rows);
    return (
      <StoryProviders>
        <ProjectsScreen />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the phone rows draw after the list read answers.
    const canvas = within(canvasElement);
    await canvas.findAllByText(COMPANY.display_name);
    await canvas.findByText("Internal tooling");
  },
};

/** `#/projects/new`: the list with its create form open, as `C` opens it. */
export const CreateFormOpen: Story = {
  render: () => {
    installList(rows);
    return (
      <StoryProviders>
        <ProjectsScreen startCreating />
      </StoryProviders>
    );
  },
  play: async () => {
    // state: the dialog portals to the body after mount, so the frame waits for it.
    await screen.findByRole("dialog", { name: "New project" });
  },
};

/** No project yet: the list's one empty line with the head's create verb. */
export const FirstRun: Story = {
  render: () => {
    installList([]);
    return (
      <StoryProviders>
        <ProjectsScreen />
      </StoryProviders>
    );
  },
};
