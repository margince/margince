// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { useTaskUpdate } from "../../components/taskactions";
import { en as englishCopy } from "../../i18n/en";
import { taskWriteKeys } from "../../lib/activitykeys";
import { project360 } from "../../testing/projects.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ProjectFocusCard } from "./projectfocus";
import type { Project360 } from "./projectsections";
import {
  aiJudgedProject360,
  deliveringProject360,
} from "./projectstanding.fixtures";

afterEach(cleanup);

function Card({
  view,
  mayChange = true,
}: Readonly<{ view: Project360; mayChange?: boolean }>) {
  const update = useTaskUpdate(taskWriteKeys("project", view.project.id));
  return (
    <ProjectFocusCard
      view={view}
      mayChange={mayChange}
      taskUpdate={update}
      canUpdateTask={mayChange}
      onOpenTask={() => undefined}
      onRate={() => undefined}
      onOpenDocuments={() => undefined}
      onOpenHistory={() => undefined}
    />
  );
}

function focus(view: Project360, mayChange = true) {
  installFetchStub({
    "GET /me": meRoute({ project: ["read", "update"], activity: ["read"] }),
  });
  render(
    <StoryProviders>
      <Card view={view} mayChange={mayChange} />
    </StoryProviders>,
  );
}

describe("a project nobody has rated", () => {
  it("asks for the rating as its step, never heads with Not assessed", () => {
    focus(project360());
    expect(screen.getByRole("heading")).not.toHaveTextContent(
      englishCopy["standing.notAssessed"],
    );
    expect(screen.getByText(englishCopy["project.focus.rate"])).toBeVisible();
  });

  it("offers no rating to a reader who may not change the project", () => {
    focus(project360(), false);
    expect(screen.queryByText(englishCopy["project.focus.rate"])).toBeNull();
  });
});

describe("a health reading the health job wrote", () => {
  it("carries the agent tag and its reason, with the undo behind Details", () => {
    focus(aiJudgedProject360());
    expect(screen.getByText("Automated by Project health check")).toBeTruthy();
    expect(screen.getByRole("heading")).toHaveTextContent(
      "Nothing has been filed on this project for at least 30 days.",
    );
    fireEvent.click(screen.getByText(englishCopy["focus.details"]));
    expect(
      screen.getByRole("button", { name: englishCopy["projectHealth.undoAI"] }),
    ).toBeTruthy();
  });

  it("is not claimed for a colleague's reading", () => {
    focus(deliveringProject360());
    expect(screen.queryByText("Automated by Project health check")).toBeNull();
  });
});

describe("a colleague's reading", () => {
  it("says who assessed it and when, and draws their note as evidence", () => {
    const assessedAt = "2026-08-12T09:00:00Z";
    focus(
      deliveringProject360({
        health: {
          current: {
            id: "h-1",
            project_id: "pr-1",
            state: "at_risk",
            note: "The supplier slipped two weeks.",
            assessed_at: assessedAt,
            source: "human",
            source_author: "Lena Fischer",
            created_at: assessedAt,
            superseded: false,
          },
        },
      }),
    );
    expect(screen.getByRole("heading")).toHaveTextContent(
      "Assessed 12 Aug by Lena Fischer.",
    );
    expect(screen.getByText("The supplier slipped two weeks.")).toBeTruthy();
  });
});
