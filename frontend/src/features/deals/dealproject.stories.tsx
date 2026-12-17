// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DealProjectLine } from "./dealproject";
import { StartDeliveryPrompt } from "./dealstartdelivery";

// The delivery half of a deal: which project it feeds, and the one offer a won
// deal gets when its company has exactly one open project to feed.
//
// The project line has three states. A project the reader can open, no
// project at all, and one that exists but is not theirs to see. The last is
// why the line survives a null id. Drawing nothing would say "no project",
// a claim about the deal rather than about the reader's grants.

const meta: Meta = {
  title: "Records/Deal 360/Project",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;
type Deal = components["schemas"]["Deal"];
type Project = components["schemas"]["Project"];

const project: Project = {
  id: "pr-1",
  name: "Spare parts portal",
  phase: "pursuing",
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
  version: 2,
};

function deal(over: Partial<Deal>): Deal {
  return {
    id: "d-1",
    name: "Depot rollout",
    company_id: "o-1",
    pipeline_id: null,
    stage_id: null,
    status: "open",
    source: "manual",
    captured_by: "human:u-1",
    created_at: "2026-08-01T00:00:00Z",
    updated_at: "2026-08-01T00:00:00Z",
    project_id: null,
    version: 3,
    ...over,
  };
}

function Line({ deal: subject }: Readonly<{ deal: Deal }>) {
  installFetchStub({
    "GET /me": meRoute({
      deal: ["read", "update"],
      project: ["read", "create"],
    }),
    "GET /projects/pr-1": () => jsonResponse(project),
  });
  return (
    <StoryProviders>
      <DealProjectLine deal={subject} />
    </StoryProviders>
  );
}

export const LineLinked: Story = {
  render: () => <Line deal={deal({ project_id: "pr-1" })} />,
};

// A withheld project: the id is null and `masked_fields` names it. The line
// stays and carries the mask rather than disappearing into the same blank a
// deal with no project draws.
export const LineWithheld: Story = {
  render: () => (
    <Line deal={deal({ project_id: null, masked_fields: ["project_id"] })} />
  ),
};

// Nothing to draw, which is the correct rendering and an unexplained empty
// canvas — so the story says which of the two blanks this is.
export const LineAbsent: Story = {
  render: () => (
    <div>
      <p className="t-caption">
        No project on this deal — the line renders nothing.
      </p>
      <Line deal={deal({})} />
    </div>
  ),
};

function Prompt({
  deal: subject,
  projects,
}: Readonly<{ deal: Deal; projects: Project[] }>) {
  installFetchStub({
    "GET /me": meRoute({
      deal: ["read", "update"],
      project: ["read", "create"],
    }),
    "GET /projects": () =>
      jsonResponse({
        data: projects,
        page: { next_cursor: null, has_more: false },
      }),
    "GET /projects/pr-1": () => jsonResponse(project),
  });
  return (
    <StoryProviders>
      <StartDeliveryPrompt deal={subject} />
    </StoryProviders>
  );
}

export const StartDeliveryOffered: Story = {
  render: () => <Prompt deal={deal({ status: "won" })} projects={[project]} />,
};

// The retry state: the deal already names the project, so only the move into
// delivery is still owed and the offer says so.
export const StartDeliveryAttached: Story = {
  render: () => (
    <Prompt
      deal={deal({ status: "won", project_id: "pr-1" })}
      projects={[project]}
    />
  ),
};

// Two open projects is a choice, not an offer: the prompt stands down and the
// reader picks on the edit form.
export const StartDeliverySilentOnTwo: Story = {
  render: () => (
    <div>
      <p className="t-caption">
        Two open projects — the offer stands down, because attaching to either
        would be a guess.
      </p>
      <Prompt
        deal={deal({ status: "won" })}
        projects={[
          project,
          { ...project, id: "pr-2", name: "Second site" } as Project,
        ]}
      />
    </div>
  ),
};
