// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ActionVerb } from "./contactmomentverb";

type Contact = components["schemas"]["Contact"];
type ContactMomentAction = components["schemas"]["ContactMomentAction"];

afterEach(cleanup);

const ANNA: Contact = {
  id: "p-1",
  full_name: "Anna Weber",
  source: "manual",
  captured_by: "human:u1",
  attachable: true,
  created_at: "2026-05-01T08:00:00Z",
  updated_at: "2026-07-01T08:00:00Z",
};

const LOG: ContactMomentAction = {
  kind: "log_activity",
  label: "Log an interaction",
  state: "available",
  destination: { surface: "activity_log" },
};

const RESEARCH: ContactMomentAction = {
  kind: "open_research",
  label: "Open research",
  state: "available",
  destination: { surface: "research" },
};

const WRITES: Parameters<typeof meRoute>[0] = {
  contact: ["read", "update"],
  activity: ["read", "create"],
};

function show(
  contact: Contact,
  grants: Parameters<typeof meRoute>[0],
  seat: "full" | "read" = "full",
) {
  installFetchStub({ "GET /me": meRoute(grants, { seat }) });
  render(
    <StoryProviders>
      <ActionVerb
        action={LOG}
        contact={contact}
        primary
        onAction={() => undefined}
      />
      <ActionVerb
        action={RESEARCH}
        contact={contact}
        onAction={() => undefined}
      />
    </StoryProviders>,
  );
}

it("points the Log verb at the attach refusal on a contact that is not theirs", async () => {
  show({ ...ANNA, attachable: false }, WRITES);

  const log = await screen.findByRole("button", { name: /Log an interaction/ });
  await waitFor(() =>
    expect(log).toHaveAccessibleDescription(en["contact.attachRefused"]),
  );
});

it.each([
  ["a role that only reads", { contact: ["read"], activity: ["read"] }, "full"],
  ["a read seat", WRITES, "read"],
  [
    "a role short of the action",
    { contact: ["read", "update"], activity: ["read"] },
    "full",
  ],
] as const)(
  "draws no writing verb for %s, and keeps Open research",
  async (_who, grants, seat) => {
    show(ANNA, grants, seat);

    await screen.findByRole("button", { name: /Open research/ });
    await waitFor(() =>
      expect(
        screen.queryByRole("button", { name: /Log an interaction/ }),
      ).toBeNull(),
    );
  },
);
