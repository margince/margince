// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { company360 } from "../../testing/company.fixtures";
import { pretendReaderZone } from "../../testing/readerzone.testkit";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { useSuggestionsBody } from "./company360.suggestions";

type Suggestion = components["schemas"]["Company360Suggestion"];

function Rows(props: Readonly<Parameters<typeof useSuggestionsBody>[0]>) {
  return useSuggestionsBody(props).rows;
}

// Fourteen hours ahead of UTC, so the stored noon is already the next day for
// this reader. A day entry still reads its own date.
beforeEach(() => pretendReaderZone("Pacific/Kiritimati"));
afterEach(cleanup);

const STEP = 'Agree the next step on "PIM rollout Phase 2"';

const step: Suggestion = {
  kind: "no_next_step",
  fingerprint: "f1",
  title: STEP,
  reason: '"PIM rollout Phase 2" is open and no task says what happens next.',
  evidence: [{ entity_type: "deal", entity_id: "d-1" }],
  action: {
    kind: "add_task",
    deal_id: "d-1",
    task: {
      subject: STEP,
      source: "manual",
      links: [{ entity_type: "deal", entity_id: "d-1" }],
    },
  },
};

it("dates a step fired on a day entry by that day and shows no clock", async () => {
  installFetchStub({ "GET /me": meRoute({ company: ["read", "update"] }) });
  const { container } = render(
    <StoryProviders>
      <Rows
        companyId={company360.company.id}
        view={{
          ...company360,
          suggestions: [
            { ...step, due_at: "2026-08-12T12:00:00Z", due_precision: "day" },
          ],
          suggestions_dropped: 0,
        }}
        onOpenReceipt={() => undefined}
      />
    </StoryProviders>,
  );

  await screen.findByText(STEP);
  expect(container.textContent).toMatch(/12\/08\/2026/);
  expect(container.textContent).not.toMatch(/\d:\d\d/);
});
