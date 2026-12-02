// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { InitiativeDrawer } from "./reporting.initiativedrawer";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const AT = "2026-10-01T00:00:00Z";
const DRAFT: components["schemas"]["SalesInitiative"] = {
  id: "11111111-1111-4111-8111-111111111111",
  name: "Quarter opportunities",
  owner_id: "u-maya",
  objective_metric: "bookings_won",
  deadline: "2026-12-31",
  status: "draft",
  include_future: false,
  version: 1,
  created_at: AT,
  updated_at: AT,
};
const PATH = `/analytics/initiatives/${DRAFT.id}`;

const CONTEXT = {
  default_scope: { kind: "workspace", label: "Whole company" },
  allowed_scopes: [],
  base_currency: "EUR",
};

function stubDraft(
  context: () => Response | Promise<Response>,
  truncated = false,
  membersSave: () => Response | Promise<Response> = () =>
    new Response(null, { status: 204 }),
) {
  stubWithSession(
    {
      "GET /analytics/metrics": () => jsonResponse({ metrics: [] }),
      "GET /analytics/context": context,
      [`PATCH ${PATH}`]: () => jsonResponse(DRAFT),
      [`GET ${PATH}/members`]: () =>
        jsonResponse({
          data: [],
          leads: 2,
          deals: 0,
          companies: 1,
          truncated,
        }),
      [`PUT ${PATH}/members`]: membersSave,
      [`GET ${PATH}`]: () => jsonResponse(DRAFT),
      [`POST ${PATH}/launch`]: () =>
        jsonResponse(
          { title: "Conflict", status: 409, detail: "Moved on." },
          409,
        ),
    },
    {},
  );
}

async function openReview(user: UserEvent): Promise<HTMLElement> {
  render(
    <StoryProviders>
      <InitiativeDrawer initiative={DRAFT} onClose={() => undefined} />
    </StoryProviders>,
  );
  const dialog = await screen.findByRole("dialog");
  await user.click(
    within(dialog).getByRole("button", {
      name: en["reporting.chooseIncludedRecords"],
    }),
  );
  const review = await within(dialog).findByRole("button", {
    name: en["reporting.reviewIncludedRecords"],
  });
  await vi.waitFor(() => expect(review).toBeEnabled());
  await user.click(review);
  await within(dialog).findByRole("button", {
    name: en["reporting.launchInitiative"],
  });
  return dialog;
}

it("titles a refused launch as not launched, since a launch is no save", async () => {
  stubDraft(() => jsonResponse(CONTEXT));
  const user = userEvent.setup();
  const dialog = await openReview(user);
  await user.click(
    within(dialog).getByRole("button", {
      name: en["reporting.launchInitiative"],
    }),
  );

  expect(
    await within(dialog).findByText(en["reporting.initiative.notLaunched"]),
  ).toBeVisible();
  expect(
    within(dialog).queryByText(en["reporting.initiative.notSaved"]),
  ).toBeNull();
});

it("opens the review before the base currency is known, with no amount yet", async () => {
  stubDraft(() => new Promise<Response>(() => {}));
  const dialog = await openReview(userEvent.setup());

  expect(within(dialog).getByText(/2 leads/)).toBeVisible();
  expect(within(dialog).queryByText(/known deal value/)).toBeNull();
});

it("forgets a refused launch once the reader steps back", async () => {
  stubDraft(() => jsonResponse(CONTEXT));
  const user = userEvent.setup();
  const dialog = await openReview(user);
  await user.click(
    within(dialog).getByRole("button", {
      name: en["reporting.launchInitiative"],
    }),
  );
  await within(dialog).findByText(en["reporting.initiative.notLaunched"]);
  await user.click(
    within(dialog).getByRole("button", {
      name: en["reporting.backToIncludedRecords"],
    }),
  );

  expect(
    within(dialog).queryByText(en["reporting.initiative.notLaunched"]),
  ).toBeNull();
});

it("forgets a refused member save once the reader steps back to the goal", async () => {
  stubDraft(
    () => jsonResponse(CONTEXT),
    false,
    () =>
      jsonResponse(
        { title: "Conflict", status: 409, detail: "Moved on." },
        409,
      ),
  );
  const user = userEvent.setup();
  render(
    <StoryProviders>
      <InitiativeDrawer initiative={DRAFT} onClose={() => undefined} />
    </StoryProviders>,
  );
  const dialog = await screen.findByRole("dialog");
  await user.click(
    within(dialog).getByRole("button", {
      name: en["reporting.chooseIncludedRecords"],
    }),
  );
  const review = await within(dialog).findByRole("button", {
    name: en["reporting.reviewIncludedRecords"],
  });
  await vi.waitFor(() => expect(review).toBeEnabled());
  await user.click(review);
  await within(dialog).findByText(en["reporting.initiative.notSaved"]);
  await user.click(
    within(dialog).getByRole("button", { name: en["reporting.backToGoal"] }),
  );

  expect(
    within(dialog).queryByText(en["reporting.initiative.notSaved"]),
  ).toBeNull();
});

it("keeps the reader on the records while their save is still answering", async () => {
  let answer: (response: Response) => void = () => undefined;
  stubDraft(
    () => jsonResponse(CONTEXT),
    false,
    () => new Promise<Response>((resolve) => (answer = resolve)),
  );
  const user = userEvent.setup();
  render(
    <StoryProviders>
      <InitiativeDrawer initiative={DRAFT} onClose={() => undefined} />
    </StoryProviders>,
  );
  const dialog = await screen.findByRole("dialog");
  await user.click(
    within(dialog).getByRole("button", {
      name: en["reporting.chooseIncludedRecords"],
    }),
  );
  const review = await within(dialog).findByRole("button", {
    name: en["reporting.reviewIncludedRecords"],
  });
  await vi.waitFor(() => expect(review).toBeEnabled());
  await user.click(review);
  const back = within(dialog).getByRole("button", {
    name: en["reporting.backToGoal"],
  });
  await vi.waitFor(() => expect(back).toBeDisabled());
  await user.click(back);
  expect(
    within(dialog).queryByRole("button", {
      name: en["reporting.chooseIncludedRecords"],
    }),
  ).toBeNull();

  answer(new Response(null, { status: 204 }));
  expect(
    await within(dialog).findByRole("button", {
      name: en["reporting.launchInitiative"],
    }),
  ).toBeVisible();
});

it("says the known deal value is partial when the member list is cut", async () => {
  stubDraft(() => jsonResponse(CONTEXT), true);
  const dialog = await openReview(userEvent.setup());

  expect(
    await within(dialog).findByText(en["reporting.membersTruncated"], {
      exact: false,
    }),
  ).toBeVisible();
});
