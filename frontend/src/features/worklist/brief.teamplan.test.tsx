// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { TeamPlanReview } from "./brief.teamplan";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const OWNER = "01930000-0000-7000-8000-0000000000u2";
const COMMITMENT = "01930000-0000-7000-8000-0000000000k1";

it("puts a refused answer above its Save, where the lead reads it before the button", async () => {
  stubWithSession(
    {
      [`GET /weekly-plans/${OWNER}/current`]: () =>
        jsonResponse({
          id: "01930000-0000-7000-8000-0000000000p1",
          local_week_start: "2026-08-10",
          status: "open",
          commitments: [
            {
              id: COMMITMENT,
              label: "Get the Brandt renewal signed",
              state: "open",
              help_requested: "Can you look at the clause?",
              position: 1,
            },
          ],
        }),
      [`PUT /weekly-plans/commitments/${COMMITMENT}/response`]: () =>
        jsonResponse(
          { title: "Conflict", status: 409, detail: "Closed." },
          409,
        ),
    },
    { weekly_plan: ["read", "update"] },
  );
  render(
    <StoryProviders>
      <TeamPlanReview owner={OWNER} name="Mara" />
    </StoryProviders>,
  );
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: englishCopy["brief.team.plan"] }),
  );
  const dialog = await screen.findByRole("dialog");
  await user.type(
    await within(dialog).findByLabelText(englishCopy["brief.team.response"]),
    "Yes, send it over.",
  );
  const save = within(dialog).getByRole("button", {
    name: englishCopy["brief.team.saveResponse"],
  });
  await user.click(save);

  const title = await within(dialog).findByText(
    englishCopy["brief.team.responseNotSaved"],
  );
  expect(
    title.compareDocumentPosition(save) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
});
