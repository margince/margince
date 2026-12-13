/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { taskRow } from "../../testing/brief.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { Triage } from "./brief.focus";
import { quotesTitle } from "./brief.reason";

afterEach(cleanup);

const LEAD = taskRow("task-1", "Prepare the demo comparison");

function showLead(leadOnly: boolean, sentences: readonly object[]) {
  const asked: string[] = [];
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }, { roles: ["rep"] }),
    "GET /activities/task-1": () =>
      jsonResponse({
        id: "task-1",
        kind: "task",
        subject: LEAD.title,
        occurred_at: "2026-09-08T09:00:00Z",
        is_done: false,
        task_type: "do",
        links: [],
      }),
    "GET /activities/task-1/task-explanation": () => {
      asked.push("task-1");
      return jsonResponse({
        task_id: "task-1",
        generated_at: "2026-09-13T05:30:00Z",
        generated_by: "model",
        sentences,
      });
    },
  });
  render(
    <StoryProviders>
      <Triage
        rows={[LEAD]}
        at={0}
        lead={LEAD}
        onChoose={() => {}}
        onOpenEmail={() => {}}
        leadOnly={leadOnly}
      />
    </StoryProviders>,
  );
  return asked;
}

const fact = {
  text: "Ines asked for both demos side by side before Thursday.",
  nature: "fact",
  evidence: [{ entity_type: "activity", entity_id: "task-1" }],
};
const stakes = {
  text: "Without it, the rollout waits another month.",
  nature: "assessment",
  evidence: [{ entity_type: "activity", entity_id: "task-1" }],
};
const step = {
  text: "Send her the comparison today.",
  nature: "recommendation",
  evidence: [{ entity_type: "activity", entity_id: "task-1" }],
};

it("Home's task in hand says what happened and what waiting costs, in the model's words", async () => {
  showLead(true, [fact, stakes, step]);

  expect(await screen.findByText(`${fact.text} ${stakes.text}`)).toBeTruthy();
  // The next step is the card's buttons, so the model's version stays in Details.
  expect(screen.queryByText(step.text, { exact: false })).toBeNull();
});

it("a card off Home keeps its own line and asks the model nothing", async () => {
  const asked = showLead(false, [fact, stakes]);

  await screen.findByRole("article");
  expect(screen.queryByText(fact.text, { exact: false })).toBeNull();
  expect(asked).toEqual([]);
});

// A stock line is withheld only where it quotes a task's name, so a line that
// quotes something else beside the name keeps its context.
it("withholds a line only where it sets a task's name in quote marks", () => {
  const title = "Call the buyer";
  expect(quotesTitle("Follow-up to “Call the buyer”", title)).toBe(true);
  expect(quotesTitle('Reminder: "Call the buyer".', title)).toBe(true);
  expect(quotesTitle("Nachfass zu „Call the buyer“", title)).toBe(true);
  expect(
    quotesTitle(
      "Call the buyer about “renewal” before Friday because pricing expires.",
      title,
    ),
  ).toBe(false);
  expect(quotesTitle("“Call the buyer back today”, she wrote.", title)).toBe(
    false,
  );
});
